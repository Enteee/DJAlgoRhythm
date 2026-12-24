package webchat

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"go.uber.org/zap"
)

const (
	// frameWriteTimeout bounds a single outbound frame.
	frameWriteTimeout = 10 * time.Second
	// readLimit caps an inbound frame. Chat messages are small; anything
	// larger is either a bug or an attempt to exhaust memory.
	readLimit = 32 * 1024
	// pingInterval keeps idle connections alive through proxies that would
	// otherwise time them out.
	pingInterval = 30 * time.Second
)

// errUnknownAction reports a client action this server does not implement.
var errUnknownAction = errors.New("webchat: unknown action")

// connection is one connected WebSocket client. Only the write loop ever
// writes to the underlying socket, because concurrent writes are not allowed.
type connection struct {
	id     int64
	userID string
	out    chan *serverEvent
	// lang is what this page last asked to read the room in; empty until it
	// asks, and then the person's language applies. Guarded by h.mu.
	//
	// Per page, not per person: on the appliance the big screen and the admin
	// chat are one person in one browser, and a second chat window may be
	// open too. With one language per person, every page that asked for its
	// own switched all the others, each answered with its own, and the pages
	// re-rendered the room back and forth without end.
	lang string
	// screen marks the big screen's connection, which watches the room
	// without being in it: it does not count towards presence.
	screen bool

	closeOnce sync.Once
	cancel    context.CancelFunc
}

// newConnection creates a connection whose lifetime is bounded by cancel.
func newConnection(userID string, cancel context.CancelFunc) *connection {
	return &connection{
		userID: userID,
		out:    make(chan *serverEvent, outboundBuffer),
		cancel: cancel,
	}
}

// send queues an event. A client too slow to keep up is disconnected rather
// than stalling the whole room: its page reconnects and resynchronises from
// hello. Only dropping the event, as this once did, left it showing a stale
// room for good. Most state goes out only when it changes, so the big screen,
// busy drawing while fifty guests joined and voted, missed one song change
// and kept showing the old song until someone reloaded it.
func (c *connection) send(event *serverEvent) {
	select {
	case c.out <- event:
	default:
		c.close()
	}
}

// close ends the connection's context, unwinding both loops.
func (c *connection) close() {
	c.closeOnce.Do(c.cancel)
}

// serveConn runs one client until its context ends or the socket fails.
func (h *Hub) serveConn(ctx context.Context, socket *websocket.Conn, sess session, screen bool) {
	socket.SetReadLimit(readLimit)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	c := newConnection(sess.UserID, cancel)
	c.screen = screen
	hello := h.register(c, sess)

	defer h.unregister(c)

	h.persistIdentities(ctx)

	c.send(hello)
	h.broadcast(&serverEvent{Type: eventPresence, Presence: h.presence()})
	// A drawing remembered from before a restart is news to the room the
	// first time its owner comes back; for anyone else it is a no-op.
	if drawing := hello.Drawings[sess.UserID]; drawing != nil && !screen {
		h.announceDrawing(sess.UserID, string(drawing))
	}

	var writers sync.WaitGroup

	writers.Add(1)

	go func() {
		defer writers.Done()

		h.writeLoop(ctx, socket, c)
	}()

	h.readLoop(ctx, socket, c)
	cancel()
	writers.Wait()
}

// writeLoop is the only writer on the socket. It drains queued events and
// pings periodically to keep the connection alive.
func (h *Hub) writeLoop(ctx context.Context, socket *websocket.Conn, c *connection) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case event := <-c.out:
			if err := h.writeEvent(ctx, socket, event); err != nil {
				h.logger.Debug("Dropping client after write failure",
					zap.String("userID", c.userID), zap.Error(err))

				return
			}
		case <-ticker.C:
			pingCtx, cancelPing := context.WithTimeout(ctx, frameWriteTimeout)
			err := socket.Ping(pingCtx)

			cancelPing()

			if err != nil {
				return
			}
		}
	}
}

// writeEvent writes one event with its own deadline.
func (h *Hub) writeEvent(ctx context.Context, socket *websocket.Conn, event *serverEvent) error {
	writeCtx, cancel := context.WithTimeout(ctx, frameWriteTimeout)
	defer cancel()

	return wsjson.Write(writeCtx, socket, event)
}

// readLoop consumes client actions until the socket closes.
func (h *Hub) readLoop(ctx context.Context, socket *websocket.Conn, c *connection) {
	for {
		var action clientAction

		if err := wsjson.Read(ctx, socket, &action); err != nil {
			h.logger.Debug("Client read loop ended",
				zap.String("userID", c.userID), zap.Error(err))

			return
		}

		if err := h.handleAction(ctx, c, &action); err != nil {
			// Most refusals are the guest's own doing (not an admin, a gone
			// entry); a queue action Spotify failed is ours to look into.
			log := h.logger.Debug
			if errors.Is(err, errQueueActionFailed) {
				log = h.logger.Warn
			}

			log("Rejected client action",
				zap.String("userID", c.userID),
				zap.String("action", action.Type),
				zap.Error(err))

			c.send(errorEvent(err))
		}
	}
}

// handleAction applies one client action to the room.
//
// The context is the connection's, which bounds the queue actions: they reach
// Spotify, so a client that disappears mid-request must not leave the call
// running.
func (h *Hub) handleAction(ctx context.Context, c *connection, action *clientAction) error {
	if err := h.checkSocial(c.userID, action.Type); err != nil {
		return err
	}

	switch action.Type {
	case actionSend:
		if action.To != "" {
			return h.postDirectMessage(c.userID, action.To, action.Text, action.ReplyTo)
		}

		return h.postUserMessage(c.userID, action.Text, action.ReplyTo)
	case actionReact:
		return h.toggleReaction(ctx, action.MessageID, action.Emoji, c.userID)
	case actionTyping:
		h.signalTyping(c.userID)

		return nil
	case actionSetName:
		return h.setName(ctx, c.userID, action.Name)
	case actionAnswer:
		return h.answerQuestion(c.userID, action.QuestionID, action)
	default:
		return h.handlePlaybackAction(ctx, c, action)
	}
}

// handlePlaybackAction applies the actions that reach Spotify or change what a
// person reads. Split out from handleAction to keep each switch readable.
func (h *Hub) handlePlaybackAction(ctx context.Context, c *connection, action *clientAction) error {
	switch action.Type {
	case actionVoteQueue:
		return h.voteQueueEntry(ctx, c.userID, action.EntryID, action.Vote)
	case actionRemoveQueue:
		return h.removeQueueEntry(ctx, c.userID, action.EntryID)
	case actionPlayNext:
		return h.playQueueEntryNext(ctx, c.userID, action.EntryID)
	case actionSkipTrack:
		return h.skipTrack(ctx, c.userID)
	case actionSetLang:
		return h.setLang(c, action.Lang)
	case actionSetBlock:
		return h.setBlock(c.userID, action.UserID, action.Block)
	default:
		return h.handleProfileAction(ctx, c, action)
	}
}

// handleProfileAction applies the actions behind someone's profile: labels
// and drawing, and an admin taking a drawing away.
func (h *Hub) handleProfileAction(ctx context.Context, c *connection, action *clientAction) error {
	switch action.Type {
	case actionSetTags:
		return h.setTags(ctx, c.userID, action.Tags)
	case actionSetDrawing:
		return h.setDrawing(ctx, c.userID, action.Drawing)
	case actionRemoveDrawing:
		return h.removeDrawing(ctx, c.userID, action.UserID)
	default:
		return h.handleAdminPanelAction(ctx, c, action)
	}
}

// handleAdminPanelAction applies the actions behind the admins' panels:
// people, devices, the big screen's look and the live settings. Each checks
// the role itself.
func (h *Hub) handleAdminPanelAction(ctx context.Context, c *connection, action *clientAction) error {
	switch action.Type {
	case actionSetRole:
		return h.setRole(ctx, c.userID, action.UserID, action.Admin)
	case actionListDevices:
		return h.sendDevices(ctx, c.userID)
	case actionSetDeviceInternet:
		return h.setDeviceInternet(ctx, c.userID, action.MAC, action.Allow)
	case actionSetLook:
		return h.setLook(c.userID, action.Look)
	case actionSetSettings:
		return h.setSettings(ctx, c.userID, action.Settings)
	case actionClearPlaylist:
		return h.clearPlaylist(ctx, c)
	case actionPinMessage, actionUnpinMessage:
		return h.setPin(ctx, c.userID, action.MessageID, action.Type == actionPinMessage)
	default:
		return h.handleExclusionAction(ctx, c.userID, action)
	}
}

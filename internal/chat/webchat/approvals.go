package webchat

import (
	"context"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/core"
	"djalgorhythm/internal/i18n"
)

// AwaitApproval asks the origin message's sender to confirm a track.
//
// The prompt is private to them and quotes their request, and it is removed
// once resolved.
func (f *Frontend) AwaitApproval(ctx context.Context, origin *chat.Message, prompt i18n.Text,
	timeoutSec int) (bool, error) {
	question, _ := f.hub.postQuestion(&questionSpec{
		kind:       questionConfirm,
		prompt:     prompt,
		targetUser: origin.SenderID,
		replyTo:    origin.ID,
		// Only the requester can answer it, so only the requester sees it.
		// It used to go to the room, which put a prompt nobody else could act
		// on in front of everybody, and then deleted it again.
		recipients: []string{origin.SenderID},
	})
	defer f.hub.retireQuestion(question)

	return waitForBool(ctx, question, timeoutSec), nil
}

// AwaitChoice asks the origin message's sender to pick one of options. Like
// AwaitApproval the prompt is private to them and quotes their request; the
// options are buttons, labeled in the sender's language.
func (f *Frontend) AwaitChoice(ctx context.Context, origin *chat.Message, prompt i18n.Text,
	options []i18n.Text, timeoutSec int) (int, error) {
	question, _ := f.hub.postQuestion(&questionSpec{
		kind:       questionChoice,
		prompt:     prompt,
		targetUser: origin.SenderID,
		replyTo:    origin.ID,
		recipients: []string{origin.SenderID},
		options:    options,
	})
	defer f.hub.retireQuestion(question)

	timeout := time.NewTimer(time.Duration(timeoutSec) * time.Second)
	defer timeout.Stop()

	select {
	case choice := <-question.choiceAnswer:
		return choice, nil
	case <-timeout.C:
		return chat.NoChoice, nil
	case <-ctx.Done():
		return chat.NoChoice, nil
	}
}

// AwaitAdminApproval asks the room's administrators to approve a track. Each
// administrator gets a private prompt, so the decision stays out of the room's
// view; the first answer wins.
//
// With no administrators present there is nobody to ask, so the track is
// approved rather than stalling until the timeout.
func (f *Frontend) AwaitAdminApproval(ctx context.Context, origin *chat.Message,
	songInfo, songURL, trackMood string, timeoutSec int) (bool, error) {
	admins := f.hub.adminIDs()
	if len(admins) == 0 {
		f.logger.Info("No administrators connected, approving automatically",
			zap.String("song", songInfo))

		return true, nil
	}

	prompt := i18n.T("admin.approval_prompt", core.EscapeMarkup(origin.SenderName), songInfo, songURL, trackMood)

	question, _ := f.hub.postQuestion(&questionSpec{
		kind:       questionAdmin,
		prompt:     prompt,
		adminOnly:  true,
		recipients: admins,
	})

	f.trackAdminQuestion(origin, question)
	defer f.untrackAdminQuestion(origin)
	defer f.hub.retireQuestion(question)

	return waitForBool(ctx, question, timeoutSec), nil
}

// CancelAdminApproval aborts an in-flight admin approval for origin, which is
// what happens when the community approves first.
func (f *Frontend) CancelAdminApproval(_ context.Context, origin *chat.Message) {
	question := f.takeAdminQuestion(origin)
	if question == nil {
		return
	}

	f.hub.retireQuestion(question)
}

// AwaitCommunityApproval waits for enough 👍 reactions on msgID. Reactions from
// the requester and from the bot's own seed reaction are ignored.
//
// The room sees genuine add and remove events rather than a periodic snapshot
// of the full reaction set, so un-reacting lowers the count immediately.
func (f *Frontend) AwaitCommunityApproval(ctx context.Context, msgID string,
	requiredReactions, timeoutSec int, requesterUserID string) (bool, error) {
	// The dispatcher passes the live threshold; zero is community approval
	// switched off.
	if requiredReactions <= 0 {
		return false, nil
	}

	changed, stop := f.hub.watchReactions(msgID)
	defer stop()

	timeout := time.NewTimer(time.Duration(timeoutSec) * time.Second)
	defer timeout.Stop()

	thumbsUp := string(chat.ReactionThumbsUp)

	for {
		if f.hub.countReactors(msgID, thumbsUp, requesterUserID) >= requiredReactions {
			return true, nil
		}

		select {
		case <-changed:
		case <-timeout.C:
			return false, nil
		case <-ctx.Done():
			return false, nil
		}
	}
}

// SendQueueTrackApproval posts an approve/deny prompt for an auto-queued track
// and reports the decision through the registered handler.
//
// The prompt is restricted to administrators: the dispatcher treats these as
// admin decisions, so letting any guest answer would be a gap.
func (f *Frontend) SendQueueTrackApproval(_ context.Context, _, trackID string, message i18n.Text) (string, error) {
	question, messageIDs := f.hub.postQuestion(&questionSpec{
		kind:      questionQueue,
		prompt:    message,
		adminOnly: true,
	})

	//nolint:contextcheck // awaitQueueDecision uses the frontend lifecycle
	// context on purpose: this call returns before anyone answers, so the
	// request context would already be canceled.
	go f.awaitQueueDecision(question, trackID)

	if len(messageIDs) == 0 {
		return "", nil
	}

	return messageIDs[0], nil
}

// awaitQueueDecision relays an answered auto-queue prompt to the dispatcher.
//
// It deliberately uses the frontend lifecycle context rather than the caller's:
// SendQueueTrackApproval returns immediately, so its request context is
// canceled long before an administrator answers.
func (f *Frontend) awaitQueueDecision(question *pendingQuestion, trackID string) {
	ctx := f.lifecycleContext()

	timeout := time.NewTimer(queueDecisionTTL)
	defer timeout.Stop()

	select {
	case approved := <-question.boolAnswer:
		if handler := f.decisionHandler(); handler != nil {
			handler(ctx, trackID, approved)
		}
	case <-timeout.C:
		f.logger.Debug("Auto-queue prompt expired without an answer",
			zap.String("trackID", trackID))
	case <-ctx.Done():
	}

	f.hub.forgetQuestion(question.id)
}

// waitForBool waits for a yes/no answer, returning false on timeout or
// cancellation: an expired prompt denies rather than approves.
func waitForBool(ctx context.Context, question *pendingQuestion, timeoutSec int) bool {
	timeout := time.NewTimer(time.Duration(timeoutSec) * time.Second)
	defer timeout.Stop()

	select {
	case approved := <-question.boolAnswer:
		return approved
	case <-timeout.C:
		return false
	case <-ctx.Done():
		return false
	}
}

// trackAdminQuestion remembers an in-flight admin question so that it can be
// canceled by origin message later.
func (f *Frontend) trackAdminQuestion(origin *chat.Message, question *pendingQuestion) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.adminQuestions == nil {
		f.adminQuestions = make(map[string]*pendingQuestion)
	}

	f.adminQuestions[origin.ID] = question
}

// untrackAdminQuestion forgets an admin question without retiring it.
func (f *Frontend) untrackAdminQuestion(origin *chat.Message) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.adminQuestions, origin.ID)
}

// takeAdminQuestion removes and returns the admin question for origin.
func (f *Frontend) takeAdminQuestion(origin *chat.Message) *pendingQuestion {
	f.mu.Lock()
	defer f.mu.Unlock()

	question, ok := f.adminQuestions[origin.ID]
	if !ok {
		return nil
	}

	delete(f.adminQuestions, origin.ID)

	return question
}

// AskUser puts a free-text question to one user and waits for their answer.
//
// The prompt is private to that user and carries an inline reply box. Their
// next ordinary message also answers it, so the reply never doubles as a new
// request. An empty answer means the question timed out.
func (f *Frontend) AskUser(ctx context.Context, _, userID string, prompt i18n.Text,
	timeoutSec int) (string, error) {
	question, _ := f.hub.postQuestion(&questionSpec{
		kind:       questionText,
		prompt:     prompt,
		targetUser: userID,
		recipients: []string{userID},
	})
	defer f.hub.retireQuestion(question)

	timeout := time.NewTimer(time.Duration(timeoutSec) * time.Second)
	defer timeout.Stop()

	select {
	case answer := <-question.textAnswer:
		return answer, nil
	case <-timeout.C:
		return "", nil
	case <-ctx.Done():
		// Shutdown. Without this the caller's goroutine sat here for the whole
		// timeout — up to an hour on the administrator path — holding the
		// question open while the room was being torn down.
		return "", ctx.Err()
	}
}

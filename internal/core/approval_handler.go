package core

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

const (
	// Auto-approval timing constants.
	autoApprovalReactionDelay = 100 * time.Millisecond
	autoApprovalProcessDelay  = 500 * time.Millisecond

	// Track mood fallback.
	unknownTrackMood = "unknown style"
)

// generateTrackMoodForCandidate generates track mood for a candidate and stores it in MessageContext.
func (d *Dispatcher) generateTrackMoodForCandidate(ctx context.Context, msgCtx *MessageContext, candidate *Track) {
	if msgCtx.TrackMood != "" {
		// Already generated, don't regenerate
		return
	}

	if d.llm != nil {
		if mood, moodErr := d.llm.GenerateTrackMood(ctx, []Track{*candidate}); moodErr != nil {
			d.logger.Warn("Failed to generate track mood for user prompt, using fallback",
				zap.Error(moodErr), zap.String("artist", candidate.Artist), zap.String("title", candidate.Title))
			msgCtx.TrackMood = unknownTrackMood
		} else {
			msgCtx.TrackMood = mood
		}
	} else {
		msgCtx.TrackMood = unknownTrackMood
	}
}

// Approval Management
// This module handles all forms of approval workflows including user confirmation,
// admin approval, community approval, and queue track approval

// promptEnhancedApproval asks for user approval with enhanced context.
func (d *Dispatcher) promptEnhancedApproval(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, candidate *Track) {
	msgCtx.State = StateConfirmationPrompt

	// Generate track mood for this candidate
	d.generateTrackMoodForCandidate(ctx, msgCtx, candidate)

	artist, title := d.trackNames(candidate)

	// Each optional part nests into the prompt as an argument, so the whole
	// thing stays unrendered until a viewer's language is known.
	prompt := i18n.T("prompt.enhanced_approval",
		artist, title,
		d.trackAlbum(candidate), d.trackYear(candidate), trackLinkTarget(candidate),
		d.trackMoodText(msgCtx.TrackMood))
	promptWithMention := d.withMention(originalMsg, prompt)

	d.announceArtwork(candidate)

	approved, err := d.frontend.AwaitApproval(ctx, originalMsg, promptWithMention, d.config.App.ConfirmTimeoutSecs)
	if err != nil {
		d.logger.Error("Failed to get enhanced approval", zap.Error(err))
		d.replyError(ctx, msgCtx, originalMsg, i18n.T("error.generic"))
		return
	}

	if approved {
		d.handleEnhancedApproval(ctx, msgCtx, originalMsg)
	} else {
		d.offerAlternatives(ctx, msgCtx, originalMsg)
	}
}

// handleEnhancedApproval processes approval for enhanced candidates.
func (d *Dispatcher) handleEnhancedApproval(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message) {
	if len(msgCtx.Candidates) == 0 {
		d.replyError(ctx, msgCtx, originalMsg, i18n.T("error.generic"))
		return
	}

	best := msgCtx.Candidates[0]

	// The candidate came out of a Spotify search and carries its ID: that is
	// exactly the track the requester saw and agreed to (or picked from the
	// alternatives), where searching again by name could land on another
	// version of it.
	if best.ID != "" {
		d.addConfirmedTrack(ctx, msgCtx, originalMsg, best.ID)
		return
	}

	tracks, err := d.spotify.SearchTrack(ctx, fmt.Sprintf("%s %s", best.Artist, best.Title))
	if err != nil || len(tracks) == 0 {
		d.replyError(ctx, msgCtx, originalMsg, i18n.T("error.spotify.not_found"))
		return
	}

	// Find the best matching track (should be the same as our enhanced result)
	var trackID string
	for i := range tracks {
		if tracks[i].Artist == best.Artist && tracks[i].Title == best.Title {
			trackID = tracks[i].ID
			break
		}
	}

	// Fallback to first result if exact match not found
	if trackID == "" {
		trackID = tracks[0].ID
	}

	d.addConfirmedTrack(ctx, msgCtx, originalMsg, trackID)
}

// addConfirmedTrack adds a track the requester has confirmed.
func (d *Dispatcher) addConfirmedTrack(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, trackID string) {
	// Claimed, not merely checked. Between asking and recording lies an
	// approval round trip, and two people asking for the same track both got
	// through that gap and both were approved.
	if !d.dedup.Reserve(trackID) {
		d.reactDuplicate(ctx, msgCtx, originalMsg)
		return
	}

	d.addToPlaylist(ctx, msgCtx, originalMsg, trackID)
}

// isAdminApprovalRequired checks if admin approval is enabled right now.
func (d *Dispatcher) isAdminApprovalRequired() bool {
	return d.Settings().AdminApproval
}

// isAdminNeedsApproval checks if admins also need approval.
func (d *Dispatcher) isAdminNeedsApproval() bool {
	return d.config.Chat.AdminNeedsApproval
}

// isUserAdmin checks if the message sender is an admin in the chat.
func (d *Dispatcher) isUserAdmin(ctx context.Context, msg *chat.Message) bool {
	isAdmin, err := d.frontend.IsUserAdmin(ctx, msg.ChatID, msg.SenderID)
	if err != nil {
		d.logger.Warn("Failed to check admin status, assuming non-admin",
			zap.String("userID", msg.SenderID),
			zap.String("chatID", msg.ChatID),
			zap.Error(err))
		return false
	}

	d.logger.Debug("Admin status checked",
		zap.String("userID", msg.SenderID),
		zap.String("userName", msg.SenderName),
		zap.Bool("isAdmin", isAdmin))

	return isAdmin
}

// awaitAdminApproval requests admin approval before adding to playlist.
func (d *Dispatcher) awaitAdminApproval(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, trackID string) {
	msgCtx.State = StateAwaitAdminApproval

	track, songInfo, songURL, trackMood, err := d.prepareTrackForApproval(ctx, trackID, msgCtx)
	if err != nil {
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.spotify.track_info"))
		return
	}

	approvalMsgID := d.sendApprovalNotification(ctx, originalMsg, track, trackMood, msgCtx.AvoidedStyle)

	d.executeApprovalStrategy(ctx, msgCtx, originalMsg, trackID, songInfo, songURL, trackMood,
		approvalMsgID)
}

// prepareTrackForApproval gets track information and mood for approval.
func (d *Dispatcher) prepareTrackForApproval(ctx context.Context, trackID string,
	msgCtx *MessageContext) (track *Track, songInfo, songURL, trackMood string, err error) {
	track, err = d.spotify.GetTrack(ctx, trackID)
	if err != nil {
		d.logger.Error("Failed to get track info for admin approval", zap.Error(err))
		return nil, "", "", "", err
	}

	songInfo = fmt.Sprintf("%s - %s", escapeMarkup(track.Artist), escapeMarkup(track.Title))
	songURL = track.URL
	trackMood = d.getOrGenerateTrackMood(ctx, msgCtx, track, trackID)

	// For the community message and the admins' prompt that follow.
	d.announceArtwork(track)

	return
}

// getOrGenerateTrackMood gets track mood from context or generates it.
func (d *Dispatcher) getOrGenerateTrackMood(ctx context.Context, msgCtx *MessageContext,
	track *Track, trackID string) string {
	if msgCtx.TrackMood != "" {
		d.logger.Debug("Reusing track mood from MessageContext",
			zap.String("trackID", trackID), zap.String("trackMood", msgCtx.TrackMood))
		return msgCtx.TrackMood
	}

	if d.llm == nil {
		return unknownTrackMood
	}

	mood, err := d.llm.GenerateTrackMood(ctx, []Track{*track})
	if err != nil {
		d.logger.Warn("Failed to generate track mood for approval, using fallback",
			zap.Error(err), zap.String("trackID", trackID))
		return unknownTrackMood
	}

	return mood
}

// sendApprovalNotification sends the approval notification message and adds reactions.
func (d *Dispatcher) sendApprovalNotification(ctx context.Context, originalMsg *chat.Message,
	track *Track, trackMood, avoidedStyle string) string {
	approvalMessage := d.formatCommunityApprovalMessage(track, trackMood)
	if avoidedStyle != "" {
		approvalMessage = i18n.T("admin.approval_avoided_style", escapeMarkup(avoidedStyle), approvalMessage)
	}
	approvalMsgID, err := d.frontend.SendText(ctx, originalMsg.ChatID, originalMsg.ID, approvalMessage)
	if err != nil {
		d.logger.Error("Failed to notify user about admin approval", zap.Error(err))
		return ""
	}

	if approvalMsgID != "" {
		d.addApprovalReactions(ctx, originalMsg.ChatID, approvalMsgID)
	}

	return approvalMsgID
}

// executeApprovalStrategy decides between concurrent or admin-only approval.
func (d *Dispatcher) executeApprovalStrategy(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, trackID, songInfo, songURL, trackMood, approvalMsgID string) {
	communityApprovalThreshold := d.Settings().CommunityApproval
	if communityApprovalThreshold > 0 && approvalMsgID != "" {
		d.awaitConcurrentApproval(ctx, msgCtx, originalMsg, trackID, songInfo, songURL, trackMood,
			approvalMsgID, communityApprovalThreshold)
	} else {
		d.awaitAdminApprovalOnly(ctx, msgCtx, originalMsg, trackID, songInfo, songURL, trackMood,
			approvalMsgID)
	}
}

// awaitConcurrentApproval runs both admin and community approval concurrently.
func (d *Dispatcher) awaitConcurrentApproval(
	ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	trackID, songInfo, songURL, trackMood, approvalMsgID string,
	communityThreshold int,
) {
	adminResult, communityResult, errorResult := d.createApprovalChannels()

	d.startAdminApproval(ctx, adminResult, errorResult, originalMsg, songInfo, songURL, trackMood)
	d.startCommunityApproval(ctx, communityResult, errorResult, originalMsg,
		approvalMsgID, communityThreshold)

	d.handleConcurrentApprovalResults(ctx, msgCtx, originalMsg, trackID, songInfo, approvalMsgID,
		adminResult, communityResult, errorResult)
}

// createApprovalChannels creates the channels needed for concurrent approval.
func (d *Dispatcher) createApprovalChannels() (adminResult, communityResult chan bool, errorResult chan error) {
	adminResult = make(chan bool, 1)
	communityResult = make(chan bool, 1)
	const maxConcurrentApprovals = 2
	errorResult = make(chan error, maxConcurrentApprovals)
	return
}

// startAdminApproval starts the admin approval process in a goroutine..
func (d *Dispatcher) startAdminApproval(ctx context.Context, adminResult chan bool, errorResult chan error,
	originalMsg *chat.Message, songInfo, songURL, trackMood string) {
	go func() {
		approved, err := d.frontend.AwaitAdminApproval(ctx, originalMsg, songInfo, songURL, trackMood,
			d.config.App.ConfirmAdminTimeoutSecs)
		if err != nil {
			errorResult <- err
			return
		}
		adminResult <- approved
	}()
}

// startCommunityApproval starts the community approval process in a goroutine..
func (d *Dispatcher) startCommunityApproval(ctx context.Context, communityResult chan bool, errorResult chan error,
	originalMsg *chat.Message, approvalMsgID string, communityThreshold int) {
	go func() {
		approved, err := d.frontend.AwaitCommunityApproval(ctx, approvalMsgID, communityThreshold,
			d.config.App.ConfirmAdminTimeoutSecs, originalMsg.SenderID)
		if err != nil {
			errorResult <- err
			return
		}
		communityResult <- approved
	}()
}

// handleConcurrentApprovalResults handles the results from concurrent approval processes.
func (d *Dispatcher) handleConcurrentApprovalResults(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, trackID, songInfo, approvalMsgID string,
	adminResult, communityResult chan bool, errorResult chan error) {
	select {
	case approved := <-adminResult:
		d.handleApprovalResult(ctx, msgCtx, originalMsg, trackID, songInfo, approvalMsgID, approved, "admin")
	case approved := <-communityResult:
		d.handleCommunityApprovalResult(ctx, msgCtx, originalMsg, trackID, songInfo, approvalMsgID,
			approved, adminResult, errorResult)
	case err := <-errorResult:
		d.logger.Error("Approval process failed", zap.Error(err))
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.admin.process_failed"))
	case <-ctx.Done():
		d.handleApprovalResult(ctx, msgCtx, originalMsg, trackID, songInfo, approvalMsgID, false, "timeout")
	}
}

// handleCommunityApprovalResult handles community approval results and fallback to admin if needed.
func (d *Dispatcher) handleCommunityApprovalResult(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, trackID, songInfo, approvalMsgID string, approved bool,
	adminResult chan bool, errorResult chan error) {
	if approved {
		d.frontend.CancelAdminApproval(ctx, originalMsg)
		d.handleApprovalResult(ctx, msgCtx, originalMsg, trackID, songInfo, approvalMsgID, true, "community")
		return
	}

	// Community approval failed, wait for admin
	select {
	case approved := <-adminResult:
		d.handleApprovalResult(ctx, msgCtx, originalMsg, trackID, songInfo, approvalMsgID, approved, "admin")
	case err := <-errorResult:
		d.logger.Error("Admin approval failed", zap.Error(err))
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.admin.process_failed"))
	case <-ctx.Done():
		d.handleApprovalResult(ctx, msgCtx, originalMsg, trackID, songInfo, approvalMsgID, false, "timeout")
	}
}

// awaitAdminApprovalOnly handles only admin approval (legacy behavior).
func (d *Dispatcher) awaitAdminApprovalOnly(
	ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	trackID, songInfo, songURL, trackMood, approvalMsgID string,
) {
	approved, err := d.frontend.AwaitAdminApproval(ctx, originalMsg, songInfo, songURL, trackMood,
		d.config.App.ConfirmAdminTimeoutSecs)
	if err != nil {
		d.logger.Error("Admin approval failed", zap.Error(err))
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.admin.process_failed"))
		return
	}

	d.handleApprovalResult(ctx, msgCtx, originalMsg, trackID, songInfo, approvalMsgID, approved, "admin")
}

// handleApprovalResult processes the approval result regardless of source.
func (d *Dispatcher) handleApprovalResult(
	ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message, trackID, songInfo, approvalMsgID string,
	approved bool, approvalSource string,
) {
	// Delete the admin approval required message
	if approvalMsgID != "" {
		if deleteErr := d.frontend.DeleteMessage(ctx, originalMsg.ChatID, approvalMsgID); deleteErr != nil {
			d.logger.Debug("Failed to delete admin approval message", zap.Error(deleteErr))
		}
	}

	if approved {
		d.logger.Info("Song addition approved",
			zap.String("user", originalMsg.SenderName),
			zap.String("song", songInfo),
			zap.String("approval_source", approvalSource))

		// Skip individual approval message - will be combined with success message
		d.executePlaylistAddAfterApproval(ctx, msgCtx, originalMsg, trackID, approvalSource)
	} else {
		d.logger.Info("Song addition denied",
			zap.String("user", originalMsg.SenderName),
			zap.String("song", songInfo),
			zap.String("approval_source", approvalSource))

		// The claim taken when the request was accepted goes back, so somebody
		// else can ask for this track rather than being told it is a duplicate
		// of something that never played.
		d.releaseRequest(trackID)

		// Notify user of denial
		d.replyPrivately(ctx, originalMsg, i18n.T("admin.denied"))

		// React with thumbs down on the original request
		if err := d.frontend.React(ctx, originalMsg.ChatID, originalMsg.ID, thumbsDownReaction); err != nil {
			d.logger.Warn("Failed to react with thumbs down on denied song request",
				zap.String("chatID", originalMsg.ChatID),
				zap.String("messageID", originalMsg.ID),
				zap.Error(err))
		}
	}
}

// executePlaylistAddAfterApproval performs playlist addition after approval with appropriate messaging.
func (d *Dispatcher) executePlaylistAddAfterApproval(
	ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message, trackID, approvalSource string) {
	msgCtx.State = StateAddToPlaylist

	// Check if this was a priority request that needs special handling
	if msgCtx.IsPriority {
		d.executePriorityQueue(ctx, msgCtx, originalMsg, trackID)
		return
	}

	// Show it in the room's queue now that it has been approved. A request we
	// cannot describe is refused, for the same reason as on the direct path: an
	// entry nobody can see is an entry nobody can vote on or take out.
	entry := d.enqueueRequest(ctx, d.resolveTrack(ctx, msgCtx, trackID), originalMsg.SenderName, originalMsg.SenderID)
	if entry == nil {
		d.releaseRequest(trackID)
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.spotify.not_found"))

		return
	}

	// Add track to playlist and wake up queue manager.
	if err := d.addToPlaylistAndWakeQueueManager(ctx, trackID); err != nil {
		d.withdrawRequest(ctx, entry)
		d.releaseRequest(trackID)
		d.logger.Error("Failed to add to playlist",
			zap.String("trackID", trackID),
			zap.Error(err))
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.playlist.add_failed"))
		return
	}

	// React with thumbs up
	if reactErr := d.frontend.React(ctx, originalMsg.ChatID, originalMsg.ID, thumbsUpReaction); reactErr != nil {
		d.logger.Error("Failed to react with thumbs up", zap.Error(reactErr))
	}

	// Send appropriate success message based on approval source
	switch approvalSource {
	case "admin":
		d.reactAddedAfterApproval(ctx, msgCtx, originalMsg, trackID)
	case "community":
		d.reactAddedAfterCommunityApproval(ctx, msgCtx, originalMsg, trackID)
	default:
		// Fallback for unknown approval sources
		d.reactAdded(ctx, msgCtx, originalMsg, trackID)
	}
}

// getQueueApprovalMessageKey determines the correct message key based on auto-approval status.
func getQueueApprovalMessageKey(baseKey string, autoApprove bool) string {
	if !autoApprove {
		return baseKey
	}
	switch baseKey {
	case "bot.queue_management":
		return "bot.queue_management_auto"
	case "bot.queue_replacement":
		return "bot.queue_replacement_auto"
	default:
		return baseKey
	}
}

// sendQueueTrackApprovalMessage sends an queue approval message with fallback to regular text.
func (d *Dispatcher) sendQueueTrackApprovalMessage(
	ctx context.Context, trackID string, track *Track, messageKey, logContext string,
	autoApprove bool, mood, newTrackMood string,
) {
	d.announceArtwork(track)

	groupID := d.roomID()
	if groupID == "" {
		return
	}

	artist, title := d.trackNames(track)
	message := i18n.T(messageKey, artist, title, trackLinkTarget(track),
		d.trackMoodText(mood), d.trackMoodText(newTrackMood))

	if autoApprove {
		d.sendAutoApprovalMessage(ctx, groupID, trackID, track, message, logContext)
	} else {
		d.sendManualApprovalMessage(ctx, groupID, trackID, message, logContext)
	}
}

// sendAutoApprovalMessage sends an auto-approval message with automatic approval.
func (d *Dispatcher) sendAutoApprovalMessage(ctx context.Context, groupID, trackID string, track *Track,
	message i18n.Text, logContext string,
) {
	// For auto-approval: send plain text message (no interactive buttons)
	messageID, err := d.frontend.SendText(ctx, groupID, "", message)
	if err != nil {
		d.logger.Warn("Failed to send auto-approval "+logContext+" message", zap.Error(err))
		// Still auto-approve even if message sending failed
		go func(c context.Context, tid string) {
			time.Sleep(autoApprovalReactionDelay)
			d.handleQueueTrackDecision(c, tid, true)
		}(ctx, trackID)
		return
	}

	// Add thumbs up reaction for visual feedback
	if reactErr := d.frontend.React(ctx, groupID, messageID, chat.ReactionThumbsUp); reactErr != nil {
		d.logger.Debug("Failed to add thumbs up reaction for auto-approval", zap.Error(reactErr))
	}

	// Auto-approve after brief delay for visual effect
	go func(c context.Context, tid string) {
		time.Sleep(autoApprovalProcessDelay) // Longer delay so users can see the reaction
		d.handleQueueTrackDecision(c, tid, true)
	}(ctx, trackID)

	d.logger.Info("Sent auto-approval "+logContext+" message",
		zap.String("trackID", trackID),
		zap.String("messageID", messageID),
		zap.String("artist", track.Artist),
		zap.String("title", track.Title))
}

// sendManualApprovalMessage sends a manual approval message with interactive buttons.
func (d *Dispatcher) sendManualApprovalMessage(ctx context.Context, groupID, trackID string,
	message i18n.Text, logContext string,
) {
	// For manual approval: send interactive message with buttons
	messageID, err := d.frontend.SendQueueTrackApproval(ctx, groupID, trackID, message)
	if err != nil {
		d.logger.Warn("Failed to send "+logContext+" message", zap.Error(err))
		// If sending approval message fails, fall back to regular text
		if _, fallbackErr := d.frontend.SendText(ctx, groupID, "", message); fallbackErr != nil {
			d.logger.Warn("Failed to send fallback "+logContext+" message", zap.Error(fallbackErr))
		}
		return
	}

	// Start timeout tracking for this interactive approval message
	d.startQueueTrackApprovalTimeout(ctx, messageID, trackID, groupID)

	d.logger.Info("Sent "+logContext+" message with approval buttons",
		zap.String("trackID", trackID),
		zap.String("messageID", messageID))
}

// startQueueTrackApprovalTimeout starts timeout tracking for an queue approval message.
func (d *Dispatcher) startQueueTrackApprovalTimeout(ctx context.Context, messageID, trackID, chatID string) {
	timeoutSecs := d.config.App.QueueTrackApprovalTimeoutSecs
	if timeoutSecs <= 0 {
		return // Timeout disabled
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSecs)*time.Second)

	approvalCtx := &queueApprovalContext{
		trackID:    trackID,
		chatID:     chatID,
		messageID:  messageID,
		expiresAt:  time.Now().Add(time.Duration(timeoutSecs) * time.Second),
		cancelFunc: cancel,
	}

	d.queueManagementMutex.Lock()
	d.pendingApprovalMessages[messageID] = approvalCtx
	d.queueManagementMutex.Unlock()

	// Start timeout goroutine. timeoutCtx derives from the caller's ctx, so this
	// is already request-scoped; gosec cannot see through context.WithTimeout.
	// #nosec G118 -- timeoutCtx is derived from the caller's ctx.
	go d.handleQueueTrackApprovalTimeout(timeoutCtx, messageID)
}

// handleQueueTrackApprovalTimeout handles timeout expiry for queue approval messages.
func (d *Dispatcher) handleQueueTrackApprovalTimeout(ctx context.Context, messageID string) {
	<-ctx.Done()

	// Check if timeout expired (not canceled by approval/denial)
	if ctx.Err() == context.DeadlineExceeded {
		trackID, chatID, flowID, claimed := d.claimTimedOutApproval(messageID)
		if !claimed {
			return // Already answered, by a click or by an earlier auto-accept.
		}

		d.logger.Info("Queue approval timed out, auto-accepting track",
			zap.String("trackID", trackID),
			zap.String("messageID", messageID))

		// The flow is finished either way: the one track it was waiting on has
		// just been taken out of it.
		defer d.removeQueueManagementFlow(flowID)

		// Create a fresh context for post-timeout operations (the original ctx is expired)
		// We must use context.Background() here because ctx has exceeded its deadline.
		const postTimeoutOperationTimeout = 10 * time.Second
		freshCtx, cancel := context.WithTimeout(context.Background(), postTimeoutOperationTimeout)
		defer cancel()

		// Actually add the track to queue and playlist
		//nolint:contextcheck // Parent context is intentionally expired; we need a fresh context
		if err := d.addApprovedQueueTrack(freshCtx, trackID); err != nil {
			d.logger.Error("Failed to add auto-accepted queue track",
				zap.String("trackID", trackID),
				zap.Error(err))
		}

		// Remove approval buttons to show auto-acceptance
		//nolint:contextcheck // Parent context is intentionally expired; we need a fresh context
		d.removeQueueTrackApprovalButtons(freshCtx, chatID, messageID)
	}
}

// claimTimedOutApproval takes a timed-out suggestion out of both the message
// record and its flow, and reports whether this caller got it.
//
// Both deletions happen under one lock, which is the fix: the timeout handler
// used to delete only the message record and leave the track sitting in
// PendingTracks, so a button click arriving after the auto-accept found it still
// pending and added the same track a second time. Whoever removes it from the
// flow owns it, and that is now this function or handleQueueTrackDecision,
// never both.
func (d *Dispatcher) claimTimedOutApproval(messageID string) (trackID, chatID, flowID string, claimed bool) {
	d.queueManagementMutex.Lock()
	defer d.queueManagementMutex.Unlock()

	approvalCtx, exists := d.pendingApprovalMessages[messageID]
	if !exists {
		return "", "", "", false
	}

	trackID = approvalCtx.trackID
	chatID = approvalCtx.chatID

	delete(d.pendingApprovalMessages, messageID)

	for _, flow := range d.queueManagementFlows {
		if _, pending := flow.PendingTracks[trackID]; !pending {
			continue
		}

		delete(flow.PendingTracks, trackID)

		return trackID, chatID, flow.FlowID, true
	}

	// The track has already left its flow, so a decision has been made for it.
	d.logger.Debug("Queue approval timed out for a track already answered",
		zap.String("trackID", trackID),
		zap.String("messageID", messageID))

	return "", "", "", false
}

// removeQueueTrackApprovalButtons removes approval buttons from an queue message.
func (d *Dispatcher) removeQueueTrackApprovalButtons(ctx context.Context, chatID, messageID string) {
	// Retire the prompt's controls without touching its text, so the room keeps
	// the record of what was asked.
	if err := d.editMessageToRemoveButtons(ctx, chatID, messageID); err != nil {
		d.logger.Debug("Could not edit message to remove buttons (platform may not support editing)",
			zap.String("messageID", messageID),
			zap.Error(err))
	}

	// React with thumbs up to indicate auto-acceptance
	if err := d.frontend.React(ctx, chatID, messageID, thumbsUpReaction); err != nil {
		d.logger.Debug("Could not react to queue message (platform may not support reactions)",
			zap.String("messageID", messageID),
			zap.Error(err))
	}
}

// editMessageToRemoveButtons retires a prompt's interactive controls.
func (d *Dispatcher) editMessageToRemoveButtons(ctx context.Context, chatID, messageID string) error {
	return d.frontend.RemoveMessageControls(ctx, chatID, messageID)
}

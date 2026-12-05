package core

import (
	"context"
	"time"

	"djalgorhythm/internal/chat"
)

const (
	thumbsUpReaction   = chat.ReactionThumbsUp
	thumbsDownReaction = chat.ReactionThumbsDown

	// Track info fallback constants.
	unknownArtist = "Unknown"
	unknownTrack  = "Track"

	// Shadow queue constants
	// Track fetching constants.
	maxTracksToFetch = 10 // Maximum tracks to fetch at once

	// minQueuePushLead floors how late the next track may be handed to Spotify.
	// Spotify prefetches the upcoming track well before the current one ends, so
	// a push that lands inside the last few seconds can lose to its own pick.
	minQueuePushLead = 5 * time.Second

	// minQueueCheckDelay keeps the queue loop from spinning when the moment it
	// is aiming at has already passed.
	minQueueCheckDelay = 2 * time.Second

	// Track source constants.
	sourcePlaylist  = "playlist"
	sourcePriority  = "priority"
	sourceQueueFill = "queue-fill"
)

// ShadowQueueItem represents a track in our shadow queue for reliable queue management.
//
// It is also the record of what the room's queue may show as already handed to
// Spotify, which is why it carries the display fields: Spotify's own queue
// endpoint cannot answer that question (see committedHead), and a lookup per
// entry would be an API call per row.
type ShadowQueueItem struct {
	TrackID  string        // Spotify track ID
	Duration time.Duration // Track duration
	Source   string        // sourcePlaylist, sourceQueueFill, sourcePriority
	AddedAt  time.Time     // When we added this item

	// QueuedWhilePlaying is the track that was playing when we handed this one
	// over, and it is how reconciliation tells "not yet" from "already gone".
	// Comparing against the previously seen track instead cannot see a track
	// that follows itself. Empty when the player could not be read, which
	// leaves the age reaper as the only backstop for this entry.
	QueuedWhilePlaying string

	Title      string
	Artist     string
	ArtworkURL string
}

// PriorityTrackInfo stores information about a priority track for resume logic.
type PriorityTrackInfo struct {
	ResumeSongID string // ID of song that was playing before priority interruption
}

// queueApprovalContext tracks pending queue track approval messages with timeout information.
type queueApprovalContext struct {
	trackID    string
	chatID     string
	messageID  string
	expiresAt  time.Time
	cancelFunc context.CancelFunc
}

// QueueManagementFlow represents a single queue management flow with its own rejection tracking.
type QueueManagementFlow struct {
	FlowID         string            // Unique identifier for this flow
	RejectionCount int               // Number of rejections in this flow
	PendingTracks  map[string]string // trackID -> track name for tracks pending in this flow
	CreatedAt      time.Time         // When this flow was started
}

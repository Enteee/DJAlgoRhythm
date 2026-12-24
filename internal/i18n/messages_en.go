package i18n

// englishMessages is the reference catalog. Every other language is checked
// against it, and every missing key anywhere falls back to it.
//
// Placeholders are explicitly indexed (%[1]s, %[2]d) rather than positional.
// fmt.Sprintf is positional, so a translation that puts the song title before
// the artist would silently swap the two arguments; with indexes a translator
// can order a sentence naturally and still name the right thing. The tests
// enforce that every language uses the same set of indexes for a given key.
var englishMessages = map[string]string{
	// Error messages
	"error.spotify.extract_track_id": "Couldn't extract Spotify track ID from the link",
	"error.llm.no_provider":          "I couldn't guess. Could you send me a spotify link to the song?",
	"error.spotify.search_failed":    "I couldn't search Spotify. Please try again.",
	"error.spotify.no_matches":       "Couldn't find matching songs on Spotify. Could you be more specific?",
	"error.generic":                  "Something went wrong. Please try again.",
	"error.spotify.not_found":        "Couldn't find on Spotify—mind clarifying?",
	"error.admin.process_failed":     "Admin approval process failed",
	"error.playlist.add_failed":      "Failed to add track to playlist",

	// Questions and prompts
	"prompt.alternatives":  "Not that one? Maybe one of these:\n\n%[1]s\n\nWhich one do you mean?",
	"prompt.alternative":   "%[1]d. [**%[3]s**](%[4]s) · %[2]s%[5]s%[6]s",
	"prompt.none_of_those": "None of those",
	"prompt.refine_request": "Sorry, I couldn't find it. " +
		"Try again with the artist and the title, or send me the song's Spotify link. " +
		"You can look for it here: [search Spotify](%[1]s)",
	"prompt.which_song": "Which song do you mean by that?",
	"prompt.enhanced_approval": "🎵 Found: [**%[2]s**](%[5]s) · %[1]s%[3]s%[4]s\n\n🎯 Track mood: %[6]s\n\n" +
		"Is this what you're looking for?",

	// Format helpers composed into the prompts above
	"format.mood_lounge":      "Lounge",
	"format.mood_dinner":      "Dinner",
	"format.mood_party":       "Party",
	"format.mood_full_energy": "Full Energy",
	"format.mood_cooldown":    "Cooldown",
	"format.mood_christmas":   "Christmas",
	"format.mention":          "%[1]s %[2]s",
	"format.unknown_artist":   "Unknown artist",
	"format.unknown_title":    "Unknown track",
	"format.unknown_mood":     "unknown style",
	"format.track_line":       "• [%[1]s - %[2]s](%[3]s)\n",
	"format.unknown_track":    "• Unknown track (ID: %[1]s)\n",
	"format.more_tracks":      "... and %[1]d more",
	"format.no_tracks_queued": "No tracks currently queued",
	"format.album":            " (Album: %[1]s)",
	"format.year":             " (%[1]d)",

	// Admin approval messages
	"admin.approval_required_community": "⏳ Admin Approval Required\n\n🎵 [%[1]s - %[2]s](%[5]s)%[3]s%[4]s\n\n" +
		"🎯 Track mood: %[6]s\n\n" +
		"Waiting for admin approval or react with 👍 below if you like this as well " +
		"(%[7]d+ reactions needed for community approval).",
	"admin.denied": "❌ Admin denied the song request.",
	"admin.approval_prompt": "🎵 **Admin Approval Required**\n\n" +
		"User: %[1]s\nSong: [%[2]s](%[3]s)\n\n🎯 Track mood: %[4]s\n\n" +
		"Do you approve adding this song to the playlist?",

	// Success messages
	"success.track_added":                  "Added: [%[1]s - %[2]s](%[3]s)",
	"success.admin_approved_and_added":     "✅ Admin approved and added: [%[1]s - %[2]s](%[3]s)",
	"success.community_approved_and_added": "✅ Community approved and added: [%[1]s - %[2]s](%[3]s)",
	"success.track_priority_playing":       "🚀 Up next: [%[1]s - %[2]s](%[3]s)",
	"success.track_priority_queued":        "🚀 Queued, right after what is already lined up: [%[1]s - %[2]s](%[3]s)",
	"success.duplicate":                    "Already waiting or playing. Vote it up with 👍 in the queue.",
	"success.played_recently":              "Played not long ago. Ask again in %[1]d min, or ask an admin.",

	// Bot status messages
	"bot.name":     "DJAlgoRhythm",
	"bot.startup":  "🎵 I am now online and ready to add music to your playlist!\n\n📀 [Playlist](%[1]s)",
	"bot.shutdown": "🎵 I am going offline. See you later!\n\n📀 [All songs from this session](%[1]s)",
	"bot.help_message": "🎵 DJAlgoRhythm Music Bot Help\n\n" +
		"I can help you add songs to the playlist! Here's how:\n\n" +
		"📍 Send Spotify Links:\n" +
		"Just paste a Spotify track link and I'll add it immediately.\n\n" +
		"🔗 Send Other Music Links:\n" +
		"YouTube, Apple Music, etc. - I'll find the matching song on Spotify.\n\n" +
		"✍️ Free Text Requests:\n" +
		"Just write what you want to hear:\n" +
		"• \"Play Arctic Monkeys\"\n" +
		"• \"Add Bohemian Rhapsody by Queen\"\n" +
		"• \"Some chill lofi beats\"\n\n" +
		"⚡ Priority Requests (Admins):\n" +
		"Prefix with \"prio:\" to play next:\n" +
		"• \"prio: Song Name\"\n\n" +
		"👥 Approval System:\n" +
		"Some songs may require admin approval or community votes.\n\n" +
		"Just send your request and I'll take care of the rest! 🎶",

	// Queue management messages
	"bot.track_refused": "⚠️ Spotify would not play [%[2]s - %[1]s](%[3]s)" +
		", so it left the queue. Maybe ask for another version?",
	"bot.mood_changed":             "%[1]s The mood is now %[2]s. The AI DJ and the big screen follow.",
	"bot.not_this_music":           "🚫 Not tonight: no more %[1]s.",
	"bot.not_this_music_style":     "🚫 Not tonight: no more %[1]s, and the DJ steers clear of %[2]s from now on.",
	"bot.request_blocked_artist":   "🚫 %[1]s is off tonight's list. Try something else?",
	"admin.approval_avoided_style": "🚫 This sounds like %[1]s, which tonight's avoid list keeps out, so it needs a yes first.\n\n%[2]s",
	"bot.social_off":               "🎧 The DJ plays on its own for now. Requests, votes and chat are paused: just enjoy the music.",
	"bot.quiz_on": "🎲 Song quiz! The next songs play hidden. " +
		"Guess title and artist in the chat; the year earns a bonus point. Requests wait until the quiz is over.",
	"bot.quiz_round":           "🎲 Round %[1]d: who knows this one?",
	"bot.quiz_winner":          "🎉 %[1]s got it: [%[2]s - %[3]s](%[4]s) (%[5]v), +%[6]d",
	"bot.quiz_nobody":          "⏱️ Nobody got it: [%[1]s - %[2]s](%[3]s) (%[4]v)",
	"bot.quiz_year_bonus":      " 📅 %[1]s knew the year: +%[2]d",
	"bot.quiz_off":             "🏁 Song quiz over! The scores:\n%[1]s",
	"bot.quiz_off_empty":       "🏁 Song quiz over. Requests are back.",
	"bot.quiz_requests_paused": "🎲 The song quiz is on: requests wait until it's over.",
	"format.quiz_place":        "%[1]d. %[2]s: %[3]d\n",
	"bot.social_on":            "🎉 The social playlist is back: ask for songs, vote and chat again.",
	"bot.playlist_cleared": "🧹 Fresh start! The playlist is cleared. On now: [%[1]s - %[2]s](%[3]s)\n\n" +
		"🎯 Mood: %[4]s\n\n" +
		"Request away, the AI DJ carries on from here.",
	"bot.queue_management": "🤖 Playlist is running low! Added: [%[1]s - %[2]s](%[3]s)\n\n" +
		"💭 Current mood: %[4]s\n🎯 New track mood: %[5]s\n\n" +
		"Please add more songs to keep the music going!",
	"bot.queue_management_auto": "🤖 Playlist is running low! Auto-adding: [%[1]s - %[2]s](%[3]s)\n\n" +
		"💭 Current mood: %[4]s\n🎯 New track mood: %[5]s\n\n" +
		"✅ Added automatically after multiple rejections.",
	"bot.queue_replacement": "🔄 Replacement track suggested: [%[1]s - %[2]s](%[3]s)\n\n" +
		"💭 Current mood: %[4]s\n🎯 New track mood: %[5]s\n\nDo you approve this replacement?",
	"bot.queue_replacement_auto": "🔄 Auto-adding replacement: [%[1]s - %[2]s](%[3]s)\n\n" +
		"💭 Current mood: %[4]s\n🎯 New track mood: %[5]s\n\n" +
		"✅ Added automatically after multiple rejections.",

	// Playlist monitoring messages
	"bot.shuffle_warning": "⚠️ Warning: Shuffle is enabled!\n\n" +
		"🔀 Please turn off shuffle for optimal auto-DJing. " +
		"Shuffle interferes with track order and queueing.",
	"bot.repeat_warning": "⚠️ Warning: Repeat is set to track!\n\n" +
		"🔁 Please change repeat mode to 'off' or 'playlist' for auto-DJing. " +
		"Track repeat prevents playlist progression.",

	// Device notifications
	"admin.no_active_device": "🔇 No active Spotify device found!\n\n" +
		"💡 Open Spotify and start playing from any playlist to activate a device.",

	// Shown when both shuffle and repeat need fixing at once.
	"bot.playback_settings_warning": "⚠️ Warning: Shuffle is on and repeat is set to a single track!\n\n" +
		"🔀🔁 Please turn shuffle off and set repeat to 'off' or 'playlist', otherwise I cannot keep the music moving.",

	// Spotify lookup failures
	"error.spotify.track_info": "I could not read that track's details.",

	// Queue sync notifications
	"admin.queue_sync_warning": "🚨 Queue Sync Issue Detected!\n\n" +
		"The queue may be out of sync. Queued tracks:\n%[1]s\n" +
		"💡 To fix: Play any of the above tracks in Spotify to resync the queue.",
}

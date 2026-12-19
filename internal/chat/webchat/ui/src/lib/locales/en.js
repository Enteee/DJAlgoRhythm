// The source of truth for the interface's own strings.
//
// Every other locale is checked against this file by scripts/check-locales.mjs,
// so a key added here but nowhere else fails `make check` rather than quietly
// showing English at the party.
//
// Placeholders are {named}, never positional. The aria labels splice a track
// title mid-sentence and German needs it somewhere else entirely; a translator
// who moves {title} cannot get it wrong, where a second %s silently could.
//
// A value that is an object is a plural: `other` is required, `one` wherever the
// language has it, selected by Intl.PluralRules. French puts zero in the
// singular, which is why this is not a hand-rolled n === 1.

export default {
  // Top bar. This is a flex row that already wraps on a phone, so bar.queue and
  // bar.invite have a hard budget of about 12 characters in every language.
  // German says "Queue"; "Warteschlange" does not fit here.
  'bar.reconnecting': 'reconnecting…',
  'bar.online': { one: '{count} online', other: '{count} online' },
  'bar.queue': 'Queue',
  'bar.invite': 'Invite',
  'bar.adminBadge': 'admin',
  'bar.nameLabel': 'Your display name',
  'bar.namePending': '…',
  'bar.language': 'Language',
  'bar.languageCycle': 'All languages',
  'bar.fullscreen': 'Fullscreen',
  'bar.exitFullscreen': 'Leave fullscreen',

  // The chat log.
  'chat.empty':
    'Say hello, or name a song. Spotify links go straight in; anything else gets matched for you.',
  'chat.typing': { one: '{names} is typing…', other: '{names} are typing…' },
  'chat.typingSeveral': 'several people are typing…',
  'chat.jumpUnread': { one: 'Jump to {count} new message', other: 'Jump to {count} new messages' },
  'chat.jumpLatest': 'Jump to the latest messages',
  'chat.unreadOverflow': '99+',
  'chat.closePanel': 'Close panel',

  'loading.connecting': 'Connecting to the room…',
  'loading.stillTrying':
    'Still trying. Invite links change when the DJ restarts — ask for a fresh one if this does not clear.',

  // Shown while the bot is not logged into Spotify. Only admins get the button.
  'spotify.adminPrompt': 'Spotify is not connected yet. Log in to start taking requests.',
  'spotify.connect': 'Connect Spotify',
  'spotify.guestWaiting': 'The DJ is still connecting Spotify. Requests start as soon as that is done.',

  // The read-only big-screen view at /chat/screen, read from across a room.
  'screen.nowPlaying': 'Now playing',
  'screen.requestedBy': 'requested by {name}',
  'screen.nothingPlaying': 'Nothing is playing. Start playback in Spotify and requests will follow.',
  'screen.chat': 'Chat',
  'screen.joinTitle': 'Request a song',
  'screen.joinHint': 'Scan to join the chat',
  'screen.wifiTitle': 'Join the WiFi',
  'screen.wifiAlt': 'QR code for the WiFi network {ssid}',
  'screen.wifiHint': 'Scan to join. The chat opens by itself, or tap “Sign in to network”.',
  'wifi.name': 'Network',
  'wifi.password': 'Password',

  // A single message.
  'message.privateTag': 'only you',
  'message.ignoredTag': 'ignored',
  'message.ignoredHint': 'The DJ took this for chat, not a song request. Rephrase it if you meant a song.',
  'message.quoteGone': 'original message is no longer here',
  'message.reactionCount': { one: '{count} reaction', other: '{count} reactions' },
  'message.pickReaction': 'Pick a reaction',
  'message.pickReactionGlyph': '+',
  'message.reply': 'reply',
  'message.replyPlaceholder': 'Reply to {name}…',
  'message.replyLabel': 'Your reply',
  'message.waitingAdmin': 'Waiting for an admin…',
  'message.waitingRequester': 'Waiting for the requester…',

  // A question the bot asked.
  'question.answerPlaceholder': 'Your answer…',
  'question.answerLabel': 'Your answer',
  'question.send': 'Reply',
  'question.yes': '👍 Yes',
  'question.no': '👎 No',

  // The composer.
  'composer.placeholder': 'Request a song, or just chat…',
  'composer.label': 'Message',

  // Shared.
  'common.send': 'Send',
  'common.cancel': 'Cancel',

  // Choosing a name, the first screen every guest sees.
  'name.title': 'What should we call you?',
  'name.hint': 'Everyone in the room sees this. You can change it later.',
  'name.placeholder': 'Your name',
  'name.label': 'Display name',
  'name.dialogLabel': 'Choose a display name',
  'name.submit': 'Join the chat',
  'bar.help': 'How it works',
  'welcome.title': 'Welcome to the party!',
  'welcome.askLabel': 'Ask for a song',
  'welcome.askText': 'Just write it: a title, an artist, or “something to dance to”.',
  'welcome.linkLabel': 'Or paste a link',
  'welcome.linkText': 'Spotify, YouTube, Apple Music, SoundCloud and more.',
  'welcome.voteLabel': 'Vote',
  'welcome.voteText': 'Open {queue} to move songs up or down, or react with 👍 🔥 or 👎.',
  'welcome.help': 'Ask me for help any time.',
  'welcome.go': 'Let’s go',
  'name.admin': 'You joined through the admin link.',

  // The emoji picker.
  'emoji.dialogLabel': 'Pick a reaction',
  'emoji.react': 'React with {emoji}',
  'emoji.customPlaceholder': 'Any emoji…',
  'emoji.customLabel': 'Custom emoji',
  'emoji.add': 'Add',

  // The invite panel.
  'invite.title': 'Invite people',
  'invite.close': 'Close invites',
  'invite.tabGuest': 'Guest',
  'invite.tabAdmin': 'Admin',
  'invite.adminWarning':
    'The admin link grants playback control and priority requests. Share it only with people you trust. It stops working when the server restarts.',
  'invite.guestHint': 'Anyone who scans this can join the room and request songs.',
  'invite.qrAltGuest': 'QR code for the guest invite link',
  'invite.qrAltAdmin': 'QR code for the admin invite link',
  'invite.qrPending': 'Preparing the QR code…',
  'invite.copy': 'Copy link',
  'invite.copied': 'Copied',
  'invite.wifiHint': 'Friends scan this to join the WiFi; the chat opens by itself.',
  'invite.copyPassword': 'Copy password',

  // The queue panel. queue.skip stays a bare verb: a full phrase overflows the
  // panel header in German and French.
  'queue.title': 'Up next',
  'queue.count': { one: '{count} in queue', other: '{count} in queue' },
  'queue.skip': 'Skip current',
  'queue.close': 'Close the queue',
  'queue.empty': 'Nothing queued yet. Name a song in the chat and it turns up here.',
  'queue.waitNext': 'next',
  'queue.waitSoon': 'soon',
  'queue.waitMinutes': { one: 'in {count} min', other: 'in {count} min' },
  'queue.byBot': 'picked by the bot',
  'queue.lockedTitle': 'Already queued with Spotify, so it can no longer be moved',
  'queue.locked': 'locked',
  'queue.voteUp': 'Vote {title} up',
  'queue.voteDown': 'Vote {title} down',
  'queue.playNext': 'Play {title} next',
  'queue.remove': 'Remove {title} from the queue',
  // One whole sentence rather than a spliced fragment: German and French move
  // the verb, so "track is" / "tracks are" cannot be translated in isolation.
  'queue.committedNote': {
    one: 'The first track is already with Spotify and cannot be reordered. Voting decides the order of everything below.',
    other:
      'The first {count} tracks are already with Spotify and cannot be reordered. Voting decides the order of everything below.',
  },

  // Refusals from the server. It sends a stable code; the wording is ours, so
  // that a notice already on screen stays correct through a language switch.
  'error.generic': 'Something went wrong. Try again.',
  'error.unknownAction': "I didn't understand that.",
  'error.unknownQuestion': 'That question has already been answered.',
  'error.notYourQuestion': "That question was for someone else.",
  'error.adminOnly': 'Only admins can do that.',
  'error.emptyMessage': 'Nothing to send.',
  'error.nameRequired': 'Pick a name first.',
  'error.noQueueControl': 'The queue cannot be changed right now.',
  'error.votingTooFast': 'Slow down — too many votes.',
  'error.queueEntryGone': 'That track is already queued and can no longer be changed.',
  'error.noPlayback': 'No active Spotify device to control.',
  'error.unsupportedLanguage': 'That language is not available.',
  'error.queueActionFailed': 'Could not change the queue. Try again.',
  'error.copyFailed': 'Could not copy; select the link and copy it manually.',
  // The people list, where admins promote and demote.
  'people.title': { one: '{count} person here', other: '{count} people here' },
  'people.open': 'Who is here',
  'people.close': 'Close the people list',
  'people.you': '(you)',
  'people.viaLink': 'Joined with the admin link',
  'people.makeAdmin': 'Make admin',
  'people.removeAdmin': 'Remove admin',
  'people.confirm': 'Sure?',
  'people.hint': 'Admins who joined with the admin link cannot be removed. Promotions last until the DJ restarts.',
  'notice.nowAdmin': 'You are now an admin.',
  'notice.noLongerAdmin': 'You are no longer an admin.',
  'screen.online': { one: '{count} online', other: '{count} online' },
  'screen.awardTwins': { one: 'Taste twins: {a} & {b}, {count} song in common', other: 'Taste twins: {a} & {b}, {count} songs in common' },
  'screen.awardBridge': { one: 'The bridge: {name} links {count} crew', other: 'The bridge: {name} links {count} crews' },
  'screen.awardTrendsetter': {
    one: 'Trendsetter: {name}, {count} upvote for “{title}”',
    other: 'Trendsetter: {name}, {count} upvotes, most for “{title}”',
  },
  'screen.onlineMore': '+{count} more',
  'screen.badge.admin': 'Admin',
  'screen.badge.playing': 'Behind the song playing now',
  'screen.badge.trendsetter': 'Trendsetter',
  'screen.badge.twins': 'Taste twins',
  'screen.badge.bridge': 'The bridge',
  'screen.badge.upvoter': 'Top upvoter',
  'screen.badge.downvoter': 'Top downvoter',
  'screen.awardUpvoter': {
    one: 'Top upvoter: {name}, {count} song cheered on',
    other: 'Top upvoter: {name}, {count} songs cheered on',
  },
  'screen.awardDownvoter': {
    one: 'Top downvoter: {name}, {count} song sent to sleep',
    other: 'Top downvoter: {name}, {count} songs sent to sleep',
  },
  'error.unknownUser': 'That person has left.',
  'error.ownRole': 'You cannot change your own role.',
  'error.linkAdmin': 'Admins who joined with the admin link cannot be removed.',
  // The Devices panel (appliance only).
  'bar.devices': 'Devices',
  'devices.title': 'WiFi devices',
  'devices.close': 'Close devices',
  'devices.empty': 'Nobody is on the WiFi yet.',
  'devices.connected': 'On the WiFi now',
  'devices.away': 'Not connected',
  'devices.private': 'private address',
  'devices.internet': 'Internet',
  'devices.noInternet': 'No internet',
  'devices.confirmGrant': 'Give internet?',
  'devices.confirmRevoke': 'Take it away?',
  'devices.hint': 'Devices with internet (speakers, or a phone setting them up) can also reach each other. Guests only ever see the chat. Remembered across restarts; uses the box’s data.',
  'error.noDeviceControl': 'Devices can only be managed on the DJAlgoRhythm box.',
  'error.devicesUnavailable': 'The box did not answer. Try again.',
  'bar.visuals': 'Visuals',
  'visuals.title': 'Big screen visuals',
  'visuals.close': 'Close visuals',
  'visuals.automatic': 'Automatic',
  'visuals.nothingPlaying': 'Nothing is playing. Each song brings its own look.',
  'error.unknownLook': 'There is no such look.',
  'error.nothingPlaying': 'Nothing is playing right now.',
  'bar.settings': 'Settings',
  'settings.title': 'Party settings',
  'settings.close': 'Close settings',
  'settings.loading': 'Loading the settings…',
  'settings.adminApproval': 'Admin approval',
  'settings.adminApprovalHint': 'Every song waits for an admin’s OK.',
  'settings.communityApproval': 'Community approval',
  'settings.communityApprovalHint': 'Enough 👍 from the room let a song past admin approval.',
  'settings.floodLimit': 'Flood limit',
  'settings.floodLimitHint': 'How many messages one person may send a minute.',
  'settings.lyrics': 'Lyrics',
  'settings.lyricsHint': 'Sing-along lyrics on the big screen.',
  'settings.screenLanguages': 'Big screen languages',
  'settings.screenLanguagesHint': 'The languages the big screen takes turns in, a minute each.',
  'settings.less': 'Less',
  'settings.more': 'More',
  'settings.off': 'Off',
  'settings.thumbs': { one: '{count} 👍', other: '{count} 👍' },
  'settings.perMinute': { one: '{count} a minute', other: '{count} a minute' },
  'settings.untilRestart': 'Changes last until the box restarts; then its startup settings apply again.',
  'error.invalidSettings': 'Those settings are out of range.',
  // Private messages between guests.
  'bar.privateUnread': { one: '🔒 {count}', other: '🔒 {count}' },
  'private.unreadHint': { one: '{count} unread private message', other: '{count} unread private messages' },
  'private.whileAway': { one: '🔒 {count} private message while you were away', other: '🔒 {count} private messages while you were away' },
  'private.suggestions': 'People you can write to privately',
  'private.show': 'Show',
  'private.dismiss': 'Dismiss',
  'private.composerTo': '🔒 Private to {name}',
  'private.notHere': '{name} isn’t here right now – they’ll see it when they’re back.',
  'private.backToRoom': 'Back to the room',
  'private.placeholder': 'Private message to {name}…',
  'private.message': '🔒 Private message',
  'private.messageTo': 'Private message to {name}',
  'private.block': '🚫 Block private messages',
  'private.unblock': '✅ Allow private messages again',
  'private.tagTo': '🔒 to {name}',
  'private.tagFrom': '🔒 only you two',
  'message.replyPrivately': 'reply privately',
  'settings.privateMessages': 'Private messages',
  'settings.privateMessagesHint': 'Guests can write to each other privately. Admins can’t read them.',
  'error.privateOff': 'Private messages are switched off.',
  'error.privateRefused': 'This person isn’t taking private messages from you.',
  'error.ownPrivate': 'You can’t write privately to yourself.',
  'error.tooFast': 'Slow down – too many messages.',
};

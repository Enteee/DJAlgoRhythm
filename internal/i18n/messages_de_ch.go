package i18n

// swissGermanMessages holds the Bärndütsch catalog.
//
// It falls back to German rather than English, so a key only belongs here when
// the dialect genuinely says it differently. There is no standard orthography
// for Bärndütsch; this is one consistent voice, not a correct one.
var swissGermanMessages = map[string]string{
	// Error messages
	"error.spotify.extract_track_id": "Ha d Spotify-Track-ID nid chönne us em Link useläse.",
	"error.llm.no_provider":          "Ha's nid chönne errate. Chasch mir äch e Spotify-Link vom Lied schicke?",
	"error.spotify.search_failed":    "Ha das nid chönne uf Spotify sueche. Bitte probiers nomau.",
	"error.spotify.no_matches":       "Ha kei passendi Lieder uf Spotify gfunde. Chasch es bitzeli genauer si?",
	"error.generic":                  "Öppis isch schief gloffe. Probier's haut nomau, bitte.",
	"error.spotify.not_found":        "Ha's uf Spotify nid gfunde – chasch das no chli erlüterä?",
	"error.admin.process_failed":     "D Admin-Freigab het nid funktioniert.",
	"error.playlist.add_failed":      "Ha's Lied nid chönne zur Playliste hinzuefüege.",

	// Questions and prompts
	"prompt.alternatives":  "Nöd de Richtig? Villicht eine vo dene:\n\n%[1]s\n\nWelle meinsch?",
	"prompt.alternative":   "%[1]d. [**%[3]s**](%[4]s) · %[2]s%[5]s%[6]s",
	"prompt.none_of_those": "Keine devo",
	"prompt.refine_request": "Schad, nöd gfunde. " +
		"Probier's nomal mit Künstler und Titel, oder schick mer de Spotify-Link vom Lied. " +
		"Do chasch danach sueche: [uf Spotify sueche](%[1]s)",
	"prompt.which_song":        "Weles Lied meinsch de gnau?",
	"prompt.enhanced_approval": "🎵 Gfunde: [**%[2]s**](%[5]s) · %[1]s%[3]s%[4]s\n\n🎯 Track-Stimmig: %[6]s\n\nIsch das z'richtige?",

	// Format helpers for prompts
	"format.album": " (Album: %[1]s)",
	"format.year":  " (%[1]d)",

	// Admin approval messages
	"admin.approval_required_community": "⏳ Admin-Freigab nötig\n\n🎵 [%[1]s - %[2]s](%[5]s)%[3]s%[4]s\n\n🎯 Track-Stimmig: %[6]s\n\n" +
		"Wart uf Admin-Freigab oder reagier mit 👍 we das o guet fingsch (%[7]d+ Reaktione für Community-Freigab nötig).",
	"admin.denied": "❌ Admin het z'Lied abglehnt.",
	"admin.approval_prompt": "🎵 *Admin-Freigab nötig*\n\nUser: %[1]s\nLied: [%[2]s](%[3]s)\n\n🎯 Track-Stimmig: %[4]s\n\n" +
		"Wottsch das Lied zur Playlist hinzuefüege?",

	// Success messages
	"success.track_added":                  "Hinzuegfüegt: [%[1]s - %[2]s](%[3]s)",
	"success.admin_approved_and_added":     "✅ Admin hets guetgeheisse und hinzuegfüegt: [%[1]s - %[2]s](%[3]s)",
	"success.community_approved_and_added": "✅ Community hets guetgeheisse und hinzuegfüegt: [%[1]s - %[2]s](%[3]s)",
	"success.track_priority_playing":       "🚀 As Nächschts: [%[2]s vom %[1]s](%[3]s)",
	"success.track_priority_queued":        "🚀 I de Warteschlange, grad nach dem wo scho dra isch: [%[2]s vom %[1]s](%[3]s)",
	"success.duplicate":                    "Isch scho i dr Playliste.",

	// Bot status messages
	"bot.name":     "DJAlgoRhythm",
	"bot.startup":  "🎵 Ig bi jetzt online und bereit för öii Musigwünsch!\n\n📀 [Playlist](%[1]s)",
	"bot.shutdown": "🎵 Ig ga offline. Bis spöter!\n\n📀 [Aui Lieder vo dere Session](%[1]s)",
	"bot.help_message": "🎵 DJAlgoRhythm Musig Bot Hiuf\n\n" +
		"Ig cha dir häufe Lieder zur Playlist hinzuzfüege! So geit's:\n\n" +
		"📍 Spotify Links schicke:\n" +
		"Eifach e Spotify Track Link schicke und ig füeges sofort hinzu.\n\n" +
		"🔗 Anderi Musig Links schicke:\n" +
		"YouTube, Apple Music, etc. - Ig finde z'passende Lied uf Spotify.\n\n" +
		"✍️ Freitextwünsch:\n" +
		"Schriib eifach was de wosch ghöre:\n" +
		"• \"Spiel Arctic Monkeys\"\n" +
		"• \"Füeg Bohemian Rhapsody vo Queen hinzu\"\n" +
		"• \"En bitzeli chili Lofi Beats\"\n\n" +
		"⚡ Prioritätswünsch (Admins):\n" +
		"Mit \"prio:\" wird's als nächsts gspielt:\n" +
		"• \"prio: Song Name\"\n\n" +
		"👥 Approval System:\n" +
		"Gwüssi Lieder bruche Admin-Freigab oder Community Votes.\n\n" +
		"Schick eifach din Wunsch und ig kümmer mi drum! 🎶",

	// Sent once, privately, to someone joining the web chat for the first time.
	"bot.welcome": "👋 Willkomme a de Party! Ig bi de DJ, und i däm Chat seisch mer, was söu laufe.\n\n" +
		"🎵 **Wünsch der es Lied:** schriibs eifach – „Bohemian Rhapsody vo Queen“, „öppis vo Daft Punk“ " +
		"oder „öppis zum Tanze“.\n" +
		"🔗 **Oder schick e Link** vo Spotify, YouTube, Apple Music, SoundCloud und meh.\n" +
		"🗳️ **Stimm ab:** mach d **Queue** uf und schiib Lieder ufe oder abe, " +
		"oder reagier uf e Wunsch mit 👍 🔥 💃 – oder 👎 😴.\n" +
		"❓ Frog mi jederziit nach **Hiuf**.",

	// Queue management messages
	"bot.track_refused": "⚠️ Spotify het [%[2]s vo %[1]s](%[3]s)" +
		" nid welle spiele, drum isch s us dr Queue use. Vilicht e anderi Version wünsche?",
	"bot.queue_management": "🤖 D Playlist wird chlii läär! Hinzuegfüegt: [%[1]s - %[2]s](%[3]s)\n\n" +
		"💭 Aktuelli Stimmig: %[4]s\n🎯 Nöii Track Stimmig: %[5]s\n\nBitte füegt meh Lieder hinzu dass d Musig witer geit!",
	"bot.queue_management_auto": "🤖 D Playlist wird chlii läär! Automatisch hinzuegfüegt: [%[1]s - %[2]s](%[3]s)\n\n" +
		"💭 Aktuelli Stimmig: %[4]s\n🎯 Nöii Track Stimmig: %[5]s\n\n✅ Automatisch hinzuegfüegt nach mehrere Ablehnige.",
	"bot.queue_replacement": "🔄 Ersatz-Track vorgschlage: [%[1]s - %[2]s](%[3]s)\n\n" +
		"💭 Aktuelli Stimmig: %[4]s\n🎯 Nöii Track Stimmig: %[5]s\n\nFindsch das guet?",
	"bot.queue_replacement_auto": "🔄 Automatisch Ersatz hinzuegfüegt: [%[1]s - %[2]s](%[3]s)\n\n" +
		"💭 Aktuelli Stimmig: %[4]s\n🎯 Nöii Track Stimmig: %[5]s\n\n✅ Automatisch hinzuegfüegt nach mehrere Ablehnige.",

	// Playlist monitoring messages
	"bot.shuffle_warning": "⚠️ Warnig: Shuffle isch igschalte!\n\n" +
		"🔀 Bitte schalt Shuffle us für optimals Auto-DJing. " +
		"Shuffle stört d Track-Reihefolg und s Queueing.",
	"bot.repeat_warning": "⚠️ Warnig: Repeat isch uf Track gstellt!\n\n" +
		"🔁 Bitte ändere d Repeat-Modus uf 'us' oder 'Playlist' fürs Auto-DJing. " +
		"Track-Repeat verhinderet Playlist-Fortschritt.",

	// Device notifications
	"admin.no_active_device": "🔇 Kei aktivi Spotify-Grät gfunde!\n\n" +
		"💡 Mach Spotify uf und fang a spile vo irgendere Playlist zum es Grät z'aktiviere.",

	// Queue sync notifications
	"admin.queue_sync_warning": "🚨 Queue-Sync Problem detected!\n\n" +
		"D Queue isch villicht nid synchron. Tracks i dr Queue:\n%[1]s\n" +
		"💡 Zum fixe: Spiel eine vo dene Tracks i Spotify zum d Queue z'synchronisiere.",
}

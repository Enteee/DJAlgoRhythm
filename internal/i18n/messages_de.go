package i18n

// germanMessages holds the standard German catalog.
//
// It is also what Swiss German falls back to, so anything written here needs to
// read naturally to a Bärndütsch speaker too — plain High German rather than
// anything regional.
//
// The bot speaks informally throughout ("du"): this is a party, not a bank.
var germanMessages = map[string]string{
	// Error messages
	"error.spotify.extract_track_id": "Ich konnte aus dem Link keine Spotify-Track-ID lesen.",
	"error.llm.no_provider":          "Ich konnte es nicht erraten. Schickst du mir einen Spotify-Link zum Song?",
	"error.spotify.search_failed":    "Ich konnte Spotify nicht durchsuchen. Bitte versuch es nochmal.",
	"error.spotify.no_matches":       "Ich habe auf Spotify keine passenden Songs gefunden. Etwas genauer?",
	"error.generic":                  "Da ist etwas schiefgelaufen. Bitte versuch es nochmal.",
	"error.spotify.not_found":        "Auf Spotify nicht gefunden – kannst du das genauer sagen?",
	"error.admin.process_failed":     "Die Admin-Freigabe hat nicht funktioniert.",
	"error.playlist.add_failed":      "Ich konnte den Song nicht zur Playlist hinzufügen.",

	// Questions and prompts
	"prompt.alternatives":  "Nicht der Richtige? Vielleicht einer von diesen:\n\n%[1]s\n\nWelchen meinst du?",
	"prompt.alternative":   "%[1]d. [**%[3]s**](%[4]s) · %[2]s%[5]s%[6]s",
	"prompt.none_of_those": "Keiner davon",
	"prompt.refine_request": "Schade, nicht gefunden. " +
		"Versuch es nochmal mit Künstler und Titel, oder schick mir den Spotify-Link zum Song. " +
		"Hier kannst du danach suchen: [auf Spotify suchen](%[1]s)",
	"prompt.which_song": "Welchen Song meinst du damit?",
	"prompt.enhanced_approval": "🎵 Gefunden: [**%[2]s**](%[5]s) · %[1]s%[3]s%[4]s\n\n🎯 Stimmung: %[6]s\n\n" +
		"Ist das der Richtige?",

	// Format helpers composed into the prompts above
	"format.mood_lounge":      "Lounge",
	"format.mood_dinner":      "Dinner",
	"format.mood_party":       "Party",
	"format.mood_full_energy": "Volle Energie",
	"format.mood_cooldown":    "Ausklang",
	"format.mood_christmas":   "Weihnachten",
	"format.mention":          "%[1]s %[2]s",
	"format.unknown_artist":   "Unbekannter Künstler",
	"format.unknown_title":    "Unbekannter Titel",
	"format.unknown_mood":     "unbekannter Stil",
	"format.track_line":       "• [%[2]s von %[1]s](%[3]s)\n",
	"format.unknown_track":    "• Unbekannter Titel (ID: %[1]s)\n",
	"format.more_tracks":      "... und %[1]d weitere",
	"format.no_tracks_queued": "Momentan ist nichts in der Warteschlange",
	"format.album":            " (Album: %[1]s)",
	"format.year":             " (%[1]d)",

	// Admin approval messages
	"admin.approval_required_community": "⏳ Admin-Freigabe nötig\n\n🎵 [%[2]s von %[1]s](%[5]s)%[3]s%[4]s\n\n" +
		"🎯 Stimmung: %[6]s\n\n" +
		"Warte auf die Admin-Freigabe – oder reagiere unten mit 👍, wenn du den Song auch willst " +
		"(%[7]d+ Reaktionen geben ihn für alle frei).",
	"admin.denied": "❌ Der Admin hat den Songwunsch abgelehnt.",
	"admin.approval_prompt": "🎵 **Admin-Freigabe nötig**\n\n" +
		"Von: %[1]s\nSong: [%[2]s](%[3]s)\n\n🎯 Stimmung: %[4]s\n\n" +
		"Soll der Song in die Playlist?",

	// Success messages
	"success.track_added":                  "Hinzugefügt: [%[2]s von %[1]s](%[3]s)",
	"success.admin_approved_and_added":     "✅ Vom Admin freigegeben und hinzugefügt: [%[2]s von %[1]s](%[3]s)",
	"success.community_approved_and_added": "✅ Von der Runde freigegeben und hinzugefügt: [%[2]s von %[1]s](%[3]s)",
	"success.track_priority_playing":       "🚀 Als Nächstes: [%[2]s von %[1]s](%[3]s)",
	"success.track_priority_queued":        "🚀 In der Warteschlange, direkt nach dem, was schon dran ist: [%[2]s von %[1]s](%[3]s)",
	"success.duplicate":                    "Wartet schon oder läuft gerade. Stimm in der Warteschlange mit 👍 dafür.",
	"success.played_recently":              "Lief erst vor Kurzem. Wünsch ihn in %[1]d Min. nochmal oder frag einen Admin.",

	// Bot status messages
	"bot.name":     "DJAlgoRhythm",
	"bot.startup":  "🎵 Ich bin online und bereit für deine Musikwünsche!\n\n📀 [Playlist](%[1]s)",
	"bot.shutdown": "🎵 Ich gehe offline. Bis später!\n\n📀 [Alle Songs dieser Session](%[1]s)",
	"bot.help_message": "🎵 DJAlgoRhythm – Hilfe\n\n" +
		"Ich helfe dir, Songs in die Playlist zu bekommen. So geht's:\n\n" +
		"📍 Spotify-Links schicken:\n" +
		"Einfach einen Spotify-Track-Link einwerfen, dann landet er sofort drin.\n\n" +
		"🔗 Andere Musik-Links schicken:\n" +
		"YouTube, Apple Music und so weiter – ich finde den passenden Song auf Spotify.\n\n" +
		"✍️ Einfach schreiben:\n" +
		"Sag, was du hören willst:\n" +
		"• \"Spiel Arctic Monkeys\"\n" +
		"• \"Bohemian Rhapsody von Queen\"\n" +
		"• \"Was Entspanntes, Lofi\"\n\n" +
		"⚡ Vorrang (Admins):\n" +
		"Mit \"prio:\" davor läuft der Song als Nächstes:\n" +
		"• \"prio: Songname\"\n\n" +
		"👥 Freigaben:\n" +
		"Manche Songs brauchen eine Admin-Freigabe oder Stimmen aus der Runde.\n\n" +
		"Schick einfach deinen Wunsch, um den Rest kümmere ich mich! 🎶",

	// Queue management messages
	"bot.track_refused": "⚠️ Spotify wollte [%[2]s von %[1]s](%[3]s)" +
		" nicht spielen, darum ist es aus der Queue geflogen. Vielleicht eine andere Version wünschen?",
	"bot.mood_changed":             "%[1]s Die Stimmung ist jetzt %[2]s. Der KI-DJ und der grosse Bildschirm ziehen mit.",
	"bot.not_this_music":           "🚫 Heute nicht: kein %[1]s mehr.",
	"bot.not_this_music_style":     "🚫 Heute nicht: kein %[1]s mehr, und der DJ lässt ab jetzt %[2]s weg.",
	"bot.request_blocked_artist":   "🚫 %[1]s ist heute gestrichen. Wünsch dir doch etwas anderes?",
	"admin.approval_avoided_style": "🚫 Das klingt nach %[1]s, und das bleibt heute draussen – darum braucht es zuerst ein Ja.\n\n%[2]s",
	"bot.social_off":               "🎧 Der DJ spielt jetzt allein. Wünsche, Abstimmungen und Chat ruhen: einfach die Musik geniessen.",
	"bot.quiz_on": "🎲 Song-Quiz! Die nächsten Songs laufen verdeckt. " +
		"Errate Titel und Interpret im Chat, das Jahr gibt einen Bonuspunkt. Wünsche warten, bis das Quiz vorbei ist.",
	"bot.quiz_round":           "🎲 Runde %[1]d: Wer kennt diesen Song?",
	"bot.quiz_winner":          "🎉 %[1]s hat's: [%[2]s - %[3]s](%[4]s) (%[5]v), +%[6]d",
	"bot.quiz_nobody":          "⏱️ Niemand hat's erraten: [%[1]s - %[2]s](%[3]s) (%[4]v)",
	"bot.quiz_year_bonus":      " 📅 %[1]s wusste das Jahr: +%[2]d",
	"bot.quiz_off":             "🏁 Song-Quiz vorbei! Die Punkte:\n%[1]s",
	"bot.quiz_off_empty":       "🏁 Song-Quiz vorbei. Wünsche sind wieder offen.",
	"bot.quiz_requests_paused": "🎲 Das Song-Quiz läuft: Wünsche warten, bis es vorbei ist.",
	"format.quiz_place":        "%[1]d. %[2]s: %[3]d\n",
	"bot.social_on":            "🎉 Die Social-Playlist ist zurück: wünscht euch wieder Songs, stimmt ab und chattet.",
	"bot.playlist_cleared": "🧹 Neuanfang! Die Playlist ist geleert. Jetzt läuft: [%[2]s von %[1]s](%[3]s)\n\n" +
		"🎯 Stimmung: %[4]s\n\n" +
		"Wünscht euch was, der KI-DJ macht von hier aus weiter.",
	"bot.queue_management": "🤖 Die Playlist geht zur Neige! Hinzugefügt: [%[2]s von %[1]s](%[3]s)\n\n" +
		"💭 Aktuelle Stimmung: %[4]s\n🎯 Stimmung des neuen Songs: %[5]s\n\n" +
		"Wünscht noch was, damit die Musik weiterläuft!",
	"bot.queue_management_auto": "🤖 Die Playlist geht zur Neige! Automatisch hinzugefügt: [%[2]s von %[1]s](%[3]s)\n\n" +
		"💭 Aktuelle Stimmung: %[4]s\n🎯 Stimmung des neuen Songs: %[5]s\n\n" +
		"✅ Nach mehreren Absagen automatisch übernommen.",
	"bot.queue_replacement": "🔄 Vorschlag als Ersatz: [%[2]s von %[1]s](%[3]s)\n\n" +
		"💭 Aktuelle Stimmung: %[4]s\n🎯 Stimmung des neuen Songs: %[5]s\n\nPasst der?",
	"bot.queue_replacement_auto": "🔄 Ersatz automatisch übernommen: [%[2]s von %[1]s](%[3]s)\n\n" +
		"💭 Aktuelle Stimmung: %[4]s\n🎯 Stimmung des neuen Songs: %[5]s\n\n" +
		"✅ Nach mehreren Absagen automatisch übernommen.",

	// Playlist monitoring messages
	"bot.shuffle_warning": "⚠️ Achtung: Shuffle ist an!\n\n" +
		"🔀 Bitte schalte Shuffle aus, sonst kann ich nicht sauber auflegen. " +
		"Shuffle bringt die Reihenfolge und die Warteschlange durcheinander.",
	"bot.repeat_warning": "⚠️ Achtung: Repeat steht auf einzelnem Song!\n\n" +
		"🔁 Bitte stelle Repeat auf 'aus' oder auf die Playlist, sonst kann ich nicht auflegen. " +
		"Sonst bleibt die Playlist stehen.",

	// Device notifications
	"admin.no_active_device": "🔇 Kein aktives Spotify-Gerät gefunden!\n\n" +
		"💡 Öffne Spotify und starte irgendeine Playlist, damit ein Gerät aktiv wird.",

	// Shown when both shuffle and repeat need fixing at once.
	"bot.playback_settings_warning": "⚠️ Achtung: Shuffle ist an und Repeat steht auf einem einzelnen Song!\n\n" +
		"🔀🔁 Bitte schalte Shuffle aus und stelle Repeat auf 'aus' oder auf die Playlist, " +
		"sonst kann ich die Musik nicht am Laufen halten.",

	// Spotify lookup failures
	"error.spotify.track_info": "Ich konnte die Details zu diesem Song nicht lesen.",

	// Queue sync notifications
	"admin.queue_sync_warning": "🚨 Die Warteschlange scheint nicht synchron zu sein!\n\n" +
		"Diese Songs stehen bei mir in der Warteschlange:\n%[1]s\n" +
		"💡 Zum Beheben: Spiel einen davon in Spotify an, dann passt es wieder.",
}

package i18n

// swissGermanMessages holds the Bärndütsch catalog.
//
// It falls back to German, but it is complete on purpose: a High German line
// in the middle of Bärndütsch reads like a mistake. It is Bärndütsch, not
// Swiss German in general and not Züritüütsch, and keeps to the same spelling
// as the web chat's catalog (ui/src/lib/locales/de-ch.js): i (ich), mir (wir);
// dr, d, ds, em; l at the end of a syllable becomes u (viu, aues, Mau, Hiuf,
// wöu); nd becomes ng (finge); an old long i is y (Zyt, schrybe, wyter); -ung
// becomes -ig; and Bernese words throughout (gäng, öppis, nüt, nomau, grad,
// speter, o, nume, luege, lose, chunnt, geit, wott).
var swissGermanMessages = map[string]string{
	// Error messages
	"error.spotify.extract_track_id": "I ha us däm Link ke Spotify-Track-ID chönne läse.",
	"error.llm.no_provider":          "I ha's nid chönne errate. Schicksch mir e Spotify-Link zum Lied?",
	"error.spotify.search_failed":    "I ha Spotify nid chönne dürsueche. Probier's bitte nomau.",
	"error.spotify.no_matches":       "I ha uf Spotify kes passends Lied gfunge. Chli gnauer?",
	"error.generic":                  "Öppis isch schief gloffe. Probier's bitte nomau.",
	"error.spotify.not_found":        "Uf Spotify nid gfunge – chasch mir das gnauer säge?",
	"error.admin.process_failed":     "D Admin-Freigab het nid funktioniert.",
	"error.playlist.add_failed":      "I ha ds Lied nid chönne id Playlist tue.",

	// Questions and prompts
	"prompt.alternatives":  "Nid ds Richtige? Viilech eis vo dene:\n\n%[1]s\n\nWelles meinsch?",
	"prompt.alternative":   "%[1]d. [**%[3]s**](%[4]s) · %[2]s%[5]s%[6]s",
	"prompt.none_of_those": "Kes vo dene",
	"prompt.refine_request": "Schad, nid gfunge. " +
		"Probier's nomau mit Künschtler und Titu, oder schick mir dr Spotify-Link zum Lied. " +
		"Da chasch drna sueche: [uf Spotify sueche](%[1]s)",
	"prompt.which_song": "Weles Lied meinsch de?",
	"prompt.enhanced_approval": "🎵 Gfunge: [**%[2]s**](%[5]s) · %[1]s%[3]s%[4]s\n\n🎯 Stimmig: %[6]s\n\n" +
		"Isch das ds Richtige?",

	// Format helpers composed into the prompts above
	"format.mood_lounge":      "Lounge",
	"format.mood_dinner":      "Znacht",
	"format.mood_party":       "Party",
	"format.mood_full_energy": "Vou Energie",
	"format.mood_cooldown":    "Usklang",
	"format.mood_christmas":   "Wiehnachte",
	"format.mention":          "%[1]s %[2]s",
	"format.unknown_artist":   "Unbekannte Künschtler",
	"format.unknown_title":    "Unbekannte Titu",
	"format.unknown_mood":     "unbekannte Stiu",
	"format.track_line":       "• [%[2]s vo %[1]s](%[3]s)\n",
	"format.unknown_track":    "• Unbekannte Titu (ID: %[1]s)\n",
	"format.more_tracks":      "... und %[1]d wyteri",
	"format.no_tracks_queued": "Grad isch nüt id dr Warteschlange",
	"format.album":            " (Album: %[1]s)",
	"format.year":             " (%[1]d)",

	// Admin approval messages
	"admin.approval_required_community": "⏳ Admin-Freigab nötig\n\n🎵 [%[2]s vo %[1]s](%[5]s)%[3]s%[4]s\n\n" +
		"🎯 Stimmig: %[6]s\n\n" +
		"Wart uf d Admin-Freigab – oder reagier unge mit 👍, we du ds Lied o wosch " +
		"(%[7]d+ Reaktione gä's für aui frei).",
	"admin.denied": "❌ Dr Admin het dä Liedwunsch abgläht.",
	"admin.approval_prompt": "🎵 **Admin-Freigab nötig**\n\n" +
		"Vo: %[1]s\nLied: [%[2]s](%[3]s)\n\n🎯 Stimmig: %[4]s\n\n" +
		"Söu ds Lied id Playlist?",

	// Success messages
	"success.track_added":                  "Drzuegtah: [%[2]s vo %[1]s](%[3]s)",
	"success.admin_approved_and_added":     "✅ Vom Admin freiggä und drzuegtah: [%[2]s vo %[1]s](%[3]s)",
	"success.community_approved_and_added": "✅ Vo dr Rundi freiggä und drzuegtah: [%[2]s vo %[1]s](%[3]s)",
	"success.track_priority_playing":       "🚀 Aus Nächschts: [%[2]s vo %[1]s](%[3]s)",
	"success.track_priority_queued":        "🚀 Id dr Warteschlange, grad nach däm, wo scho dra isch: [%[2]s vo %[1]s](%[3]s)",
	"success.duplicate":                    "Wartet scho oder louft grad. Stimm id dr Warteschlange mit 👍 drfür.",
	"success.played_recently":              "Isch erscht grad gloffe. Wünsch es i %[1]d Min. nomau oder frag e Admin.",

	// Bot status messages
	"bot.name":     "DJAlgoRhythm",
	"bot.startup":  "🎵 I bi online und parat für dini Musigwünsch!\n\n📀 [Playlist](%[1]s)",
	"bot.shutdown": "🎵 I gange offline. Bis speter!\n\n📀 [Aui Lieder vo dere Session](%[1]s)",
	"bot.help_message": "🎵 DJAlgoRhythm – Hiuf\n\n" +
		"I hiufe dir, Lieder id Playlist z bringe. So geit's:\n\n" +
		"📍 Spotify-Links schicke:\n" +
		"Eifach e Spotify-Track-Link schicke, de landet er grad drin.\n\n" +
		"🔗 Angeri Musig-Links schicke:\n" +
		"YouTube, Apple Music und so wyter – i finge ds passende Lied uf Spotify.\n\n" +
		"✍️ Eifach schrybe:\n" +
		"Säg, was du wosch lose:\n" +
		"• \"Spiu Arctic Monkeys\"\n" +
		"• \"Bohemian Rhapsody vo Queen\"\n" +
		"• \"Öppis Gmüetlechs, Lofi\"\n\n" +
		"⚡ Vorrang (Admins):\n" +
		"Mit \"prio:\" vorne dra louft ds Lied aus Nächschts:\n" +
		"• \"prio: Liedname\"\n\n" +
		"👥 Freigabe:\n" +
		"Es paar Lieder bruuche e Admin-Freigab oder Stimme us dr Rundi.\n\n" +
		"Schick eifach di Wunsch, um ds Angere chümmeren i mi! 🎶",

	// Queue management messages
	"bot.track_refused": "⚠️ Spotify het [%[2]s vo %[1]s](%[3]s)" +
		" nid wöue spile, drum isch es us dr Queue gfloge. Viilech e angeri Version wünsche?",
	"bot.mood_changed":             "%[1]s D Stimmig isch itz %[2]s. Dr KI-DJ und dr gross Bildschirm zie mit.",
	"bot.not_this_music":           "🚫 Hüt nid: ke %[1]s meh.",
	"bot.not_this_music_style":     "🚫 Hüt nid: ke %[1]s meh, u dr DJ lat ab itz %[2]s la sy.",
	"bot.request_blocked_artist":   "🚫 %[1]s isch hüt gstriche. Wünsch dr doch öppis angers?",
	"admin.approval_avoided_style": "🚫 Das tönt nach %[1]s, u das blybt hüt dusse – drum bruchts zersch es Ja.\n\n%[2]s",
	"bot.social_off":               "🎧 Dr DJ spiut itz elei. Wünsch, Abstimme und Chat si pausiert: gniesset eifach d Musig.",
	"bot.quiz_on": "🎲 Lieder-Quiz! Di nächschte Lieder louffe versteckt. " +
		"Rätet Titu und Interpret im Chat, ds Jahr git e Bonuspunkt. Wünsch warte, bis ds Quiz fertig isch.",
	"bot.quiz_round":           "🎲 Rundi %[1]d: Wär kennt das Lied?",
	"bot.quiz_winner":          "🎉 %[1]s het's: [%[2]s - %[3]s](%[4]s) (%[5]v), +%[6]d",
	"bot.quiz_nobody":          "⏱️ Niemer het's usegfunge: [%[1]s - %[2]s](%[3]s) (%[4]v)",
	"bot.quiz_year_bonus":      " 📅 %[1]s het ds Jahr gwüsst: +%[2]d",
	"bot.quiz_off":             "🏁 Lieder-Quiz fertig! D Pünkt:\n%[1]s",
	"bot.quiz_off_empty":       "🏁 Lieder-Quiz fertig. Wünsch si wider offe.",
	"bot.quiz_requests_paused": "🎲 Ds Lieder-Quiz louft: Wünsch warte, bis es fertig isch.",
	"format.quiz_place":        "%[1]d. %[2]s: %[3]d\n",
	"bot.social_on":            "🎉 D Social-Playlist isch zrügg: dir chöit wider Lieder wünsche, abstimme und chatte.",
	"bot.playlist_cleared": "🧹 Nöistart! D Playlist isch läär gmacht. Itz louft: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"🎯 Stimmig: %[4]s\n\n" +
		"Wünschet öich öppis, dr KI-DJ macht vo hie us wyter.",
	"bot.queue_management": "🤖 D Playlist geit uf ds Ändi zue! Drzuegtah: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"💭 D Stimmig grad: %[4]s\n🎯 D Stimmig vom nöie Lied: %[5]s\n\n" +
		"Wünschet no öppis, dass d Musig wyter louft!",
	"bot.queue_management_auto": "🤖 D Playlist geit uf ds Ändi zue! Automatisch drzuegtah: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"💭 D Stimmig grad: %[4]s\n🎯 D Stimmig vom nöie Lied: %[5]s\n\n" +
		"✅ Nach es paar Absage automatisch übernoh.",
	"bot.queue_replacement": "🔄 Vorschlag aus Ersatz: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"💭 D Stimmig grad: %[4]s\n🎯 D Stimmig vom nöie Lied: %[5]s\n\nPasst das?",
	"bot.queue_replacement_auto": "🔄 Ersatz automatisch übernoh: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"💭 D Stimmig grad: %[4]s\n🎯 D Stimmig vom nöie Lied: %[5]s\n\n" +
		"✅ Nach es paar Absage automatisch übernoh.",

	// Playlist monitoring messages
	"bot.shuffle_warning": "⚠️ Ufpasse: Shuffle isch aa!\n\n" +
		"🔀 Bitte tue Shuffle us, süsch chan i nid suber uflege. " +
		"Shuffle bringt d Reihefoug und d Warteschlange dürenang.",
	"bot.repeat_warning": "⚠️ Ufpasse: Repeat steit uf eim Lied!\n\n" +
		"🔁 Bitte steu Repeat uf 'us' oder uf d Playlist, süsch chan i nid uflege. " +
		"Süsch blybt d Playlist stah.",

	// Device notifications
	"admin.no_active_device": "🔇 Kes aktivs Spotify-Grät gfunge!\n\n" +
		"💡 Mach Spotify uf und start irgend e Playlist, de wird es Grät aktiv.",

	// Shown when both shuffle and repeat need fixing at once.
	"bot.playback_settings_warning": "⚠️ Ufpasse: Shuffle isch aa und Repeat steit uf eim Lied!\n\n" +
		"🔀🔁 Bitte tue Shuffle us und steu Repeat uf 'us' oder uf d Playlist, " +
		"süsch chan i d Musig nid am Loufe bhaute.",

	// Spotify lookup failures
	"error.spotify.track_info": "I ha d Details zu däm Lied nid chönne läse.",

	// Queue sync notifications
	"admin.queue_sync_warning": "🚨 D Warteschlange schynt nümm synchron z sy!\n\n" +
		"Die Lieder stö bi mir id dr Warteschlange:\n%[1]s\n" +
		"💡 Zum Flicke: Spiu eis dervo im Spotify aa, de passt's wider.",
}

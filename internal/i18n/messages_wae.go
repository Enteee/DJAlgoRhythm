package i18n

// walliserMessages holds the Wallissertiitsch (Walliserdeutsch) catalog.
//
// Upper Valais German, not Bärndütsch and not Swiss German in general. It
// falls back to German, but is complete on purpose, like the Bärndütsch one.
// There is no standard spelling; this one keeps to the dialect's marks, the
// same as the web chat's catalog (ui/src/lib/locales/wae.js):
//   - unrounding: ü → i, ö → e, eu/äu → ii (Liit, hiitu, iber, winschu, eppis)
//   - ie → iä, ue → uä (Liäd, guät, suächu)
//   - infinitives and many participles end in -u (machu, schicku, spilu,
//     tanzu, losu, gfunnu, gangu), and so do weak nouns (Namu, Willkommu)
//   - dü (du), wiär (wir), miär/mi, diär/di; nit, nix, nimmä, zämu, iez,
//     alli/alls, vill, -ji diminutives (äs bitzji)
var walliserMessages = map[string]string{
	// Error messages
	"error.spotify.extract_track_id": "Ich ha us däm Link kei Spotify-Track-ID chännu läsu.",
	"error.llm.no_provider":          "Ich ha's nit chännu erratu. Schicksch miär a Spotify-Link zum Liäd?",
	"error.spotify.search_failed":    "Ich ha Spotify nit chännu dürsuächu. Probier's bitte nomal.",
	"error.spotify.no_matches":       "Ich ha uf Spotify keis passends Liäd gfunnu. Äs bitzji gnauer?",
	"error.generic":                  "Eppis isch schiäf gangu. Probier's bitte nomal.",
	"error.spotify.not_found":        "Uf Spotify nit gfunnu – chasch miär das gnauer sägu?",
	"error.admin.process_failed":     "D Admin-Freigab het nit funktioniert.",
	"error.playlist.add_failed":      "Ich ha ds Liäd nit chännu in d Playlischta tüe.",

	// Questions and prompts
	"prompt.alternatives":  "Nit ds Richtig? Villicht eis vo dene:\n\n%[1]s\n\nWelles meinsch?",
	"prompt.alternative":   "%[1]d. [**%[3]s**](%[4]s) · %[2]s%[5]s%[6]s",
	"prompt.none_of_those": "Keis vo dene",
	"prompt.refine_request": "Schaad, nit gfunnu. " +
		"Probier's nomal mit Kinschtler und Titel, oder schick miär dr Spotify-Link zum Liäd. " +
		"Hiä chasch dernaa suächu: [uf Spotify suächu](%[1]s)",
	"prompt.which_song": "Welles Liäd meinsch dü?",
	"prompt.enhanced_approval": "🎵 Gfunnu: [**%[2]s**](%[5]s) · %[1]s%[3]s%[4]s\n\n🎯 Stimmig: %[6]s\n\n" +
		"Isch das ds Richtig?",

	// Format helpers composed into the prompts above
	"format.mood_lounge":      "Lounge",
	"format.mood_dinner":      "Znacht",
	"format.mood_party":       "Party",
	"format.mood_full_energy": "Volli Energii",
	"format.mood_cooldown":    "Üssklang",
	"format.mood_christmas":   "Wiänacht",
	"format.mention":          "%[1]s %[2]s",
	"format.unknown_artist":   "Unbekannta Kinschtler",
	"format.unknown_title":    "Unbekannta Titel",
	"format.unknown_mood":     "unbekannta Stil",
	"format.track_line":       "• [%[2]s vo %[1]s](%[3]s)\n",
	"format.unknown_track":    "• Unbekannta Titel (ID: %[1]s)\n",
	"format.more_tracks":      "... und %[1]d wyteri",
	"format.no_tracks_queued": "Grad isch nix in dr Wartschlanga",
	"format.album":            " (Album: %[1]s)",
	"format.year":             " (%[1]d)",

	// Admin approval messages
	"admin.approval_required_community": "⏳ Admin-Freigab nötig\n\n🎵 [%[2]s vo %[1]s](%[5]s)%[3]s%[4]s\n\n" +
		"🎯 Stimmig: %[6]s\n\n" +
		"Wart uf d Admin-Freigab – oder reagier unnu mit 👍, wenn dü ds Liäd äü willt " +
		"(%[7]d+ Reaktionä gäänds fir alli frii).",
	"admin.denied": "❌ Dr Admin het dä Liädwunsch abglehnt.",
	"admin.approval_prompt": "🎵 **Admin-Freigab nötig**\n\n" +
		"Vo: %[1]s\nLiäd: [%[2]s](%[3]s)\n\n🎯 Stimmig: %[4]s\n\n" +
		"Soll ds Liäd in d Playlischta?",

	// Success messages
	"success.track_added":                  "Derzüätah: [%[2]s vo %[1]s](%[3]s)",
	"success.admin_approved_and_added":     "✅ Vom Admin freigä und derzüätah: [%[2]s vo %[1]s](%[3]s)",
	"success.community_approved_and_added": "✅ Vo dr Rundi freigä und derzüätah: [%[2]s vo %[1]s](%[3]s)",
	"success.track_priority_playing":       "🚀 Als Nägschts: [%[2]s vo %[1]s](%[3]s)",
	"success.track_priority_queued":        "🚀 In dr Wartschlanga, grad nach däm, was scho dra isch: [%[2]s vo %[1]s](%[3]s)",
	"success.duplicate":                    "Wartot scho oder lauft grad. Stimm in dr Wartschlanga mit 👍 derfür.",
	"success.played_recently":              "Isch erscht grad gloffu. Winsch's in %[1]d Min. nomal oder frag a Admin.",

	// Bot status messages
	"bot.name":     "DJAlgoRhythm",
	"bot.startup":  "🎵 Ich bi online und parat fir diini Musigwinsch!\n\n📀 [Playlischta](%[1]s)",
	"bot.shutdown": "🎵 Ich gaa offline. Bis spääter!\n\n📀 [Alli Liäder vo dära Session](%[1]s)",
	"bot.help_message": "🎵 DJAlgoRhythm – Hilf\n\n" +
		"Ich hilfu diär, Liäder in d Playlischta z bringu. So geit's:\n\n" +
		"📍 Spotify-Links schicku:\n" +
		"Eifach a Spotify-Track-Link schicku, de landet er grad drin.\n\n" +
		"🔗 Anderi Musig-Links schicku:\n" +
		"YouTube, Apple Music und so wyter – ich findu ds passend Liäd uf Spotify.\n\n" +
		"✍️ Eifach schriibu:\n" +
		"Säg, was dü willt losu:\n" +
		"• \"Spil Arctic Monkeys\"\n" +
		"• \"Bohemian Rhapsody vo Queen\"\n" +
		"• \"Eppis Gmiätlichs, Lofi\"\n\n" +
		"⚡ Vorrang (Admins):\n" +
		"Mit \"prio:\" vorna dra lauft ds Liäd als Nägschts:\n" +
		"• \"prio: Liädnamu\"\n\n" +
		"👥 Freigabä:\n" +
		"Äs paar Liäder bruichunt a Admin-Freigab oder Stimmä us dr Rundi.\n\n" +
		"Schick eifach dii Wunsch, um ds Andra chimmern ich mi! 🎶",

	// Queue management messages
	"bot.track_refused": "⚠️ Spotify het [%[2]s vo %[1]s](%[3]s)" +
		" nit wellu spilu, drum isch's us dr Queue gfloogu. Villicht a anderi Version winschu?",
	"bot.mood_changed":             "%[1]s D Stimmig isch iez %[2]s. Dr KI-DJ und dr gross Bildschirm ziänt mit.",
	"bot.not_this_music":           "🚫 Hiitu nit: kei %[1]s meh.",
	"bot.not_this_music_style":     "🚫 Hiitu nit: kei %[1]s meh, und dr DJ lat ab iez %[2]s la sii.",
	"bot.request_blocked_artist":   "🚫 %[1]s isch hiitu gstrichu. Winsch diär doch eppis anders?",
	"admin.approval_avoided_style": "🚫 Das tent nach %[1]s, und das bliibt hiitu dusse – drum briichts zerscht äs Ja.\n\n%[2]s",
	"bot.social_off":               "🎧 Dr DJ spilt iez elei. Winsch, Abstimmu und Chat sind pausiert: gniässet eifach d Musig.",
	"bot.quiz_on": "🎲 Liäder-Quiz! D nägschtu Liäder lauffunt versteckt. " +
		"Ratet Titel und Interpret im Chat, ds Jahr git as Bonuspunkt. Winsch wartunt, bis ds Quiz verbii isch.",
	"bot.quiz_round":           "🎲 Rundi %[1]d: Wer kennt das Liäd?",
	"bot.quiz_winner":          "🎉 %[1]s hets: [%[2]s - %[3]s](%[4]s) (%[5]v), +%[6]d",
	"bot.quiz_nobody":          "⏱️ Niämand hets usagfunnu: [%[1]s - %[2]s](%[3]s) (%[4]v)",
	"bot.quiz_year_bonus":      " 📅 %[1]s het ds Jahr gwisst: +%[2]d",
	"bot.quiz_off":             "🏁 Liäder-Quiz verbii! D Punkt:\n%[1]s",
	"bot.quiz_off_empty":       "🏁 Liäder-Quiz verbii. Winsch sind wider offu.",
	"bot.quiz_requests_paused": "🎲 Ds Liäder-Quiz lauft: Winsch wartunt, bis es verbii isch.",
	"format.quiz_place":        "%[1]d. %[2]s: %[3]d\n",
	"bot.social_on":            "🎉 D Social-Playlist isch zrugg: dir chännt wider Liäder winschu, abstimmu und chattu.",
	"bot.playlist_cleared": "🧹 Niwstart! D Playlischta isch läär gmacht. Iez lauft: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"🎯 Stimmig: %[4]s\n\n" +
		"Winschet eppis, dr KI-DJ macht vo hiä üss wyter.",
	"bot.queue_management": "🤖 D Playlischta geit langsam üss! Derzüätah: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"💭 D Stimmig grad: %[4]s\n🎯 D Stimmig vom niwwu Liäd: %[5]s\n\n" +
		"Winschet no eppis, dass d Musig wyter lauft!",
	"bot.queue_management_auto": "🤖 D Playlischta geit langsam üss! Automatisch derzüätah: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"💭 D Stimmig grad: %[4]s\n🎯 D Stimmig vom niwwu Liäd: %[5]s\n\n" +
		"✅ Nach äs paar Absagä automatisch ibernu.",
	"bot.queue_replacement": "🔄 Vorschlag als Ersatz: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"💭 D Stimmig grad: %[4]s\n🎯 D Stimmig vom niwwu Liäd: %[5]s\n\nPasst das?",
	"bot.queue_replacement_auto": "🔄 Ersatz automatisch ibernu: [%[2]s vo %[1]s](%[3]s)\n\n" +
		"💭 D Stimmig grad: %[4]s\n🎯 D Stimmig vom niwwu Liäd: %[5]s\n\n" +
		"✅ Nach äs paar Absagä automatisch ibernu.",

	// Playlist monitoring messages
	"bot.shuffle_warning": "⚠️ Ufpassu: Shuffle isch a!\n\n" +
		"🔀 Bitte tüe Shuffle üss, süscht chan ich nit suber uflegu. " +
		"Shuffle bringt d Reihefolg und d Wartschlanga dürenand.",
	"bot.repeat_warning": "⚠️ Ufpassu: Repeat steit uf einum Liäd!\n\n" +
		"🔁 Bitte stell Repeat uf 'üss' oder uf d Playlischta, süscht chan ich nit uflegu. " +
		"Süscht bliibt d Playlischta stah.",

	// Device notifications
	"admin.no_active_device": "🔇 Keis aktivs Spotify-Gerät gfunnu!\n\n" +
		"💡 Mach Spotify uf und start irgend a Playlischta, de wird äs Gerät aktiv.",

	// Shown when both shuffle and repeat need fixing at once.
	"bot.playback_settings_warning": "⚠️ Ufpassu: Shuffle isch a und Repeat steit uf einum Liäd!\n\n" +
		"🔀🔁 Bitte tüe Shuffle üss und stell Repeat uf 'üss' oder uf d Playlischta, " +
		"süscht chan ich d Musig nit am Laufu bhaltu.",

	// Spotify lookup failures
	"error.spotify.track_info": "Ich ha d Details zu däm Liäd nit chännu läsu.",

	// Queue sync notifications
	"admin.queue_sync_warning": "🚨 D Wartschlanga schiint nimmä synchron z sii!\n\n" +
		"Diä Liäder stehnt bi miär in dr Wartschlanga:\n%[1]s\n" +
		"💡 Zum Flickä: Spil eis dervo im Spotify a, de passt's widr.",
}

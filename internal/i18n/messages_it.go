package i18n

// italianMessages holds the Italian catalog.
//
// The bot speaks informally throughout ("tu"): this is a party, not a bank.
var italianMessages = map[string]string{
	// Error messages
	"error.spotify.extract_track_id": "Non sono riuscito a leggere l'ID Spotify da questo link.",
	"error.llm.no_provider":          "Non ho saputo indovinare. Mi mandi un link Spotify del brano?",
	"error.spotify.search_failed":    "Non sono riuscito a cercare su Spotify. Riprova, per favore.",
	"error.spotify.no_matches":       "Non ho trovato brani corrispondenti su Spotify. Puoi essere più preciso?",
	"error.generic":                  "Qualcosa è andato storto. Riprova, per favore.",
	"error.spotify.not_found":        "Non l'ho trovato su Spotify — puoi essere più preciso?",
	"error.admin.process_failed":     "L'approvazione dell'admin non è andata a buon fine.",
	"error.playlist.add_failed":      "Non sono riuscito ad aggiungere il brano alla playlist.",

	// Questions and prompts
	"prompt.alternatives":  "Non è questo? Forse uno di questi:\n\n%[1]s\n\nQuale intendi?",
	"prompt.alternative":   "%[1]d. [**%[3]s**](%[4]s) · %[2]s%[5]s%[6]s",
	"prompt.none_of_those": "Nessuno di questi",
	"prompt.refine_request": "Peccato, non l'ho trovato. " +
		"Riprova con artista e titolo, oppure mandami il link Spotify del brano. " +
		"Puoi cercarlo qui: [cerca su Spotify](%[1]s)",
	"prompt.which_song": "Quale brano intendi?",
	"prompt.enhanced_approval": "🎵 Trovato: [**%[2]s**](%[5]s) · %[1]s%[3]s%[4]s\n\n🎯 Atmosfera: %[6]s\n\n" +
		"È questo che cercavi?",

	// Format helpers composed into the prompts above
	"format.mood_lounge":      "Lounge",
	"format.mood_dinner":      "Cena",
	"format.mood_party":       "Festa",
	"format.mood_full_energy": "Massima energia",
	"format.mood_cooldown":    "Defaticamento",
	"format.mood_christmas":   "Natale",
	"format.mention":          "%[1]s %[2]s",
	"format.unknown_artist":   "Artista sconosciuto",
	"format.unknown_title":    "Brano sconosciuto",
	"format.unknown_mood":     "stile sconosciuto",
	"format.track_line":       "• [%[2]s di %[1]s](%[3]s)\n",
	"format.unknown_track":    "• Brano sconosciuto (ID: %[1]s)\n",
	"format.more_tracks":      "... e altri %[1]d",
	"format.no_tracks_queued": "Per ora non c'è niente in coda",
	"format.album":            " (Album: %[1]s)",
	"format.year":             " (%[1]d)",

	// Admin approval messages
	"admin.approval_required_community": "⏳ Serve l'approvazione di un admin\n\n🎵 [%[2]s di %[1]s](%[5]s)%[3]s%[4]s\n\n" +
		"🎯 Atmosfera: %[6]s\n\n" +
		"Aspetto l'approvazione di un admin — oppure reagisci con 👍 qui sotto se lo vuoi anche tu " +
		"(con %[7]d reazioni o più passa per tutti).",
	"admin.denied": "❌ Un admin ha rifiutato la richiesta.",
	"admin.approval_prompt": "🎵 **Serve l'approvazione di un admin**\n\n" +
		"Da: %[1]s\nBrano: [%[2]s](%[3]s)\n\n🎯 Atmosfera: %[4]s\n\n" +
		"Aggiungo questo brano alla playlist?",

	// Success messages
	"success.track_added":                  "Aggiunto: [%[2]s di %[1]s](%[3]s)",
	"success.admin_approved_and_added":     "✅ Approvato da un admin e aggiunto: [%[2]s di %[1]s](%[3]s)",
	"success.community_approved_and_added": "✅ Approvato dalla sala e aggiunto: [%[2]s di %[1]s](%[3]s)",
	"success.track_priority_playing":       "🚀 Prossimo brano: [%[2]s di %[1]s](%[3]s)",
	"success.track_priority_queued":        "🚀 In coda, subito dopo quello che è già in programma: [%[2]s di %[1]s](%[3]s)",
	"success.duplicate":                    "È già in coda o sta suonando. Votalo con 👍 nella coda.",
	"success.played_recently":              "È passata da poco. Richiedila tra %[1]d min, o chiedi a un admin.",

	// Bot status messages
	"bot.name":     "DJAlgoRhythm",
	"bot.startup":  "🎵 Sono online e pronto per la vostra musica!\n\n📀 [Playlist](%[1]s)",
	"bot.shutdown": "🎵 Vado offline. A presto!\n\n📀 [Tutti i brani di questa serata](%[1]s)",
	"bot.help_message": "🎵 DJAlgoRhythm — guida\n\n" +
		"Ti aiuto a mettere brani nella playlist. Ecco come:\n\n" +
		"📍 Manda un link Spotify:\n" +
		"Incolla il link di un brano e lo aggiungo subito.\n\n" +
		"🔗 Manda un altro link musicale:\n" +
		"YouTube, Apple Music e così via — trovo il brano corrispondente su Spotify.\n\n" +
		"✍️ Scrivi e basta:\n" +
		"Dimmi cosa vuoi sentire:\n" +
		"• «Metti gli Arctic Monkeys»\n" +
		"• «Bohemian Rhapsody dei Queen»\n" +
		"• «Qualcosa di tranquillo, lofi»\n\n" +
		"⚡ Priorità (admin):\n" +
		"Con «prio:» davanti, il brano va subito dopo:\n" +
		"• «prio: nome del brano»\n\n" +
		"👥 Approvazioni:\n" +
		"Alcuni brani richiedono l'approvazione di un admin o i voti della sala.\n\n" +
		"Manda la tua richiesta, al resto penso io! 🎶",

	// Queue management messages
	"bot.track_refused": "⚠️ Spotify non ha voluto riprodurre [%[2]s di %[1]s](%[3]s)" +
		", quindi è uscito dalla coda. Magari chiedi un'altra versione?",
	"bot.mood_changed":             "%[1]s Ora l’atmosfera è: %[2]s. Il DJ IA e il grande schermo si adeguano.",
	"bot.not_this_music":           "🚫 Non stasera: niente più %[1]s.",
	"bot.not_this_music_style":     "🚫 Non stasera: niente più %[1]s, e d'ora in poi il DJ evita %[2]s.",
	"bot.request_blocked_artist":   "🚫 %[1]s stasera non è in scaletta. Provi con qualcos'altro?",
	"admin.approval_avoided_style": "🚫 Sembra %[1]s, che stasera resta fuori: prima serve un sì.\n\n%[2]s",
	"bot.social_off":               "🎧 Per ora il DJ suona da solo. Richieste, voti e chat sono in pausa: godetevi la musica.",
	"bot.quiz_on": "🎲 Quiz musicale! Le prossime canzoni suonano di nascosto. " +
		"Indovinate titolo e artista nella chat; l’anno vale un punto bonus. Le richieste aspettano la fine del quiz.",
	"bot.quiz_round":           "🎲 Manche %[1]d: chi riconosce questa canzone?",
	"bot.quiz_winner":          "🎉 %[1]s l’ha indovinata: [%[2]s - %[3]s](%[4]s) (%[5]v), +%[6]d",
	"bot.quiz_nobody":          "⏱️ Nessuno l’ha indovinata: [%[1]s - %[2]s](%[3]s) (%[4]v)",
	"bot.quiz_year_bonus":      " 📅 %[1]s sapeva l’anno: +%[2]d",
	"bot.quiz_off":             "🏁 Fine del quiz musicale! I punteggi:\n%[1]s",
	"bot.quiz_off_empty":       "🏁 Fine del quiz musicale. Le richieste sono di nuovo aperte.",
	"bot.quiz_requests_paused": "🎲 Il quiz musicale è in corso: le richieste aspettano la fine.",
	"format.quiz_place":        "%[1]d. %[2]s: %[3]d\n",
	"bot.social_on":            "🎉 La playlist sociale è tornata: chiedete canzoni, votate e chattate di nuovo.",
	"bot.playlist_cleared": "🧹 Si ricomincia! La playlist è stata svuotata. Ora suona: [%[2]s di %[1]s](%[3]s)\n\n" +
		"🎯 Atmosfera: %[4]s\n\n" +
		"Richiedete pure, il DJ IA continua da qui.",
	"bot.queue_management": "🤖 La playlist sta finendo! Aggiunto: [%[2]s di %[1]s](%[3]s)\n\n" +
		"💭 Atmosfera attuale: %[4]s\n🎯 Atmosfera del nuovo brano: %[5]s\n\n" +
		"Chiedetene altri, così la musica continua!",
	"bot.queue_management_auto": "🤖 La playlist sta finendo! Aggiunto automaticamente: [%[2]s di %[1]s](%[3]s)\n\n" +
		"💭 Atmosfera attuale: %[4]s\n🎯 Atmosfera del nuovo brano: %[5]s\n\n" +
		"✅ Aggiunto d'ufficio dopo diversi rifiuti.",
	"bot.queue_replacement": "🔄 Proposto come sostituto: [%[2]s di %[1]s](%[3]s)\n\n" +
		"💭 Atmosfera attuale: %[4]s\n🎯 Atmosfera del nuovo brano: %[5]s\n\nVa bene questo?",
	"bot.queue_replacement_auto": "🔄 Sostituto aggiunto automaticamente: [%[2]s di %[1]s](%[3]s)\n\n" +
		"💭 Atmosfera attuale: %[4]s\n🎯 Atmosfera del nuovo brano: %[5]s\n\n" +
		"✅ Aggiunto d'ufficio dopo diversi rifiuti.",

	// Playlist monitoring messages
	"bot.shuffle_warning": "⚠️ Attenzione: la riproduzione casuale è attiva!\n\n" +
		"🔀 Disattivala, altrimenti non riesco a mandare i brani in fila. " +
		"Il casuale rovina l'ordine dei brani e la coda.",
	"bot.repeat_warning": "⚠️ Attenzione: la ripetizione è impostata sul singolo brano!\n\n" +
		"🔁 Metti la ripetizione su «disattivata» o sulla playlist, altrimenti non riesco a continuare. " +
		"Così la playlist resta ferma.",

	// Device notifications
	"admin.no_active_device": "🔇 Nessun dispositivo Spotify attivo!\n\n" +
		"💡 Apri Spotify e avvia una qualsiasi playlist per attivare un dispositivo.",

	// Shown when both shuffle and repeat need fixing at once.
	"bot.playback_settings_warning": "⚠️ Attenzione: la riproduzione casuale è attiva " +
		"e la ripetizione è impostata sul singolo brano!\n\n" +
		"🔀🔁 Disattiva il casuale e metti la ripetizione su «disattivata» o sulla playlist, " +
		"altrimenti non riesco a far andare avanti la musica.",

	// Spotify lookup failures
	"error.spotify.track_info": "Non sono riuscito a leggere i dettagli di questo brano.",

	// Queue sync notifications
	"admin.queue_sync_warning": "🚨 La coda sembra non essere più sincronizzata!\n\n" +
		"Questi sono i brani che ho in coda:\n%[1]s\n" +
		"💡 Per sistemare: avvia uno di questi su Spotify e tornerà a posto.",
}

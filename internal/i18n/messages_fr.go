package i18n

// frenchMessages holds the French catalog.
//
// The bot speaks informally throughout ("tu"): this is a party, not a bank.
//
// French typography puts a space before ":", "!" and "?". An ordinary space is
// used rather than U+202F: the narrow no-break space is more correct but
// survives copy-paste, terminals and tooling far less reliably, and these
// strings pass through all three.
var frenchMessages = map[string]string{
	// Error messages
	"error.spotify.extract_track_id": "Je n'ai pas réussi à lire l'identifiant Spotify dans ce lien.",
	"error.llm.no_provider":          "Je n'ai pas réussi à deviner. Tu peux m'envoyer un lien Spotify vers le morceau ?",
	"error.spotify.search_failed":    "Je n'ai pas réussi à chercher sur Spotify. Réessaie, s'il te plaît.",
	"error.spotify.no_matches":       "Je n'ai trouvé aucun morceau correspondant sur Spotify. Tu peux préciser ?",
	"error.generic":                  "Quelque chose s'est mal passé. Réessaie, s'il te plaît.",
	"error.spotify.not_found":        "Introuvable sur Spotify — tu peux préciser ?",
	"error.admin.process_failed":     "La validation par un admin n'a pas abouti.",
	"error.playlist.add_failed":      "Je n'ai pas réussi à ajouter le morceau à la playlist.",

	// Questions and prompts
	"prompt.alternatives":  "Pas celui-là ? Peut-être l'un de ceux-ci :\n\n%[1]s\n\nLequel tu veux ?",
	"prompt.alternative":   "%[1]d. [**%[3]s**](%[4]s) · %[2]s%[5]s%[6]s",
	"prompt.none_of_those": "Aucun de ceux-là",
	"prompt.refine_request": "Dommage, je ne l'ai pas trouvé. " +
		"Réessaie avec l'artiste et le titre, ou envoie-moi le lien Spotify du morceau. " +
		"Tu peux le chercher ici : [chercher sur Spotify](%[1]s)",
	"prompt.which_song": "De quel morceau tu parles ?",
	"prompt.enhanced_approval": "🎵 Trouvé : [**%[2]s**](%[5]s) · %[1]s%[3]s%[4]s\n\n🎯 Ambiance : %[6]s\n\n" +
		"C'est bien celui-là ?",

	// Format helpers composed into the prompts above
	"format.mood_lounge":      "Lounge",
	"format.mood_dinner":      "Dîner",
	"format.mood_party":       "Fête",
	"format.mood_full_energy": "Pleine énergie",
	"format.mood_cooldown":    "Retour au calme",
	"format.mood_christmas":   "Noël",
	"format.mention":          "%[1]s %[2]s",
	"format.unknown_artist":   "Artiste inconnu",
	"format.unknown_title":    "Morceau inconnu",
	"format.unknown_mood":     "style inconnu",
	"format.track_line":       "• [%[2]s de %[1]s](%[3]s)\n",
	"format.unknown_track":    "• Morceau inconnu (ID : %[1]s)\n",
	"format.more_tracks":      "... et %[1]d de plus",
	"format.no_tracks_queued": "Rien en file pour le moment",
	"format.album":            " (Album : %[1]s)",
	"format.year":             " (%[1]d)",

	// Admin approval messages
	"admin.approval_required_community": "⏳ Validation d'un admin requise\n\n🎵 [%[2]s de %[1]s](%[5]s)%[3]s%[4]s\n\n" +
		"🎯 Ambiance : %[6]s\n\n" +
		"J'attends la validation d'un admin — ou réagis avec 👍 ci-dessous si toi aussi tu le veux " +
		"(%[7]d réactions et plus le valident pour tout le monde).",
	"admin.denied": "❌ Un admin a refusé la demande.",
	"admin.approval_prompt": "🎵 **Validation d'un admin requise**\n\n" +
		"De : %[1]s\nMorceau : [%[2]s](%[3]s)\n\n🎯 Ambiance : %[4]s\n\n" +
		"Tu ajoutes ce morceau à la playlist ?",

	// Success messages
	"success.track_added":                  "Ajouté : [%[2]s de %[1]s](%[3]s)",
	"success.admin_approved_and_added":     "✅ Validé par un admin et ajouté : [%[2]s de %[1]s](%[3]s)",
	"success.community_approved_and_added": "✅ Validé par la salle et ajouté : [%[2]s de %[1]s](%[3]s)",
	"success.track_priority_playing":       "🚀 Prochain morceau : [%[2]s de %[1]s](%[3]s)",
	"success.track_priority_queued":        "🚀 En file, juste après ce qui est déjà prévu : [%[2]s de %[1]s](%[3]s)",
	"success.duplicate":                    "Déjà en file ou en cours. Vote pour avec 👍 dans la file.",
	"success.played_recently":              "Passé il y a peu. Redemande dans %[1]d min, ou demande à un admin.",

	// Bot status messages
	"bot.name":     "DJAlgoRhythm",
	"bot.startup":  "🎵 Je suis en ligne, prêt pour vos morceaux !\n\n📀 [Playlist](%[1]s)",
	"bot.shutdown": "🎵 Je me déconnecte. À bientôt !\n\n📀 [Tous les morceaux de la soirée](%[1]s)",
	"bot.help_message": "🎵 DJAlgoRhythm — aide\n\n" +
		"Je t'aide à mettre des morceaux dans la playlist. Voilà comment :\n\n" +
		"📍 Envoie un lien Spotify :\n" +
		"Colle un lien vers un morceau et je l'ajoute tout de suite.\n\n" +
		"🔗 Envoie un autre lien musical :\n" +
		"YouTube, Apple Music et compagnie — je retrouve le morceau sur Spotify.\n\n" +
		"✍️ Écris simplement :\n" +
		"Dis ce que tu veux entendre :\n" +
		"• « Mets du Arctic Monkeys »\n" +
		"• « Bohemian Rhapsody de Queen »\n" +
		"• « Un truc tranquille, du lofi »\n\n" +
		"⚡ Priorité (admins) :\n" +
		"Avec « prio: » devant, le morceau passe juste après :\n" +
		"• « prio: nom du morceau »\n\n" +
		"👥 Validations :\n" +
		"Certains morceaux demandent la validation d'un admin ou des voix de la salle.\n\n" +
		"Envoie ta demande, je m'occupe du reste ! 🎶",

	// Queue management messages
	"bot.track_refused": "⚠️ Spotify n'a pas voulu jouer [%[2]s de %[1]s](%[3]s)" +
		", il a donc quitté la file. Peut-être demander une autre version ?",
	"bot.mood_changed":             "%[1]s L’ambiance est maintenant : %[2]s. Le DJ IA et le grand écran suivent.",
	"bot.not_this_music":           "🚫 Pas ce soir : plus de %[1]s.",
	"bot.not_this_music_style":     "🚫 Pas ce soir : plus de %[1]s, et le DJ évite désormais %[2]s.",
	"bot.request_blocked_artist":   "🚫 %[1]s n'est pas au programme ce soir. Tu tentes autre chose ?",
	"admin.approval_avoided_style": "🚫 Ça ressemble à %[1]s, que la soirée préfère éviter : il faut d'abord un oui.\n\n%[2]s",
	"bot.social_off":               "🎧 Le DJ joue seul pour l’instant. Demandes, votes et chat sont en pause : profitez de la musique.",
	"bot.quiz_on": "🎲 Quiz musical ! Les prochains morceaux passent en cachette. " +
		"Devinez le titre et l’artiste dans le chat ; l’année rapporte un point bonus. Les demandes attendent la fin du quiz.",
	"bot.quiz_round":           "🎲 Manche %[1]d : qui reconnaît ce morceau ?",
	"bot.quiz_winner":          "🎉 %[1]s a trouvé : [%[2]s - %[3]s](%[4]s) (%[5]v), +%[6]d",
	"bot.quiz_nobody":          "⏱️ Personne n’a trouvé : [%[1]s - %[2]s](%[3]s) (%[4]v)",
	"bot.quiz_year_bonus":      " 📅 %[1]s connaissait l’année : +%[2]d",
	"bot.quiz_off":             "🏁 Fin du quiz musical ! Les scores :\n%[1]s",
	"bot.quiz_off_empty":       "🏁 Fin du quiz musical. Les demandes sont de retour.",
	"bot.quiz_requests_paused": "🎲 Le quiz musical est en cours : les demandes attendent la fin.",
	"format.quiz_place":        "%[1]d. %[2]s : %[3]d\n",
	"bot.social_on":            "🎉 La playlist sociale est de retour : demandez des chansons, votez et discutez à nouveau.",
	"bot.playlist_cleared": "🧹 Nouveau départ ! La playlist est vidée. En ce moment : [%[2]s de %[1]s](%[3]s)\n\n" +
		"🎯 Ambiance : %[4]s\n\n" +
		"Demandez vos chansons, le DJ IA continue à partir d'ici.",
	"bot.queue_management": "🤖 La playlist s'épuise ! Ajouté : [%[2]s de %[1]s](%[3]s)\n\n" +
		"💭 Ambiance actuelle : %[4]s\n🎯 Ambiance du nouveau morceau : %[5]s\n\n" +
		"Demandez-en d'autres pour que la musique continue !",
	"bot.queue_management_auto": "🤖 La playlist s'épuise ! Ajouté automatiquement : [%[2]s de %[1]s](%[3]s)\n\n" +
		"💭 Ambiance actuelle : %[4]s\n🎯 Ambiance du nouveau morceau : %[5]s\n\n" +
		"✅ Ajouté d'office après plusieurs refus.",
	"bot.queue_replacement": "🔄 Remplacement proposé : [%[2]s de %[1]s](%[3]s)\n\n" +
		"💭 Ambiance actuelle : %[4]s\n🎯 Ambiance du nouveau morceau : %[5]s\n\nCelui-là te va ?",
	"bot.queue_replacement_auto": "🔄 Remplacement ajouté automatiquement : [%[2]s de %[1]s](%[3]s)\n\n" +
		"💭 Ambiance actuelle : %[4]s\n🎯 Ambiance du nouveau morceau : %[5]s\n\n" +
		"✅ Ajouté d'office après plusieurs refus.",

	// Playlist monitoring messages
	"bot.shuffle_warning": "⚠️ Attention : la lecture aléatoire est activée !\n\n" +
		"🔀 Désactive-la, sinon je ne peux pas enchaîner correctement. " +
		"L'aléatoire casse l'ordre des morceaux et la file d'attente.",
	"bot.repeat_warning": "⚠️ Attention : la répétition est réglée sur un seul morceau !\n\n" +
		"🔁 Mets la répétition sur « désactivée » ou sur la playlist, sinon je ne peux pas enchaîner. " +
		"Sinon la playlist n'avance plus.",

	// Device notifications
	"admin.no_active_device": "🔇 Aucun appareil Spotify actif !\n\n" +
		"💡 Ouvre Spotify et lance n'importe quelle playlist pour activer un appareil.",

	// Shown when both shuffle and repeat need fixing at once.
	"bot.playback_settings_warning": "⚠️ Attention : la lecture aléatoire est activée " +
		"et la répétition est réglée sur un seul morceau !\n\n" +
		"🔀🔁 Désactive l'aléatoire et mets la répétition sur « désactivée » ou sur la playlist, " +
		"sinon je ne peux pas faire avancer la musique.",

	// Spotify lookup failures
	"error.spotify.track_info": "Je n'ai pas réussi à lire les détails de ce morceau.",

	// Queue sync notifications
	"admin.queue_sync_warning": "🚨 La file d'attente ne semble plus synchronisée !\n\n" +
		"Voici les morceaux que j'ai en file :\n%[1]s\n" +
		"💡 Pour corriger : lance l'un d'eux dans Spotify et tout se remet en place.",
}

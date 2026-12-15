// French. Addresses people informally ("tu"), matching the bot.
//
// A space precedes ":", "!" and "?" per French typography. An ordinary space
// rather than U+202F, for the same reason as the Go catalog: the narrow
// no-break space is more correct but survives tooling far less reliably.

export default {
  'bar.reconnecting': 'reconnexion…',
  'bar.online': { one: '{count} en ligne', other: '{count} en ligne' },
  'bar.queue': 'File',
  'bar.invite': 'Inviter',
  'bar.adminBadge': 'admin',
  'bar.nameLabel': 'Ton nom affiché',
  'bar.namePending': '…',
  'bar.language': 'Langue',
  'bar.languageCycle': 'Toutes les langues',
  'bar.fullscreen': 'Plein écran',
  'bar.exitFullscreen': 'Quitter le plein écran',

  'chat.empty':
    'Dis bonjour, ou nomme un morceau. Les liens Spotify passent directement ; pour le reste je cherche pour toi.',
  'chat.typing': { one: '{names} écrit…', other: '{names} écrivent…' },
  'chat.typingSeveral': 'plusieurs personnes écrivent…',
  'chat.jumpUnread': {
    one: 'Aller au {count} nouveau message',
    other: 'Aller aux {count} nouveaux messages',
  },
  'chat.jumpLatest': 'Aller aux derniers messages',
  'chat.unreadOverflow': '99+',
  'chat.closePanel': 'Fermer le panneau',

  'loading.connecting': 'Connexion à la salle…',
  'loading.stillTrying':
    "On réessaie. Les liens d'invitation changent au redémarrage — demandes-en un nouveau si ça persiste.",

  'spotify.adminPrompt': "Spotify n'est pas encore connecté. Connecte-toi pour accepter les demandes.",
  'spotify.connect': 'Connecter Spotify',
  'spotify.guestWaiting': 'Le DJ connecte encore Spotify. Les demandes commencent dès que c\'est fait.',

  'screen.nowPlaying': 'En cours',
  'screen.requestedBy': 'demandé par {name}',
  'screen.nothingPlaying': 'Rien ne joue. Lance la lecture dans Spotify et les demandes suivront.',
  'screen.chat': 'Chat',
  'screen.joinTitle': 'Demander un morceau',
  'screen.joinHint': 'Scanne pour rejoindre le chat',
  'screen.wifiTitle': 'Rejoindre le WiFi',
  'screen.wifiAlt': 'Code QR du réseau WiFi {ssid}',
  'screen.wifiHint': 'Scanne pour te connecter. Le chat s’ouvre tout seul, sinon touche « Se connecter au réseau ».',
  'wifi.name': 'Réseau',
  'wifi.password': 'Mot de passe',

  'message.privateTag': 'toi seul',
  'message.quoteGone': "Le message d'origine n'est plus là",
  'message.reactionCount': { one: '{count} réaction', other: '{count} réactions' },
  'message.pickReaction': 'Choisir une réaction',
  'message.pickReactionGlyph': '+',
  'message.reply': 'répondre',
  'message.replyPlaceholder': 'Répondre à {name}…',
  'message.replyLabel': 'Ta réponse',
  'message.waitingAdmin': 'En attente d’un admin…',
  'message.waitingRequester': 'En attente de la personne qui a demandé…',

  'question.answerPlaceholder': 'Ta réponse…',
  'question.answerLabel': 'Ta réponse',
  'question.send': 'Répondre',
  'question.yes': '👍 Oui',
  'question.no': '👎 Non',

  'composer.placeholder': 'Demande un morceau, ou écris simplement…',
  'composer.label': 'Message',

  'common.send': 'Envoyer',
  'common.cancel': 'Annuler',

  'name.title': 'Comment on t’appelle ?',
  'name.hint': 'Tout le monde dans la salle le voit. Tu peux le changer plus tard.',
  'name.placeholder': 'Ton nom',
  'name.label': 'Nom affiché',
  'name.dialogLabel': 'Choisir un nom affiché',
  'name.submit': 'Rejoindre le chat',
  'name.admin': 'Tu es entré par le lien admin.',

  'emoji.dialogLabel': 'Choisir une réaction',
  'emoji.react': 'Réagir avec {emoji}',
  'emoji.customPlaceholder': "N'importe quel emoji…",
  'emoji.customLabel': 'Emoji personnalisé',
  'emoji.add': 'Ajouter',

  'invite.title': 'Inviter des gens',
  'invite.close': 'Fermer les invitations',
  'invite.tabGuest': 'Invité',
  'invite.tabAdmin': 'Admin',
  'invite.adminWarning':
    "Le lien admin donne le contrôle de la lecture et les demandes prioritaires. Ne le partage qu'avec des gens de confiance. Il cesse de marcher au redémarrage du serveur.",
  'invite.guestHint': 'Qui scanne ça peut rejoindre la salle et demander des morceaux.',
  'invite.qrAltGuest': "Code QR du lien d'invitation invité",
  'invite.qrAltAdmin': "Code QR du lien d'invitation admin",
  'invite.qrPending': 'Préparation du code QR…',
  'invite.copy': 'Copier le lien',
  'invite.copied': 'Copié',
  'invite.wifiHint': 'Tes amis scannent ceci pour rejoindre le WiFi ; le chat s’ouvre tout seul.',
  'invite.copyPassword': 'Copier le mot de passe',

  'queue.title': 'À suivre',
  'queue.skip': 'Passer',
  'queue.close': 'Fermer la file',
  'queue.empty': "Rien en file pour l'instant. Nomme un morceau dans le chat et il apparaîtra ici.",
  'queue.waitNext': 'juste après',
  'queue.waitSoon': 'bientôt',
  'queue.waitMinutes': { one: 'dans {count} min', other: 'dans {count} min' },
  'queue.byBot': 'choisi par le bot',
  'queue.lockedTitle': 'Déjà transmis à Spotify, donc impossible à déplacer',
  'queue.locked': 'figé',
  'queue.voteUp': 'Faire monter {title}',
  'queue.voteDown': 'Faire descendre {title}',
  'queue.playNext': 'Jouer {title} juste après',
  'queue.remove': 'Retirer {title} de la file',
  'queue.committedNote': {
    one: 'Le premier morceau est déjà transmis à Spotify et ne peut plus être déplacé. Pour tout le reste, ce sont les votes qui décident.',
    other:
      'Les {count} premiers morceaux sont déjà transmis à Spotify et ne peuvent plus être déplacés. Pour tout le reste, ce sont les votes qui décident.',
  },

  'error.generic': "Quelque chose s'est mal passé. Réessaie.",
  'error.unknownAction': "Je n'ai pas compris.",
  'error.unknownQuestion': 'Cette question a déjà une réponse.',
  'error.notYourQuestion': "Cette question était pour quelqu'un d'autre.",
  'error.adminOnly': 'Réservé aux admins.',
  'error.emptyMessage': 'Rien à envoyer.',
  'error.nameRequired': "Choisis d'abord un nom.",
  'error.noQueueControl': 'La file ne peut pas être modifiée pour le moment.',
  'error.votingTooFast': 'Doucement — trop de votes.',
  'error.queueEntryGone': 'Ce morceau est déjà transmis à Spotify et ne peut plus être modifié.',
  'error.noPlayback': 'Aucun appareil Spotify actif à contrôler.',
  'error.unsupportedLanguage': "Cette langue n'est pas disponible.",
  'error.queueActionFailed': "La file n'a pas pu être modifiée. Réessaie.",
  'error.copyFailed': 'La copie a échoué ; sélectionne le lien et copie-le à la main.',
};

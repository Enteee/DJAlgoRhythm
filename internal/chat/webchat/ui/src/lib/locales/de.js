// German. Also what Swiss German falls back to, so this stays plain High
// German rather than anything regional.
//
// The interface addresses people informally ("du"), matching the bot.

export default {
  'bar.reconnecting': 'verbinde neu…',
  'bar.online': { one: '{count} online', other: '{count} online' },
  'bar.queue': 'Queue',
  'bar.invite': 'Einladen',
  'bar.adminBadge': 'Admin',
  'bar.nameLabel': 'Dein Anzeigename',
  'bar.namePending': '…',
  'bar.language': 'Sprache',
  'bar.languageCycle': 'Alle Sprachen',
  'bar.fullscreen': 'Vollbild',
  'bar.exitFullscreen': 'Vollbild verlassen',

  'chat.empty':
    'Sag Hallo, oder nenn einen Song. Spotify-Links landen direkt drin; alles andere suche ich dir heraus.',
  'chat.typing': { one: '{names} schreibt…', other: '{names} schreiben…' },
  'chat.typingSeveral': 'mehrere schreiben…',
  'chat.jumpUnread': {
    one: 'Zur {count} neuen Nachricht springen',
    other: 'Zu {count} neuen Nachrichten springen',
  },
  'chat.jumpLatest': 'Zu den neuesten Nachrichten springen',
  'chat.unreadOverflow': '99+',
  'chat.closePanel': 'Bereich schliessen',

  'loading.connecting': 'Verbinde mit dem Raum…',
  'loading.stillTrying':
    'Versuche es weiter. Einladungslinks ändern sich beim Neustart — hol dir einen neuen, falls das bleibt.',

  'spotify.adminPrompt': 'Spotify ist noch nicht verbunden. Melde dich an, damit Wünsche angenommen werden.',
  'spotify.connect': 'Spotify verbinden',
  'spotify.guestWaiting': 'Der DJ verbindet gerade Spotify. Wünsche gehen los, sobald das erledigt ist.',

  'screen.nowPlaying': 'Läuft gerade',
  'screen.requestedBy': 'gewünscht von {name}',
  'screen.nothingPlaying': 'Gerade läuft nichts. Starte die Wiedergabe in Spotify, dann folgen die Wünsche.',
  'screen.chat': 'Chat',
  'screen.joinTitle': 'Song wünschen',
  'screen.joinHint': 'Scannen, um dem Chat beizutreten',
  'screen.wifiTitle': 'Ins WLAN',
  'screen.wifiAlt': 'QR-Code für das WLAN {ssid}',
  'screen.wifiHint': 'Scannen und verbinden. Der Chat öffnet sich von selbst, sonst auf „Im Netzwerk anmelden“ tippen.',

  'message.privateTag': 'nur du',
  'message.quoteGone': 'Die ursprüngliche Nachricht ist nicht mehr da',
  'message.reactionCount': { one: '{count} Reaktion', other: '{count} Reaktionen' },
  'message.pickReaction': 'Reaktion wählen',
  'message.pickReactionGlyph': '+',
  'message.reply': 'antworten',
  'message.replyPlaceholder': 'Antwort an {name}…',
  'message.replyLabel': 'Deine Antwort',
  'message.waitingAdmin': 'Warte auf einen Admin…',
  'message.waitingRequester': 'Warte auf die anfragende Person…',

  'question.answerPlaceholder': 'Deine Antwort…',
  'question.answerLabel': 'Deine Antwort',
  'question.send': 'Antworten',
  'question.yes': '👍 Ja',
  'question.no': '👎 Nein',

  'composer.placeholder': 'Wünsch einen Song, oder schreib einfach…',
  'composer.label': 'Nachricht',

  'common.send': 'Senden',
  'common.cancel': 'Abbrechen',

  'name.title': 'Wie sollen wir dich nennen?',
  'name.hint': 'Alle im Raum sehen das. Du kannst es später ändern.',
  'name.placeholder': 'Dein Name',
  'name.label': 'Anzeigename',
  'name.dialogLabel': 'Anzeigenamen wählen',
  'name.submit': 'Dem Chat beitreten',
  'name.admin': 'Du bist über den Admin-Link beigetreten.',

  'emoji.dialogLabel': 'Reaktion wählen',
  'emoji.react': 'Mit {emoji} reagieren',
  'emoji.customPlaceholder': 'Beliebiges Emoji…',
  'emoji.customLabel': 'Eigenes Emoji',
  'emoji.add': 'Hinzufügen',

  'invite.title': 'Leute einladen',
  'invite.close': 'Einladungen schliessen',
  'invite.tabGuest': 'Gast',
  'invite.tabAdmin': 'Admin',
  'invite.adminWarning':
    'Der Admin-Link gibt Kontrolle über die Wiedergabe und erlaubt Songs mit Vorrang. Teile ihn nur mit Leuten, denen du vertraust. Beim Neustart des Servers verfällt er.',
  'invite.guestHint': 'Wer das scannt, kann dem Raum beitreten und Songs wünschen.',
  'invite.qrAltGuest': 'QR-Code für den Gast-Link',
  'invite.qrAltAdmin': 'QR-Code für den Admin-Link',
  'invite.qrPending': 'QR-Code wird vorbereitet…',
  'invite.copy': 'Link kopieren',
  'invite.copied': 'Kopiert',

  'queue.title': 'Als Nächstes',
  'queue.skip': 'Überspringen',
  'queue.close': 'Queue schliessen',
  'queue.empty': 'Noch nichts in der Queue. Nenn im Chat einen Song, dann steht er hier.',
  'queue.waitNext': 'gleich',
  'queue.waitSoon': 'bald',
  'queue.waitMinutes': { one: 'in {count} Min.', other: 'in {count} Min.' },
  'queue.byBot': 'vom Bot gewählt',
  'queue.lockedTitle': 'Schon an Spotify übergeben und darum nicht mehr verschiebbar',
  'queue.locked': 'fix',
  'queue.voteUp': '{title} nach oben wählen',
  'queue.voteDown': '{title} nach unten wählen',
  'queue.playNext': '{title} als Nächstes spielen',
  'queue.remove': '{title} aus der Queue entfernen',
  'queue.committedNote': {
    one: 'Der erste Song ist schon an Spotify übergeben und lässt sich nicht mehr umsortieren. Über alles darunter entscheiden die Stimmen.',
    other:
      'Die ersten {count} Songs sind schon an Spotify übergeben und lassen sich nicht mehr umsortieren. Über alles darunter entscheiden die Stimmen.',
  },

  'error.generic': 'Da ist etwas schiefgelaufen. Versuch es nochmal.',
  'error.unknownAction': 'Das habe ich nicht verstanden.',
  'error.unknownQuestion': 'Diese Frage ist schon beantwortet.',
  'error.notYourQuestion': 'Diese Frage war an jemand anderen gerichtet.',
  'error.adminOnly': 'Das können nur Admins.',
  'error.emptyMessage': 'Da ist nichts zu senden.',
  'error.nameRequired': 'Wähl zuerst einen Namen.',
  'error.noQueueControl': 'Die Queue lässt sich gerade nicht ändern.',
  'error.votingTooFast': 'Langsam – zu viele Stimmen.',
  'error.queueEntryGone': 'Der Song ist schon an Spotify übergeben und nicht mehr änderbar.',
  'error.noPlayback': 'Kein aktives Spotify-Gerät zum Steuern.',
  'error.unsupportedLanguage': 'Diese Sprache gibt es nicht.',
  'error.queueActionFailed': 'Die Queue liess sich nicht ändern. Versuch es nochmal.',
  'error.copyFailed': 'Kopieren hat nicht funktioniert; markier den Link und kopier ihn selbst.',
};

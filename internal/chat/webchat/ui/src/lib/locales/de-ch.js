// Bärndütsch, matching the voice of the Go catalog in
// internal/i18n/messages_de_ch.go.
//
// Deliberately partial. Anything missing here falls through to de.js, so a key
// belongs in this file only where the dialect genuinely says it differently —
// which for most of the interface's short labels it does not. The locale-parity
// script knows this file may be sparse.
//
// There is no standard orthography for Bärndütsch; this is one consistent
// voice, not a correct one.

export default {
  'bar.reconnecting': 'verbinde nomau…',
  'bar.invite': 'Iiladä',
  'bar.nameLabel': 'Dis Name im Chat',
  'bar.language': 'Sprach',
  'bar.languageCycle': 'Alli Sprache',
  'bar.fullscreen': 'Vollbild',
  'bar.exitFullscreen': 'Vollbild verlah',

  'chat.empty':
    "Sag Hoi, oder nenn es Lied. Spotify-Links chöme grad dri; auso anders sueche ni dr use.",
  'chat.typing': { one: '{names} schribt…', other: '{names} schribe…' },
  'chat.typingSeveral': 'es paar schribe…',
  'chat.jumpUnread': {
    one: 'Zur {count} nöie Nachricht springe',
    other: 'Zu {count} nöie Nachrichte springe',
  },
  'chat.jumpLatest': 'Zu de nöiste Nachrichte springe',
  'chat.closePanel': 'Zuemache',

  'loading.connecting': 'Verbinde mit em Ruum…',
  'loading.stillTrying':
    'Probiers witer. Iladigs-Links ändered bim Neustart — frog nach eme neue, wenn das blibt.',

  'spotify.adminPrompt': 'Spotify isch no nöd verbunde. Mäld di aa, dass Wünsch aagno wärded.',
  'spotify.connect': 'Spotify verbinde',
  'spotify.guestWaiting': 'De DJ verbindet grad Spotify. Wünsch gönd los, sobald das erledigt isch.',

  'screen.nowPlaying': 'Lauft grad',
  'screen.requestedBy': 'gwünscht vo {name}',
  'screen.nothingPlaying': 'Grad lauft nüt. Start d Wiedergab i Spotify, denn chömed d Wünsch.',
  'screen.chat': 'Chat',
  'screen.joinTitle': 'Song wünsche',
  'screen.joinHint': 'Scanne, zum im Chat mitmache',
  'screen.wifiTitle': 'Is WLAN',
  'screen.wifiAlt': 'QR-Code fürs WLAN {ssid}',
  'screen.wifiHint': 'Scanne und verbinde. De Chat gaht vo sälber uf, susch uf „Im Netzwerk aamälde“ tippe.',
  'screen.awardTwins': {
    one: 'Gschmackszwilling: {a} & {b}, {count} gmeinsame Song',
    other: 'Gschmackszwilling: {a} & {b}, {count} gmeinsami Songs',
  },
  'screen.awardBridge': { one: 'D Brugg: {name} verbindet {count} Crew', other: 'D Brugg: {name} verbindet {count} Crews' },
  'screen.awardTrendsetter': {
    one: 'Trendsetter: {name}, {count} Upvote für „{title}“',
    other: 'Trendsetter: {name}, {count} Upvotes, di meischte für „{title}“',
  },
  'screen.badge.playing': 'Hinder em Song, wo grad lauft',
  'screen.badge.twins': 'Gschmackszwilling',
  'screen.badge.bridge': 'D Brugg',
  'screen.awardUpvoter': {
    one: 'Meischti Upvotes: {name}, {count} Song aagfüüret',
    other: 'Meischti Upvotes: {name}, {count} Songs aagfüüret',
  },
  'screen.awardDownvoter': {
    one: 'Meischti Downvotes: {name}, {count} Song go schlafe gschickt',
    other: 'Meischti Downvotes: {name}, {count} Songs go schlafe gschickt',
  },
  'wifi.name': 'Netzwerk',
  'wifi.password': 'Passwort',

  'message.privateTag': 'nume du',
  'message.ignoredTag': 'ignoriert',
  'message.ignoredHint': 'De DJ het das für Gschnurr ghalte, nid für ä Songwunsch. Säg’s angers, we du ä Song gmeint hesch.',
  'message.quoteGone': 'D ursprünglichi Nachricht isch nid me da',
  'message.reactionCount': { one: '{count} Reaktion', other: '{count} Reaktione' },
  'message.pickReaction': 'Reaktion uswähle',
  'message.reply': 'antworte',
  'message.replyPlaceholder': 'Antwort a {name}…',
  'message.replyLabel': 'Dini Antwort',
  'message.waitingAdmin': 'Warte uf en Admin…',
  'message.waitingRequester': 'Warte uf die Person wo gfragt het…',

  'question.answerPlaceholder': 'Dini Antwort…',
  'question.answerLabel': 'Dini Antwort',
  'question.send': 'Antworte',
  'question.yes': '👍 Ja',
  'question.no': '👎 Nei',

  'composer.placeholder': 'Wünsch es Lied, oder schrib eifach…',
  'composer.label': 'Nachricht',

  'common.send': 'Schicke',
  'common.cancel': 'Abbräche',

  'name.title': 'Wie söu mer di nenne?',
  'name.hint': 'Aui im Ruum gseh das. Chasch es spöter ändere.',
  'name.placeholder': 'Dis Name',
  'name.label': 'Name im Chat',
  'name.dialogLabel': 'Name uswähle',
  'name.submit': 'Zum Chat dazue',
  'name.admin': 'Du bisch über dr Admin-Link derzue cho.',

  'emoji.dialogLabel': 'Reaktion uswähle',
  'emoji.react': 'Mit {emoji} reagiere',
  'emoji.customPlaceholder': 'Es beliebigs Emoji…',
  'emoji.customLabel': 'Eiges Emoji',
  'emoji.add': 'Dezuefüege',

  'invite.title': 'Lüt iiladä',
  'invite.close': 'Iiladige zuemache',
  'invite.tabGuest': 'Gast',
  'invite.adminWarning':
    'Dr Admin-Link git Kontroue über d Musig und erlaubt Lieder mit Vorrang. Gib ne nume Lüt wo du vertrouisch. Bim Neustart vom Server verfaut er.',
  'invite.guestHint': 'Wär das scannt, cha im Ruum mitmache und Lieder wünsche.',
  'invite.qrAltGuest': 'QR-Code für dr Gast-Link',
  'invite.qrAltAdmin': 'QR-Code für dr Admin-Link',
  'invite.qrPending': 'QR-Code wird vorbereitet…',
  'invite.copy': 'Link kopiere',
  'invite.copied': 'Kopiert',
  'invite.wifiHint': 'Fründe scanned das, zum is WLAN cho; de Chat gaht vo sälber uf.',
  'invite.copyPassword': 'Passwort kopiere',

  'queue.title': 'Als Nächts',
  'queue.count': { one: '{count} i dr Queue', other: '{count} i dr Queue' },
  'queue.skip': 'Überspringe',
  'queue.close': 'Queue zuemache',
  'queue.empty': 'Nonig öppis i dr Queue. Nenn im Chat es Lied, de stoht s da.',
  'queue.waitNext': 'grad',
  'queue.waitSoon': 'gli',
  'queue.waitMinutes': { one: 'i {count} Min.', other: 'i {count} Min.' },
  'queue.byBot': 'vom Bot gwählt',
  'queue.lockedTitle': 'Scho a Spotify übergä und drum nid me verschiebbar',
  'queue.locked': 'fix',
  'queue.voteUp': '{title} ufe wähle',
  'queue.voteDown': '{title} abe wähle',
  'queue.playNext': '{title} als Nächschts spiele',
  'queue.remove': '{title} us dr Queue nä',
  'queue.committedNote': {
    one: 'Z erste Lied isch scho a Spotify übergä und lat sech nid me umsortiere. Über aus drunder entscheide d Stimme.',
    other:
      'D erste {count} Lieder si scho a Spotify übergä und la sech nid me umsortiere. Über aus drunder entscheide d Stimme.',
  },

  'error.generic': 'Öppis isch schief gloffe. Probier s nomau.',
  'error.unknownAction': 'Das han i nid verstande.',
  'error.unknownQuestion': 'Die Frag isch scho beantwortet.',
  'error.notYourQuestion': 'Die Frag isch a öpper anders grichtet gsi.',
  'error.adminOnly': 'Das chöi nume Admins.',
  'error.emptyMessage': 'Da isch nüt zum Schicke.',
  'error.nameRequired': 'Wähl zersch e Name.',
  'error.noQueueControl': 'D Queue lat sech grad nid ändere.',
  'error.votingTooFast': 'Langsam – z viu Stimme.',
  'error.queueEntryGone': 'Das Lied isch scho a Spotify übergä und nid me änderbar.',
  'error.noPlayback': 'Kei aktivs Spotify-Grät zum Stüüre.',
  'error.queueActionFailed': 'D Queue het sech nid ändere la. Probier s nomau.',
  'error.copyFailed': 'Kopiere het nid funktioniert; markier dr Link und kopier ne säuber.',
  // The people list, where admins promote and demote.
  'people.title': { one: '{count} Person da', other: '{count} Lüt da' },
  'people.open': 'Wär isch da',
  'people.you': '(du)',
  'people.makeAdmin': 'Zum Admin mache',
  'people.removeAdmin': 'Admin wägnä',
  'notice.nowAdmin': 'Du bisch jitz Admin.',
  'notice.noLongerAdmin': 'Du bisch nümm Admin.',
  // The Devices panel (appliance only).
  'bar.devices': 'Grät',
  'devices.title': 'Grät im WLAN',
  'devices.empty': 'No niemer im WLAN.',
  'devices.confirmGrant': 'Internet gä?',
  'devices.confirmRevoke': 'Wägnä?',
};

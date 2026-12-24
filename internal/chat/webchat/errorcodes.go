package webchat

import "errors"

// Error codes sent to clients when an action is refused.
//
// A code rather than a sentence, because the wording belongs to the interface:
// the client has the catalog for its own chrome and translates these there, in
// the viewer's language, and a notice already on screen stays correct when
// someone switches language. The server keeps sending the English text too, as
// a diagnostic and as a fallback for a client that does not know the code.
const (
	codeUnknownAction      = "unknownAction"
	codeUnknownQuestion    = "unknownQuestion"
	codeNotYourQuestion    = "notYourQuestion"
	codeAdminOnly          = "adminOnly"
	codeEmptyMessage       = "emptyMessage"
	codeNameRequired       = "nameRequired"
	codeNoQueueControl     = "noQueueControl"
	codeVotingTooFast      = "votingTooFast"
	codeQueueEntryGone     = "queueEntryGone"
	codeNoPlayback         = "noPlayback"
	codeUnsupportedLang    = "unsupportedLanguage"
	codeQueueActionFailed  = "queueActionFailed"
	codeUnknownUser        = "unknownUser"
	codeOwnRole            = "ownRole"
	codeLinkAdmin          = "linkAdmin"
	codeNoDeviceControl    = "noDeviceControl"
	codeDevicesUnavailable = "devicesUnavailable"
	codeUnknownLook        = "unknownLook"
	codeNothingPlaying     = "nothingPlaying"
	codeInvalidSettings    = "invalidSettings"
	codePrivateOff         = "privateOff"
	codeSocialOff          = "socialOff"
	codePrivateRefused     = "privateRefused"
	codeOwnPrivate         = "ownPrivate"
	codeTooFast            = "tooFast"
	codeInvalidTags        = "invalidTags"
	codeInvalidDrawing     = "invalidDrawing"
	codeDrawingRemoved     = "drawingRemoved"
	codeNothingToGoOn      = "nothingToGoOn"
	codeUnplayable         = "unplayable"
	codeInvalidExclusion   = "invalidExclusion"
	codeSongChanged        = "songChanged"
	codeNotPinnable        = "notPinnable"
	codeSomethingWentWrong = "generic"
)

// errorCodes maps each refusal to its wire code. Anything unmapped is reported
// as generic rather than leaking an internal message to a guest.
var errorCodes = map[error]string{
	errUnknownAction:      codeUnknownAction,
	errUnknownQuestion:    codeUnknownQuestion,
	errNotYourQuestion:    codeNotYourQuestion,
	errAdminOnly:          codeAdminOnly,
	errEmptyMessage:       codeEmptyMessage,
	errNameRequired:       codeNameRequired,
	errNoQueueControl:     codeNoQueueControl,
	errVotingTooFast:      codeVotingTooFast,
	errQueueEntryGone:     codeQueueEntryGone,
	errNoPlayback:         codeNoPlayback,
	errUnknownLook:        codeUnknownLook,
	errNothingPlaying:     codeNothingPlaying,
	errInvalidSettings:    codeInvalidSettings,
	errPrivateOff:         codePrivateOff,
	errSocialOff:          codeSocialOff,
	errPrivateRefused:     codePrivateRefused,
	errOwnPrivate:         codeOwnPrivate,
	errTooFast:            codeTooFast,
	errInvalidTags:        codeInvalidTags,
	errInvalidDrawing:     codeInvalidDrawing,
	errDrawingRemoved:     codeDrawingRemoved,
	errUnknownLanguage:    codeUnsupportedLang,
	errQueueActionFailed:  codeQueueActionFailed,
	errNothingToGoOn:      codeNothingToGoOn,
	errUnplayable:         codeUnplayable,
	errInvalidExclusion:   codeInvalidExclusion,
	errSongChanged:        codeSongChanged,
	errNotPinnable:        codeNotPinnable,
	errUnknownUser:        codeUnknownUser,
	errOwnRole:            codeOwnRole,
	errLinkAdmin:          codeLinkAdmin,
	errNoDeviceControl:    codeNoDeviceControl,
	errDevicesUnavailable: codeDevicesUnavailable,
}

// errorEvent renders a refused action for the client that attempted it.
func errorEvent(err error) *serverEvent {
	for sentinel, code := range errorCodes {
		if errors.Is(err, sentinel) {
			return &serverEvent{Type: eventError, Code: code, Reason: sentinel.Error()}
		}
	}

	return &serverEvent{Type: eventError, Code: codeSomethingWentWrong, Reason: err.Error()}
}

package memory

import (
	"arion.local/desktop/ui/shared/config"
	"arion.local/desktop/ui/shared/copy"
	"arion.local/desktop/ui/shared/icons"
	"arion.local/desktop/ui/shared/kit"
	"arion.local/desktop/ui/shared/runtime"
	"arion.local/desktop/ui/shared/theme"
	"github.com/egoist/mygo/ui"
)

var iconSaved = icons.CircleCheck

// failures maps every runtime.MemoryCodes value to its sentence.
var failures = map[string]copy.Key{
	runtime.MemoryCodeAddress:         copy.MemoryFailAddress,
	runtime.MemoryCodeUnreachable:     copy.MemoryFailUnreachable,
	runtime.MemoryCodeRejected:        copy.MemoryFailRejected,
	runtime.MemoryCodePayloadRejected: copy.MemoryFailPayload,
	runtime.MemoryCodeHealth:          copy.MemoryFailHealth,
	runtime.MemoryCodeRemote:          copy.MemoryFailRemote,
	runtime.MemoryCodeStore:           copy.MemoryFailSecureStore,
	runtime.MemoryCodeStoreKey:        copy.MemoryFailStoreKey,
	runtime.MemoryCodeStoreCorrupt:    copy.MemoryFailStoreCorrupt,
	runtime.MemoryCodeStoreIO:         copy.MemoryFailStoreIO,
	runtime.MemoryCodeParseFailed:     copy.MemoryFailParse,
	runtime.MemoryCodeUnreadable:      copy.MemoryFailUnreadable,
	runtime.MemoryCodePermission:      copy.MemoryScreenAccess,
	runtime.MemoryCodeSecureInput:     copy.MemoryFailSecureInput,
	runtime.MemoryCodeExcluded:        copy.MemoryFailExcluded,
	runtime.MemoryCodeNoWindow:        copy.MemoryFailNoWindow,
	runtime.MemoryCodeOCR:             copy.MemoryFailOCR,
	runtime.MemoryCodeNoText:          copy.MemoryFailNoText,
	runtime.MemoryCodePort:            copy.MemoryFailPort,
	runtime.MemoryCodeOff:             copy.MemoryFailOff,
	runtime.MemoryCodeInvalidTerm:     copy.VocabTermInvalid,
	runtime.MemoryCodeUnsupported:     copy.MemoryFailUnsupported,
}

// Failure is the sentence for a memory failure code. An unknown code still
// shows a sentence, never nothing.
func Failure(code string) copy.Key {
	if key, ok := failures[code]; ok {
		return key
	}
	return copy.MemoryFailStoreIO
}

// failureLine states a failure under a row's title: the alert glyph in
// Danger beside the sentence in Text ink.
func failureLine(c *ui.Context, tokens theme.Tokens, messages copy.Catalog, code string) {
	kit.Notice(c, tokens, tokens.Danger, messages.Text(Failure(code)), nil)
}

// storeFailure shows that the local store fails closed.
func storeFailure(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	code := store.State.Memory.Store.Failure
	if code == "" {
		return
	}
	kit.Divider(c, tokens)
	ui.Column(c).Padding(10, 16).Children(func() { failureLine(c, tokens, store.Copy(), code) })
}

// Name is a destination's or agent client's product name.
func Name(id string) string {
	if name, ok := config.MemoryNames[id]; ok {
		return name
	}
	return id
}

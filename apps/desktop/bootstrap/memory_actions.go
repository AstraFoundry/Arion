package bootstrap

import (
	"arion.local/core/application"
	"arion.local/desktop/ui/shared/runtime"
	"github.com/egoist/mygo"
)

var _ runtime.MemoryActions = actions{}

func (x actions) ConnectMemoryTarget(id, baseURL, key string, remote bool) {
	x.a.connectMemoryTarget(id, baseURL, key, remote)
}

func (x actions) DisconnectMemoryTarget(id string) { x.a.disconnectMemoryTarget(id) }

func (x actions) SetMemoryTargetSources(id string, sources []runtime.MemorySource) {
	x.a.setMemoryTargetSources(id, sources)
}

func (x actions) RetryMemoryTarget(id string) { x.a.retryMemoryTarget(id) }

func (x actions) AcceptMemorySuggestion(id string) error { return x.acceptMemorySuggestion(id) }

func (x actions) DismissMemorySuggestion(id string) { x.a.dismissMemorySuggestion(id) }

func (x actions) DeleteMemory(targets bool) { x.a.deleteMemory(targets) }

func (x actions) SaveSelectionToMemory() error { return x.a.saveSelectionToMemory() }

func (a *App) dismissMemorySelection() {
	a.publishSelection(application.SelectionOffer{}, false, mygo.Rectangle{}, false, false)
}

func (x actions) CaptureScreenText() { x.a.captureScreenText() }

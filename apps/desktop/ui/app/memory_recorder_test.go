package app

import (
	"strings"

	"arion.local/desktop/ui/shared/runtime"
)

func (r *recorder) ConnectMemoryTarget(id, baseURL, key string, remote bool) {
	mode := "local"
	if remote {
		mode = "remote"
	}
	r.call("memory-connect:" + id + ":" + baseURL + ":" + mode)
}
func (r *recorder) DisconnectMemoryTarget(id string) { r.call("memory-disconnect:" + id) }
func (r *recorder) SetMemoryTargetSources(id string, sources []runtime.MemorySource) {
	names := make([]string, len(sources))
	for i, s := range sources {
		names[i] = string(s)
	}
	r.call("memory-sources:" + id + ":" + strings.Join(names, ","))
}
func (r *recorder) RetryMemoryTarget(id string) { r.call("memory-retry:" + id) }
func (r *recorder) CaptureScreenText()          { r.call("memory-capture") }
func (r *recorder) AcceptMemorySuggestion(id string) error {
	r.call("memory-accept:" + id)
	return r.vocabError
}
func (r *recorder) DismissMemorySuggestion(id string) { r.call("memory-dismiss:" + id) }
func (r *recorder) DeleteMemory(targets bool) {
	if targets {
		r.call("memory-delete:targets")
		return
	}
	r.call("memory-delete")
}
func (r *recorder) RegenerateMemoryEndpointKey() { r.call("memory-endpoint-regenerate") }
func (r *recorder) CopyMemoryEndpointKey() bool  { r.call("memory-endpoint-copy"); return true }
func (r *recorder) SaveSelectionToMemory() error {
	r.call("memory-save-selection")
	return r.selectionError
}

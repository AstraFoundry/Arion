package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"arion.local/core/domain"
)

type screenShot struct {
	window ScreenWindow
	ok     bool
}

type screenGrab struct {
	supported bool
	permitted bool
	script    []screenShot
	fronts    int
	captures  int
	reads     int
	releases  int
	text      string
}

func (g *screenGrab) Supported() bool { return g.supported }
func (g *screenGrab) Permitted() bool { return g.permitted }
func (g *screenGrab) Front() (ScreenWindow, bool) {
	g.fronts++
	if len(g.script) == 0 {
		return ScreenWindow{}, false
	}
	i := g.fronts - 1
	if i >= len(g.script) {
		i = len(g.script) - 1
	}
	shot := g.script[i]
	return shot.window, shot.ok
}
func (g *screenGrab) Capture(context.Context, uint64) (ScreenImage, error) {
	g.captures++
	return ScreenImage{Token: 1}, nil
}
func (g *screenGrab) Recognize(context.Context, ScreenImage) (string, error) {
	g.reads++
	return g.text, nil
}
func (g *screenGrab) Release(ScreenImage) { g.releases++ }

func editorWindow() ScreenWindow {
	return ScreenWindow{AppID: "editor.app", AppName: "Editor", WindowID: 7, Known: true}
}

func screenService(grab ScreenGrabber, store *captureTestStore) ScreenCapture {
	return ScreenCapture{Grab: grab, Store: NewCaptureService(store, &memoryTestClock{now: time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC)})}
}

func TestScreenCaptureRefusesBlockedTargets(t *testing.T) {
	prefs := MemoryPreferences{Enabled: true, Sources: MemorySources, ExcludedApps: []string{"blocked.app"}}
	secret := "Authorization: Bearer ABCDEFGHIJKLMNOP"
	cases := []screenShot{
		{window: ScreenWindow{Own: true, AppID: "si.astrafoundry.arion", WindowID: 1, Known: true}},
		{window: ScreenWindow{Secure: true, AppID: "editor.app", WindowID: 2, Known: true}},
		{window: ScreenWindow{AppID: "blocked.app", WindowID: 3, Known: true}},
		{window: ScreenWindow{AppID: "com.1password.1password", WindowID: 4, Known: true}},
		{window: ScreenWindow{WindowID: 5}},
		{window: ScreenWindow{AppID: "editor.app", Known: true}},
	}
	for _, shot := range cases {
		store := &captureTestStore{records: map[string]domain.Evidence{}}
		grab := &screenGrab{supported: true, permitted: true, script: []screenShot{shot}, text: secret}
		chars, code, err := screenService(grab, store).Run(context.Background(), prefs, nil)
		if err != nil || chars != 0 || code == "" || grab.captures != 0 || grab.reads != 0 || len(store.chunks) != 0 {
			t.Fatalf("window %+v stored (%d, %q, %v) captures %d reads %d chunks %d", shot.window, chars, code, err, grab.captures, grab.reads, len(store.chunks))
		}
	}
}

func TestScreenCaptureDropsStaleFrameBeforeRecognition(t *testing.T) {
	store := &captureTestStore{records: map[string]domain.Evidence{}}
	first, second := editorWindow(), editorWindow()
	second.WindowID = 8
	grab := &screenGrab{supported: true, permitted: true, text: "visible text", script: []screenShot{{window: first, ok: true}, {window: second, ok: true}}}
	chars, code, err := screenService(grab, store).Run(context.Background(), MemoryPreferences{Enabled: true, Sources: MemorySources}, nil)
	if err != nil || chars != 0 || code != ScreenNoWindow || grab.captures != 1 || grab.reads != 0 || grab.releases != 1 || len(store.chunks) != 0 {
		t.Fatalf("stale frame (%d, %q, %v) captures %d reads %d releases %d chunks %d", chars, code, err, grab.captures, grab.reads, grab.releases, len(store.chunks))
	}
}

func TestScreenCaptureStoresRedactedText(t *testing.T) {
	store := &captureTestStore{records: map[string]domain.Evidence{}}
	grab := &screenGrab{supported: true, permitted: true, text: "Authorization: Bearer ABCDEFGHIJKLMNOP", script: []screenShot{{window: editorWindow(), ok: true}}}
	chars, code, err := screenService(grab, store).Run(context.Background(), MemoryPreferences{Enabled: true, Sources: MemorySources}, nil)
	if err != nil || code != "" || chars == 0 || grab.captures != 1 || grab.reads != 1 || len(store.chunks) != 1 {
		t.Fatalf("save (%d, %q, %v) captures %d reads %d chunks %d", chars, code, err, grab.captures, grab.reads, len(store.chunks))
	}
	if strings.Contains(store.chunks[0].Text, "ABCDEFGHIJKLMNOP") || store.chunks[0].SourceKind != domain.EvidenceScreen {
		t.Fatalf("stored %q kind %s", store.chunks[0].Text, store.chunks[0].SourceKind)
	}
}

func TestScreenCaptureReportsPermissionAndUnsupported(t *testing.T) {
	prefs := MemoryPreferences{Enabled: true, Sources: MemorySources}
	store := &captureTestStore{records: map[string]domain.Evidence{}}
	denied := &screenGrab{supported: true, script: []screenShot{{window: editorWindow(), ok: true}}}
	if _, code, err := screenService(denied, store).Run(context.Background(), prefs, nil); err != nil || code != ScreenPermission || denied.captures != 0 {
		t.Fatalf("permission (%q, %v) captures %d", code, err, denied.captures)
	}
	unsupported := &screenGrab{supported: false, permitted: true}
	if _, code, err := screenService(unsupported, store).Run(context.Background(), prefs, nil); err != nil || code != ScreenUnsupported || unsupported.fronts != 0 {
		t.Fatalf("unsupported (%q, %v) fronts %d", code, err, unsupported.fronts)
	}
	if _, code, err := screenService(&screenGrab{supported: true, permitted: true}, store).Run(context.Background(), MemoryPreferences{}, nil); err != nil || code != ScreenOff {
		t.Fatalf("off (%q, %v)", code, err)
	}
}

func TestScreenCaptureDropsTextWhenFocusChangesDuringRecognition(t *testing.T) {
	store := &captureTestStore{records: map[string]domain.Evidence{}}
	same, moved := editorWindow(), editorWindow()
	moved.WindowID = 9
	grab := &screenGrab{supported: true, permitted: true, text: "visible text", script: []screenShot{{window: same, ok: true}, {window: same, ok: true}, {window: moved, ok: true}}}
	chars, code, err := screenService(grab, store).Run(context.Background(), MemoryPreferences{Enabled: true, Sources: MemorySources}, nil)
	if err != nil || chars != 0 || code != ScreenNoWindow || grab.reads != 1 || len(store.chunks) != 0 {
		t.Fatalf("late change (%d, %q, %v) reads %d chunks %d", chars, code, err, grab.reads, len(store.chunks))
	}
}

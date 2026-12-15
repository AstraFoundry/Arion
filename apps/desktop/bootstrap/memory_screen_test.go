package bootstrap

import (
	"context"
	goruntime "runtime"
	"slices"
	"testing"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/ui/shared/runtime"
)

type countingGrab struct {
	supported bool
	permitted bool
	script    []application.ScreenWindow
	ok        []bool
	fronts    int
	captures  int
	reads     int
	text      string
}

func (g *countingGrab) Supported() bool { return g.supported }
func (g *countingGrab) Permitted() bool { return g.permitted }
func (g *countingGrab) Front() (application.ScreenWindow, bool) {
	g.fronts++
	if len(g.script) == 0 {
		return application.ScreenWindow{}, false
	}
	i := g.fronts - 1
	if i >= len(g.script) {
		i = len(g.script) - 1
	}
	ok := true
	if i < len(g.ok) {
		ok = g.ok[i]
	}
	return g.script[i], ok
}
func (g *countingGrab) Capture(context.Context, uint64) (application.ScreenImage, error) {
	g.captures++
	return application.ScreenImage{Token: 1}, nil
}
func (g *countingGrab) Recognize(context.Context, application.ScreenImage) (string, error) {
	g.reads++
	return g.text, nil
}
func (g *countingGrab) Release(application.ScreenImage) {}

func TestScreenCaptureBlocksAndDropsStaleFrames(t *testing.T) {
	a, store, _ := newMemoryTestApp(t)
	a.state.Preferences.Memory.ExcludedApps = []string{"blocked.app"}
	editor := application.ScreenWindow{AppID: "editor.app", AppName: "Editor", WindowID: 4, Known: true}
	moved := editor
	moved.WindowID = 5
	for _, tc := range []struct {
		name string
		grab *countingGrab
		code string
	}{
		{"arion", &countingGrab{supported: true, permitted: true, script: []application.ScreenWindow{{Own: true, AppID: "si.astrafoundry.arion", WindowID: 1, Known: true}}}, runtime.MemoryCodeExcluded},
		{"excluded", &countingGrab{supported: true, permitted: true, script: []application.ScreenWindow{{AppID: "blocked.app", WindowID: 2, Known: true}}}, runtime.MemoryCodeExcluded},
		{"stale", &countingGrab{supported: true, permitted: true, script: []application.ScreenWindow{editor, moved}, text: "visible"}, runtime.MemoryCodeNoWindow},
		{"unsupported", &countingGrab{}, runtime.MemoryCodeUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.portal.screen = tc.grab
			a.portal.screenEpoch = 0
			a.state.Memory.Capture = runtime.MemoryCapture{}
			actions{a}.CaptureScreenText()
			pumpMemoryTest(t, a, func() bool { return a.state.Memory.Capture.Phase != runtime.MemoryCaptureCapturing })
			if a.state.Memory.Capture.Phase != runtime.MemoryCaptureFailed || a.state.Memory.Capture.Failure != tc.code {
				t.Fatalf("capture state %+v", a.state.Memory.Capture)
			}
			if tc.name == "stale" && (tc.grab.captures != 1 || tc.grab.reads != 0) {
				t.Fatalf("stale captures %d reads %d", tc.grab.captures, tc.grab.reads)
			}
			if tc.name != "stale" && (tc.grab.captures != 0 || tc.grab.reads != 0) {
				t.Fatalf("blocked captures %d reads %d", tc.grab.captures, tc.grab.reads)
			}
			select {
			case record := <-store.appendEvidence:
				t.Fatalf("stored %q", record.Text)
			default:
			}
		})
	}
}

func TestScreenCaptureStoresRedactedScreenText(t *testing.T) {
	a, store, _ := newMemoryTestApp(t)
	window := application.ScreenWindow{AppID: "editor.app", AppName: "Editor", WindowID: 4, Known: true}
	grab := &countingGrab{supported: true, permitted: true, text: "Authorization: Bearer ABCDEFGHIJKLMNOP", script: []application.ScreenWindow{window}}
	a.portal.screen = grab
	actions{a}.CaptureScreenText()
	var record domain.Evidence
	pumpMemoryTest(t, a, func() bool {
		select {
		case record = <-store.appendEvidence:
			return true
		default:
			return a.state.Memory.Capture.Phase == runtime.MemoryCaptureFailed
		}
	})
	if a.state.Memory.Capture.Phase != runtime.MemoryCaptureSaved || a.state.Memory.Capture.Characters == 0 || grab.reads != 1 {
		t.Fatalf("state %+v reads %d", a.state.Memory.Capture, grab.reads)
	}
	if record.SourceKind != domain.EvidenceScreen || record.Text == grab.text {
		t.Fatalf("stored %#v", record)
	}
}

func TestMemoryCaptureShortcutIsOffUntilAssigned(t *testing.T) {
	for _, platform := range []string{"darwin", "windows"} {
		t.Run(platform, func(t *testing.T) {
			var prefs application.Preferences
			if _, ok := memoryCaptureAccelerator(platform, prefs, ""); ok {
				t.Fatal("empty shortcut is active")
			}
			prefs.Memory.CaptureShortcut = "ctrl+shift+k"
			key, ok := application.ClipboardShortcutKey(platform, prefs.Memory.CaptureShortcut)
			if !ok {
				t.Fatal("shortcut was rejected")
			}
			prefs.HoldKey = key
			if _, ok := memoryCaptureAccelerator(platform, prefs, ""); ok {
				t.Fatal("conflicting shortcut is active")
			}
			prefs.HoldKey = ""
			if _, ok := memoryCaptureAccelerator(platform, prefs, "recording"); ok {
				t.Fatal("shortcut stays active while a key is being recorded")
			}
			if _, ok := memoryCaptureAccelerator(platform, prefs, ""); !ok {
				t.Fatal("assigned shortcut is inactive")
			}
		})
	}
	if _, ok := memoryCaptureAccelerator("linux", application.Preferences{Memory: application.MemoryPreferences{CaptureShortcut: "ctrl+shift+k"}}, ""); ok {
		t.Fatal("unsupported platform accepted the shortcut")
	}
}

type sceneTermStore struct {
	ports.EvidenceStore
	started chan ports.MemoryScope
	release chan struct{}
	text    string
}

func (s sceneTermStore) TermStatistics(ctx context.Context, scope ports.MemoryScope) ([]domain.Evidence, error) {
	s.started <- scope
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.release:
		return []domain.Evidence{{Text: s.text, AppID: scope.AppID}}, nil
	}
}

func TestSceneTermsMergeAtRecordingStart(t *testing.T) {
	a, _, _ := newMemoryTestApp(t)
	release := make(chan struct{})
	store := sceneTermStore{started: make(chan ports.MemoryScope, 1), release: release, text: "LocalAPI"}
	a.portal.scenes = application.NewSceneTermCache(store, nil, memoryClock{})
	a.prefs.Memory.SceneHotwords = true
	a.state.Preferences = a.prefs
	a.hotwordEntries = []domain.MemoryEntry{{To: "Approved", Hotword: true, Origin: domain.OriginUser}}
	a.asrHotwords = domain.ASRHotwords(a.hotwordEntries)
	a.sceneScope = ports.MemoryScope{AppID: "editor.app"}
	result := a.portal.scenes.Refresh(context.Background(), a.prefs.Memory, application.MemoryTermQuery{Recall: ports.MemoryRecallRequest{Scope: a.sceneScope}})
	select {
	case <-store.started:
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
	}
	if got := a.recognitionHotwords(); !slices.Equal(got, []string{"Approved"}) {
		t.Fatalf("pending scene delayed recording: %v", got)
	}
	close(release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if got := a.recognitionHotwords(); !slices.Equal(got, []string{"Approved", "LocalAPI"}) {
		t.Fatalf("scene terms were not merged: %v", got)
	}
	if slices.Contains(a.asrHotwords, "LocalAPI") {
		t.Fatal("scene term was persisted")
	}
	a.noteSceneCorrection(application.EditReport{Outcome: domain.EditOutcome{Pairs: []domain.Replacement{{From: "LocalAPI", To: "Other"}}}})
	if got := a.recognitionHotwords(); slices.Contains(got, "LocalAPI") {
		t.Fatalf("corrected scene term remained: %v", got)
	}
}

func TestPlatformScreenCaptureMatchesHost(t *testing.T) {
	if platformScreenGrabber().Supported() != (goruntime.GOOS == "darwin") {
		t.Fatalf("supported %v on %s", platformScreenGrabber().Supported(), goruntime.GOOS)
	}
}

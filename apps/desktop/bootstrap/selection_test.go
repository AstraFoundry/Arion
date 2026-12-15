package bootstrap

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/desktop/infrastructure/settings"
	"arion.local/desktop/infrastructure/vocabulary"
	"github.com/egoist/mygo"
)

type selectionPlatform struct {
	Platform
	text       string
	secure     bool
	readErr    error
	reads      atomic.Int32
	started    int
	stopped    int
	sink       func()
	startError error
	source     application.SelectionSource
}

func (p *selectionPlatform) ReadSelection() (string, bool, error) {
	p.reads.Add(1)
	return p.text, p.secure, p.readErr
}
func (p *selectionPlatform) SelectionAnchor() (int, int, int, int, bool) { return 0, 0, 0, 0, false }
func (p *selectionPlatform) SelectionSource() application.SelectionSource {
	return p.source
}
func (p *selectionPlatform) StartSelectionWatch(sink func()) error {
	p.started++
	p.sink = sink
	return p.startError
}
func (p *selectionPlatform) StopSelectionWatch() { p.stopped++ }

func TestSelectionWatchSwitchSecureAndURL(t *testing.T) {
	synctest.Test(t, testSelectionWatchSwitchSecureAndURL)
}

func testSelectionWatchSwitchSecureAndURL(t *testing.T) {
	platform := &selectionPlatform{text: "SelectionTerm"}
	app := &App{platform: platform}
	app.prefs = application.DefaultPreferences("linux")
	app.prefs.Selection.Enabled = true
	app.syncSelectionWatch(false, false)
	if platform.started != 0 || platform.reads.Load() != 0 {
		t.Fatal("the watch started without a change")
	}
	app.syncSelectionWatch(false, true)
	defer close(app.selectionClicks)
	if platform.started != 1 || platform.sink == nil {
		t.Fatal("the watch did not start")
	}
	platform.sink()
	waitSelection(t, func() bool {
		offer, ok := app.currentSelection()
		return platform.reads.Load() == 1 && ok && offer.Text == "SelectionTerm"
	})
	app.prefs.Selection.Enabled = false
	app.syncSelectionWatch(true, false)
	platform.sink()
	synctest.Wait()
	if platform.reads.Load() != 1 {
		t.Fatalf("switch off read the selection: reads=%d", platform.reads.Load())
	}
	if _, ok := app.currentSelection(); platform.stopped != 1 || ok {
		t.Fatal("switch off kept the offer")
	}

	app.prefs.Selection.Enabled = true
	app.selectionOK = true
	app.selectionOffer = application.SelectionOffer{Text: "SelectionTerm"}
	platform.secure = true
	if err := (actions{app}).CopySelection(); domain.CodeOf(err) != domain.CodeSecureFieldBlocked {
		t.Fatalf("secure copy: %v", err)
	}
	var opened string
	app.openSelectionURL = func(raw string) error { opened = raw; return nil }
	app.prefs.Selection.Clients[0].Enabled = true
	platform.secure = false
	if err := (actions{app}).OpenSelection(application.SelectionActionExplain, "", ""); err != nil {
		t.Fatal(err)
	}
	want, err := app.prefs.Selection.SelectionURL(application.SelectionActionExplain, "", "SelectionTerm", "")
	if err != nil || opened != want || opened == "" {
		t.Fatalf("opened %s want %s (%v)", opened, want, err)
	}
	app.prefs.Selection.Clients[1].Enabled = true
	if err := (actions{app}).OpenSelection(application.SelectionActionTranslate, application.SelectionClientChatGPT, ""); err != nil {
		t.Fatal(err)
	}
	if want, _ := app.prefs.Selection.SelectionURL(application.SelectionActionTranslate, application.SelectionClientChatGPT, "SelectionTerm", ""); opened != want || !strings.HasPrefix(opened, "codex://") {
		t.Fatalf("chosen client opened %s", opened)
	}
	opened = ""
	if err := (actions{app}).OpenSelection("missing", "", ""); !errors.Is(err, application.ErrSelectionAction) || opened != "" {
		t.Fatalf("missing action opened %q: %v", opened, err)
	}
}

func TestSelectionDisableFromBar(t *testing.T) {
	synctest.Test(t, testSelectionDisableFromBar)
}

func testSelectionDisableFromBar(t *testing.T) {
	safari := application.SelectionSource{App: "com.apple.Safari", AppName: "Safari", Site: "example.com"}
	platform := &selectionPlatform{text: "SelectionTerm", source: safari}
	app := &App{platform: platform, prefStore: settings.Store{Path: filepath.Join(t.TempDir(), "preferences.json")}}
	app.prefs = application.DefaultPreferences("linux")
	app.prefs.Selection.Enabled = true
	app.state.Preferences = app.prefs
	app.syncSelectionWatch(false, true)
	defer close(app.selectionClicks)
	platform.sink()
	waitSelection(t, func() bool {
		offer, ok := app.currentSelection()
		return ok && offer.Source == safari
	})
	if err := (actions{app}).DisableSelection(application.SelectionDisableApp); err != nil {
		t.Fatal(err)
	}
	if _, ok := app.currentSelection(); ok || len(app.preferences().Selection.DisabledApps) != 1 {
		t.Fatalf("disable in app kept the offer or saved %+v", app.preferences().Selection)
	}
	platform.sink()
	waitSelection(t, func() bool { return platform.reads.Load() == 2 })
	if _, ok := app.currentSelection(); ok {
		t.Fatal("the disabled app was offered again")
	}
	platform.source = application.SelectionSource{App: "com.apple.TextEdit"}
	platform.sink()
	waitSelection(t, func() bool { _, ok := app.currentSelection(); return ok })
	if err := (actions{app}).DisableSelection(application.SelectionDisableSite); !errors.Is(err, application.ErrSelectionScope) {
		t.Fatalf("site without a host: %v", err)
	}
	if err := (actions{app}).DisableSelection(application.SelectionDisablePause); err != nil || !app.preferences().Selection.Paused(time.Now()) {
		t.Fatalf("pause %v %+v", err, app.preferences().Selection)
	}
	reads := platform.reads.Load()
	platform.sink()
	synctest.Wait()
	if platform.reads.Load() != reads {
		t.Fatal("a paused bar read the selection")
	}
}

func TestSelectionVocabularyReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.bin")
	key := bytes.Repeat([]byte{9}, 32)
	store, err := vocabulary.Open(path, key)
	if err != nil {
		t.Fatal(err)
	}
	platform := &selectionPlatform{secure: true, text: "secret"}
	app := &App{platform: platform, vocab: store, vocabPath: path}
	app.prefs.Selection.Enabled = true
	app.selectionOK = true
	app.selectionOffer = application.SelectionOffer{Text: "secret"}
	if err := (actions{app}).AddSelectionVocabulary(); domain.CodeOf(err) != domain.CodeSecureFieldBlocked {
		t.Fatalf("secure hotword: %v", err)
	}
	platform.secure = false
	app.selectionOffer.Text = "SelectionTerm"
	if err := (actions{app}).AddSelectionVocabulary(); err != nil {
		t.Fatal(err)
	}
	reopened, err := vocabulary.Open(path, key)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := reopened.List()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range entries {
		if entry.To == "SelectionTerm" && entry.Hotword {
			found = true
		}
		if entry.To == "secret" {
			t.Fatal("secure field was stored")
		}
	}
	if !found {
		t.Fatalf("reopened profile missing hotword: %+v", entries)
	}
}

func TestSelectionPlacementAndEmptySecure(t *testing.T) {
	synctest.Test(t, testSelectionPlacementAndEmptySecure)
}

func testSelectionPlacementAndEmptySecure(t *testing.T) {
	bounds := mygo.Rectangle{X: 8, Y: 16, Width: 40, Height: 12}
	if got := selectionPlacement(bounds, true, mygo.Point{X: 1, Y: 2}); got != bounds {
		t.Fatalf("bounds %+v", got)
	}
	if got := selectionPlacement(mygo.Rectangle{}, false, mygo.Point{X: 3, Y: 4}); got != (mygo.Rectangle{X: 3, Y: 4}) {
		t.Fatalf("cursor %+v", got)
	}
	popover := mygo.Rectangle{X: 100, Y: 200, Width: 400, Height: 37}
	for _, inside := range []mygo.Point{{X: 100, Y: 200}, {X: 499, Y: 236}} {
		if !selectionContains(popover, inside) {
			t.Fatalf("%+v is on the popover", inside)
		}
	}
	for _, outside := range []mygo.Point{{X: 99, Y: 210}, {X: 500, Y: 210}, {X: 120, Y: 237}} {
		if selectionContains(popover, outside) {
			t.Fatalf("%+v is not on the popover", outside)
		}
	}

	platform := &selectionPlatform{}
	app := &App{platform: platform}
	app.prefs.Selection.Enabled = true
	app.syncSelectionWatch(false, true)
	defer close(app.selectionClicks)
	platform.sink()
	waitSelection(t, func() bool { return platform.reads.Load() == 1 })
	if _, ok := app.currentSelection(); ok {
		t.Fatal("empty selection produced an offer")
	}
	platform.text, platform.secure = "secret", true
	platform.sink()
	waitSelection(t, func() bool { return platform.reads.Load() == 2 })
	if _, ok := app.currentSelection(); ok {
		t.Fatal("secure field produced an offer")
	}
}

func waitSelection(t *testing.T, ready func() bool) {
	t.Helper()
	// The read counter advances before the worker finishes publishing.
	// Wait for the worker to block on the next click before touching UI state.
	synctest.Wait()
	if !ready() {
		t.Fatal("selection read did not finish")
	}
}

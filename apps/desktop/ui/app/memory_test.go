package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	memoryfeature "arion.local/desktop/ui/features/memory"
	"arion.local/desktop/ui/pages/settings"
	"arion.local/desktop/ui/shared/config"
	"arion.local/desktop/ui/shared/copy"
	"arion.local/desktop/ui/shared/runtime"
	"github.com/egoist/mygo/ui"
)

func memoryPage(t *testing.T, locale runtime.UILanguage, section string) (*runtime.State, *recorder, runtime.Store, *ui.Tester, copy.Catalog) {
	t.Helper()
	state, actions, store := fixture()
	state.Preferences.UILanguage = locale
	page := settings.NewPage()
	page.Section = section
	tt := ui.NewTester(func(c *ui.Context) { page.Render(c, store) }, SettingsWidth, SettingsHeight)
	settle(tt)
	return state, actions, store, tt, store.Copy()
}

func called(actions *recorder, name string) bool { return slices.Contains(actions.calls, name) }

// press clicks the control with role and accessible name, scrolling the
// settings content until it is in view.
func press(t *testing.T, tt *ui.Tester, role ui.Role, name string) {
	t.Helper()
	for i := 0; i < 20; i++ {
		info, ok := tt.AccessByRole(role, name)
		if ok && info.Bounds.Y >= 0 && info.Bounds.Y+info.Bounds.H <= SettingsHeight && info.Bounds.H > 0 {
			tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
			settle(tt)
			return
		}
		tt.Scroll(SettingsWidth*0.7, SettingsHeight/2, 0, 120)
		settle(tt)
	}
	t.Fatalf("%v %q not reachable", role, name)
}

// MPT-A13: the Memory section stays closed while off, opens its groups
// when on, and writes each source switch.
func TestMemorySettingsSwitches(t *testing.T) {
	for _, locale := range []runtime.UILanguage{runtime.LanguageEnglish, runtime.LanguageChinese} {
		t.Run(string(locale), func(t *testing.T) {
			state, _, _, tt, messages := memoryPage(t, locale, settings.Memory)
			if !hasText(tt, messages.Text(copy.MemoryEnabled)) {
				t.Fatal("master switch missing")
			}
			if hasText(tt, messages.Text(copy.MemorySourcesGroup)) {
				t.Fatal("sources shown while the portal is off")
			}
			snapshot(t, tt, "settings-memory-off-"+string(locale))
			press(t, tt, ui.RoleSwitch, messages.Text(copy.MemoryEnabled))
			if !state.Preferences.Memory.Enabled || !hasText(tt, messages.Text(copy.MemorySourcesGroup)) {
				t.Fatal("turning the portal on shows no sources")
			}
			for _, s := range runtime.MemorySources {
				if s == runtime.MemorySourceClipboard {
					continue
				}
				press(t, tt, ui.RoleSwitch, memoryfeature.SourceTitle(messages, s))
				if !state.Preferences.Memory.SourceOn(s) {
					t.Fatalf("source %s not turned on", s)
				}
			}
			// Clipboard needs clipboard history first.
			reveal(t, tt, messages.Text(copy.MemoryClipboardOff))
			if state.Preferences.Memory.SourceOn(runtime.MemorySourceClipboard) {
				t.Fatal("clipboard source on without history")
			}
			snapshot(t, tt, "settings-memory-sources-"+string(locale))
		})
	}
}

// MPT-A13: agent clients show whether they were found, and a found client
// is switched on its own.
func TestMemoryAgents(t *testing.T) {
	state, _, _, tt, messages := memoryPage(t, runtime.LanguageEnglish, settings.Memory)
	state.Preferences.Memory = runtime.MemoryPreferences{Enabled: true, Sources: []runtime.MemorySource{runtime.MemorySourceAgents}}
	state.Memory.Agents = []runtime.MemoryAgentStatus{
		{Client: runtime.AgentClaudeCode, Detected: true},
		{Client: runtime.AgentCodex, Detected: true, Failure: runtime.MemoryCodeParseFailed},
	}
	settle(tt)
	press(t, tt, ui.RoleSwitch, config.MemoryNames[string(runtime.AgentClaudeCode)])
	if !state.Preferences.Memory.AgentOn(runtime.AgentClaudeCode) || state.Preferences.Memory.AgentOn(runtime.AgentCodex) {
		t.Fatalf("agents %v", state.Preferences.Memory.Agents)
	}
	if !hasText(tt, messages.Text(copy.MemoryFailParse)) {
		t.Fatal("parse failure not shown")
	}
	snapshot(t, tt, "settings-memory-agents")
	// MPT-04: a client whose session directory is absent is not listed.
	state.Memory.Agents[1].Detected = false
	settle(tt)
	if hasText(tt, config.MemoryNames[string(runtime.AgentCodex)]) || hasText(tt, messages.Text(copy.MemoryAgentMissing)) {
		t.Fatal("undetected client listed")
	}
	state.Memory.Agents[0].Detected = false
	settle(tt)
	if !hasText(tt, messages.Text(copy.MemoryAgentMissing)) {
		t.Fatal("no-client line not shown")
	}
}

// MPT-A13: screen text asks for access first, then shows the shortcut and
// each capture state.
func TestMemoryScreenCapture(t *testing.T) {
	state, actions, _, tt, messages := memoryPage(t, runtime.LanguageEnglish, settings.Memory)
	state.Preferences.Memory = runtime.MemoryPreferences{Enabled: true, Sources: []runtime.MemorySource{runtime.MemorySourceScreen}}
	settle(tt)
	reveal(t, tt, messages.Text(copy.MemoryScreenAccess))
	if err := tt.Click(messages.Text(copy.Allow)); err != nil {
		t.Fatal(err)
	}
	if !called(actions, "screen-recording") {
		t.Fatal("access not requested")
	}
	// MPT-05: capture starts only from the shortcut, never from Settings.
	state.Memory.Capture = runtime.MemoryCapture{Access: true}
	settle(tt)
	if called(actions, "memory-capture") {
		t.Fatal("capture requested from Settings")
	}
	state.Memory.Capture = runtime.MemoryCapture{Access: true, Phase: runtime.MemoryCaptureSaved, Characters: 1280}
	settle(tt)
	if !hasText(tt, messages.MemoryCaptured(1280)) {
		t.Fatal("saved capture not shown")
	}
	state.Memory.Capture = runtime.MemoryCapture{Access: true, Phase: runtime.MemoryCaptureFailed, Failure: runtime.MemoryCodeNoText}
	settle(tt)
	if !hasText(tt, messages.Text(copy.MemoryFailNoText)) {
		t.Fatal("capture failure not shown")
	}
	if !hasText(tt, messages.Text(copy.MemoryCaptureShortcut)) {
		t.Fatal("capture shortcut missing")
	}
	snapshot(t, tt, "settings-memory-screen")
}

// MPT-A13: the section shows one row for the memory gateways; it opens
// their list, and each gateway's page connects it, asking for the remote
// confirmation for a non-loopback address, or shows its state and toggles
// its sources.
func TestMemoryDestinations(t *testing.T) {
	for _, locale := range []runtime.UILanguage{runtime.LanguageEnglish, runtime.LanguageChinese} {
		t.Run(string(locale), func(t *testing.T) {
			state, actions, _, tt, messages := memoryPage(t, locale, settings.Memory)
			state.Preferences.Memory = runtime.MemoryPreferences{Enabled: true}
			state.Memory.Targets = []runtime.MemoryTarget{{
				ID: runtime.MemoryTargetNowledge, Phase: runtime.MemoryConnected, BaseURL: "http://127.0.0.1:14242",
				Healthy: true, Sources: []runtime.MemorySource{runtime.MemorySourceDictation}, Pending: 3,
			}}
			settle(tt)
			if hasText(tt, messages.Text(copy.MemoryBaseURL)) || hasText(tt, "PowerContext") {
				t.Fatal("gateways laid out on the section")
			}
			press(t, tt, ui.RoleButton, messages.Text(copy.MemoryGateways))
			if !hasText(tt, "PowerContext") || !hasText(tt, "Nowledge Mem") {
				t.Fatal("gateway list incomplete")
			}
			snapshot(t, tt, "settings-memory-gateways-"+string(locale))
			press(t, tt, ui.RoleButton, "PowerContext")
			press(t, tt, ui.RoleTextField, messages.Text(copy.MemoryBaseURL))
			tt.Type("https://memory.example.com")
			settle(tt)
			reveal(t, tt, messages.Text(copy.MemoryRemoteConfirm))
			snapshot(t, tt, "settings-memory-connect-remote-"+string(locale))
			connect := func() {
				t.Helper()
				info, ok := tt.AccessByRole(ui.RoleButton, messages.Text(copy.CloudConnect))
				if !ok {
					t.Fatal("connect button missing")
				}
				if !info.Disabled {
					press(t, tt, ui.RoleButton, messages.Text(copy.CloudConnect))
				}
			}
			connect()
			for _, call := range actions.calls {
				if strings.HasPrefix(call, "memory-connect:") {
					t.Fatal("remote address connected without confirmation")
				}
			}
			press(t, tt, ui.RoleCheckBox, messages.Text(copy.MemoryRemoteConfirm))
			connect()
			if !called(actions, "memory-connect:powercontext:https://memory.example.com:remote") {
				t.Fatalf("connect call %v", actions.calls)
			}
			press(t, tt, ui.RoleButton, messages.Text(copy.Back))
			press(t, tt, ui.RoleButton, "Nowledge Mem")
			reveal(t, tt, messages.MemoryPending(3))
			if !hasText(tt, messages.Text(copy.MemoryConnected)) {
				t.Fatal("connected state missing")
			}
			press(t, tt, ui.RoleButton, memoryfeature.SourceTitle(messages, runtime.MemorySourceScreen))
			if !called(actions, "memory-sources:nowledge:dictation,screen") {
				t.Fatalf("sources call %v", actions.calls)
			}
			state.Memory.Targets[0].Failure = runtime.MemoryCodeRejected
			state.Memory.Targets[0].Remote = true
			settle(tt)
			if !hasText(tt, messages.Text(copy.MemoryFailRejected)) || !hasText(tt, messages.Text(copy.MemoryRemote)) {
				t.Fatal("failure or remote notice missing")
			}
			snapshot(t, tt, "settings-memory-destinations-"+string(locale))
			press(t, tt, ui.RoleButton, messages.Text(copy.Back))
			press(t, tt, ui.RoleButton, messages.Text(copy.Back))
			if !hasText(tt, messages.Text(copy.MemorySourcesGroup)) {
				t.Fatal("back does not return to the section")
			}
			reveal(t, tt, "Nowledge Mem")
			snapshot(t, tt, "settings-memory-summary-"+string(locale))
		})
	}
}

// MPT-A13: cloud processing needs a cloud model; the per-source cloud
// switches, the endpoint and MCP show their details.
func TestMemoryProcessing(t *testing.T) {
	state, actions, _, tt, messages := memoryPage(t, runtime.LanguageEnglish, settings.Memory)
	state.Preferences.Memory = runtime.MemoryPreferences{Enabled: true, Sources: []runtime.MemorySource{runtime.MemorySourceAgents}}
	settle(tt)
	reveal(t, tt, messages.Text(copy.MemoryCloudNeedsModel))
	state.Cloud.Phase = runtime.CloudConnected
	state.Preferences.Memory.Engine = runtime.MemoryEngineCloud
	state.Preferences.Memory.Endpoint = true
	state.Preferences.Memory.MCP = true
	state.Memory.Endpoint = runtime.MemoryEndpoint{Running: true, URL: "http://127.0.0.1:43123/v1", KeyHint: "a1b2"}
	state.Memory.MCP = runtime.MemoryMCP{Command: "/Applications/Arion.app/Contents/MacOS/arion mcp"}
	settle(tt)
	reveal(t, tt, messages.Text(copy.MemoryCloudSources))
	if hasText(tt, messages.Text(copy.MemoryCloudNeedsModel)) {
		t.Fatal("cloud hint shown while connected")
	}
	reveal(t, tt, "http://127.0.0.1:43123/v1")
	if !hasText(tt, "••••a1b2") {
		t.Fatal("key hint missing")
	}
	if err := tt.Click(messages.Text(copy.MemoryRegenerateKey)); err != nil {
		t.Fatal(err)
	}
	if !called(actions, "memory-endpoint-regenerate") {
		t.Fatal("regenerate not requested")
	}
	reveal(t, tt, state.Memory.MCP.Command)
	snapshot(t, tt, "settings-memory-processing")
}

// MPT-A13: Delete all asks first and offers the destinations only when one
// is connected.
func TestMemoryDeleteAll(t *testing.T) {
	state, actions, _, tt, messages := memoryPage(t, runtime.LanguageEnglish, settings.Memory)
	state.Preferences.Memory = runtime.MemoryPreferences{Enabled: true}
	state.Memory.Store.Records = 42
	settle(tt)
	reveal(t, tt, messages.Text(copy.MemoryDeleteAll))
	if err := tt.Click(messages.Text(copy.MemoryDeleteAll)); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !hasText(tt, messages.Text(copy.MemoryDeleteConfirm)) || hasText(tt, messages.Text(copy.MemoryDeleteEverywhere)) {
		t.Fatal("confirmation wrong without destinations")
	}
	snapshot(t, tt, "settings-memory-delete")
	if err := tt.Click(messages.Text(copy.MemoryDeleteLocal)); err != nil {
		t.Fatal(err)
	}
	if !called(actions, "memory-delete") {
		t.Fatal("delete not requested")
	}
}

// MPT-A13: the vocabulary shows memory suggestions above the list; Add
// and Dismiss call their actions and a failed Add says why.
func TestMemorySuggestions(t *testing.T) {
	for _, locale := range []runtime.UILanguage{runtime.LanguageEnglish, runtime.LanguageChinese} {
		t.Run(string(locale), func(t *testing.T) {
			state, actions, _, tt, messages := memoryPage(t, locale, settings.Vocabulary)
			if hasText(tt, messages.Text(copy.MemorySuggestionsTitle)) {
				t.Fatal("empty suggestions card shown")
			}
			state.Memory.Suggestions = []runtime.MemorySuggestion{
				{ID: "s1", Term: "PowerContext", Sources: []runtime.MemorySource{runtime.MemorySourceAgents, runtime.MemorySourceScreen}, Count: 7},
				{ID: "s2", Term: "magpie", Sources: []runtime.MemorySource{runtime.MemorySourceDictation}, Count: 3},
			}
			settle(tt)
			if !hasText(tt, "PowerContext") || !hasText(tt, messages.MemorySeen(7)) {
				t.Fatal("suggestion missing")
			}
			snapshot(t, tt, "settings-vocabulary-suggestions-"+string(locale))
			row, _ := tt.Find("magpie")
			add, _ := tt.Find(messages.Text(copy.Add))
			tt.ClickAt(add.X+add.W/2, row.Y+row.H/2+8)
			settle(tt)
			if !called(actions, "memory-accept:s2") {
				t.Fatalf("accept %v", actions.calls)
			}
			actions.vocabError = runtime.ErrVocabularyInvalid
			first, _ := tt.Find("PowerContext")
			tt.ClickAt(add.X+add.W/2, first.Y+first.H/2+8)
			settle(tt)
			if !hasText(tt, messages.Text(copy.VocabTermInvalid)) {
				t.Fatal("failed add not explained")
			}
			actions.vocabError = nil
			if err := tt.Click(messages.Text(copy.MemoryDismiss)); err != nil {
				t.Fatal(err)
			}
			if !called(actions, "memory-dismiss:s1") {
				t.Fatalf("dismiss %v", actions.calls)
			}
		})
	}
}

// Every failure code the services report has its own sentence.
func TestMemoryFailureCodesHaveCopy(t *testing.T) {
	seen := map[copy.Key]string{}
	for _, code := range runtime.MemoryCodes {
		key := memoryfeature.Failure(code)
		if code != runtime.MemoryCodeStoreIO && key == copy.MemoryFailStoreIO {
			t.Fatalf("%s falls back", code)
		}
		if other, ok := seen[key]; ok && code != runtime.MemoryCodePermission && other != runtime.MemoryCodePermission {
			t.Fatalf("%s and %s share a sentence", code, other)
		}
		seen[key] = code
	}
}

// MPT-15: Save to memory shows on the bar only while the selection source
// is on, and a failure explains itself.
func TestSelectionSaveToMemory(t *testing.T) {
	state, actions, store := fixture()
	offerFor(state, "claude")
	messages := store.Copy()
	h := newSelectionHarness(t, store)
	if hasText(h.bar, messages.Text(copy.SelectionSaveMemory)) {
		t.Fatal("Save to memory shown while the source is off")
	}
	state.Preferences.Memory = runtime.MemoryPreferences{Enabled: true, Sources: []runtime.MemorySource{runtime.MemorySourceSelection}}
	h = newSelectionHarness(t, store)
	snapshot(t, h.bar, "selection-save-memory")
	h.click(messages.Text(copy.SelectionSaveMemory))
	if !called(actions, "memory-save-selection") {
		t.Fatal("save not requested")
	}
	actions.selectionError = errors.New("store")
	h.click(messages.Text(copy.SelectionSaveMemory))
	expect(t, h.popup, true, messages.Text(copy.SelectionMemoryFailed))
}

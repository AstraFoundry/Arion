// Package memory is Settings › Memory: the memory portal's switch, its
// sources, the destinations it sends to, where its processing runs and the
// data it keeps (spec 012, MPT-17), plus the vocabulary suggestions memory
// makes (MPT-12). Views only read runtime.State.Memory and call
// runtime.Actions.
package memory

import (
	"slices"

	"arion.local/desktop/ui/shared/copy"
	"arion.local/desktop/ui/shared/kit"
	"arion.local/desktop/ui/shared/runtime"
	"arion.local/desktop/ui/shared/theme"
	"github.com/egoist/mygo/ui"
)

// Nav holds the section's pages and drafts: the memory gateways list, the
// gateway whose page is open with its connect fields, and the delete
// confirmation. The page owns it across frames.
type Nav struct {
	// Gateways shows the list of memory gateways in place of the section.
	Gateways bool
	// Target is the gateway whose page is open, under the list.
	Target  string
	BaseURL string
	Key     string
	Remote  bool
	// Confirming shows the delete confirmation.
	Confirming bool
	// submitted is the gateway whose connect request is in flight from
	// this page, so its failure shows on the form.
	submitted string
}

// Sub reports whether a page under the section is open.
func (n *Nav) Sub() bool { return n.Gateways || n.Target != "" }

// Back leaves a gateway's page for the list, or the list for the section;
// false when there is nothing to leave.
func (n *Nav) Back() bool {
	switch {
	case n.Target != "":
		n.Target, n.BaseURL, n.Key, n.Remote, n.submitted = "", "", "", false, ""
	case n.Gateways:
		n.Gateways = false
	default:
		return false
	}
	return true
}

// Title names the open page under the section.
func Title(store runtime.Store, nav *Nav) string {
	if nav.Target != "" {
		return Name(nav.Target)
	}
	return store.Copy().Text(copy.MemoryGateways)
}

// Settings draws the section, or the gateway page nav has open. shortcut
// draws the screen-text shortcut recorder, which the page composes from the
// shortcut feature.
func Settings(c *ui.Context, store runtime.Store, tokens theme.Tokens, nav *Nav, shortcut func()) {
	messages := store.Copy()
	prefs := store.State.Preferences.Memory
	if !prefs.Enabled && nav.Sub() {
		*nav = Nav{}
	}
	switch {
	case nav.Target != "":
		gateway(c, store, tokens, nav)
		return
	case nav.Gateways:
		gateways(c, store, tokens, nav)
		return
	}
	kit.Card(c, tokens).Children(func() {
		kit.TipRow(c, tokens, messages.Text(copy.MemoryEnabled), messages.Text(copy.MemoryEnabledTip), func() {
			on := prefs.Enabled
			if ui.Switch(c.Key("memory-enabled"), &on).Label(messages.Text(copy.MemoryEnabled)).Changed() {
				store.Actions.UpdatePreferences(func(p *runtime.Preferences) { p.Memory.Enabled = on })
			}
		})
		storeFailure(c, store, tokens)
	})
	kit.Disclosure(c.Key("memory-details"), prefs.Enabled, func() {
		ui.Column(c).Gap(theme.GapGroup).Children(func() {
			kit.Group(c, tokens, messages.Text(copy.MemorySourcesGroup), func() { sources(c, store, tokens, shortcut) })
			kit.Card(c, tokens).Children(func() {
				if summary(c, store, tokens) {
					nav.Gateways = true
				}
			})
			kit.Group(c, tokens, messages.Text(copy.MemoryProcessingGroup), func() { processing(c, store, tokens) })
			kit.Group(c, tokens, messages.Text(copy.MemoryDataGroup), func() { data(c, store, tokens, nav) })
		})
	})
}

// sourceKeys are each source's title and tooltip.
var sourceKeys = map[runtime.MemorySource][2]copy.Key{
	runtime.MemorySourceDictation: {copy.MemorySourceDictation, copy.MemorySourceDictationTip},
	runtime.MemorySourceSelection: {copy.MemorySourceSelection, copy.MemorySourceSelectionTip},
	runtime.MemorySourceClipboard: {copy.MemorySourceClipboard, copy.MemorySourceClipboardTip},
	runtime.MemorySourceAgents:    {copy.MemorySourceAgents, copy.MemorySourceAgentsTip},
	runtime.MemorySourceScreen:    {copy.MemorySourceScreen, copy.MemorySourceScreenTip},
}

// SourceTitle names a source.
func SourceTitle(messages copy.Catalog, s runtime.MemorySource) string {
	return messages.Text(sourceKeys[s][0])
}

// sources is one row per source; agents nest their clients and the
// screen nests its shortcut and the last capture.
func sources(c *ui.Context, store runtime.Store, tokens theme.Tokens, shortcut func()) {
	prefs := store.State.Preferences.Memory
	kit.Card(c, tokens).Children(func() {
		for i, s := range runtime.MemorySources {
			if i > 0 {
				kit.Divider(c, tokens)
			}
			on := slices.Contains(prefs.Sources, s)
			blocked := s == runtime.MemorySourceClipboard && !store.State.Preferences.Clipboard.Enabled
			sourceRow(c, store, tokens, s, on, blocked)
			switch s {
			case runtime.MemorySourceAgents:
				kit.Disclosure(c.Key("memory-agents"), on, func() { agents(c, store, tokens) })
			case runtime.MemorySourceScreen:
				kit.Disclosure(c.Key("memory-screen"), on, func() { screen(c, store, tokens, shortcut) })
			}
		}
	})
}

func sourceRow(c *ui.Context, store runtime.Store, tokens theme.Tokens, s runtime.MemorySource, on, blocked bool) {
	messages := store.Copy()
	keys := sourceKeys[s]
	status := store.State.Memory.Source(s)
	kit.RowFrame(ui.Row(c.Key("source-" + string(s)))).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			kit.TipTitle(c, tokens, messages.Text(keys[0]), messages.Text(keys[1]))
			switch {
			case blocked:
				ui.Text(c, messages.Text(copy.MemoryClipboardOff)).FontSize(theme.Caption).TextColor(tokens.Muted)
			case status.Failure != "":
				failureLine(c, tokens, messages, status.Failure)
			case on && status.Records > 0:
				ui.Text(c, messages.MemoryRecords(status.Records)).FontSize(theme.Caption).TextColor(tokens.Muted)
			}
		})
		value := on && !blocked
		toggle := ui.Switch(c.Key("switch"), &value).Label(messages.Text(keys[0])).Disabled(blocked)
		if toggle.Changed() {
			store.Actions.UpdatePreferences(func(p *runtime.Preferences) {
				p.Memory.Sources = toggled(p.Memory.Sources, s, value, runtime.MemorySources)
			})
		}
	})
}

// agents lists the clients whose session directory exists on this device
// (MPT-04). With none found it says so in one line.
func agents(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	messages := store.Copy()
	prefs := store.State.Preferences.Memory
	detected := 0
	for _, client := range runtime.AgentClients {
		status := store.State.Memory.Agent(client)
		if !status.Detected {
			continue
		}
		detected++
		on := slices.Contains(prefs.Agents, client)
		kit.RowFrame(ui.Row(c.Key("agent-"+string(client)))).Padding(10, 16, 10, 32).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
				ui.Text(c, Name(string(client))).FontSize(theme.Body)
				switch {
				case status.Failure != "":
					failureLine(c, tokens, messages, status.Failure)
				case on && status.Records > 0:
					ui.Text(c, messages.MemoryRecords(status.Records)).FontSize(theme.Caption).TextColor(tokens.Muted)
				}
			})
			if ui.Switch(c.Key("switch"), &on).Label(Name(string(client))).Changed() {
				store.Actions.UpdatePreferences(func(p *runtime.Preferences) {
					p.Memory.Agents = toggled(p.Memory.Agents, client, on, runtime.AgentClients)
				})
			}
		})
	}
	if detected == 0 {
		kit.RowFrame(ui.Row(c.Key("agents-none"))).Padding(10, 16, 10, 32).Children(func() {
			ui.Text(c, messages.Text(copy.MemoryAgentMissing)).FontSize(theme.Caption).TextColor(tokens.Muted)
		})
	}
}

// screen holds the capture shortcut and the last capture's state. Capture
// starts only from the shortcut: with Settings in front there is no other
// window to capture (MPT-05).
func screen(c *ui.Context, store runtime.Store, tokens theme.Tokens, shortcut func()) {
	messages := store.Copy()
	capture := store.State.Memory.Capture
	ui.Column(c).Padding(0, 0, 0, 16).Children(func() { shortcut() })
	kit.RowFrame(ui.Row(c.Key("capture"))).Padding(10, 16, 10, 32).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).Shrink(1).Children(func() {
			switch {
			case !capture.Access:
				kit.Notice(c, tokens, tokens.Warning, messages.Text(copy.MemoryScreenAccess), func() {
					if kit.Button(c.Key("access"), tokens, kit.Outline, messages.Text(copy.Allow), true).Clicked() {
						store.Actions.RequestScreenRecording()
					}
				}).Grow(1)
			case capture.Phase == runtime.MemoryCaptureCapturing:
				ui.Text(c, messages.Text(copy.MemoryCapturing)).FontSize(theme.Caption).TextColor(tokens.Muted)
			case capture.Phase == runtime.MemoryCaptureSaved:
				kit.Status(c, tokens, iconSaved, tokens.Success, messages.MemoryCaptured(capture.Characters))
			case capture.Phase == runtime.MemoryCaptureFailed:
				failureLine(c, tokens, messages, capture.Failure)
			}
		})
	})
}

// toggled adds or removes v, keeping the known order.
func toggled[T comparable](list []T, v T, on bool, order []T) []T {
	var out []T
	for _, x := range order {
		if (x == v && on) || (x != v && slices.Contains(list, x)) {
			out = append(out, x)
		}
	}
	return out
}

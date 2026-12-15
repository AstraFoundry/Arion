package memory

import (
	"slices"

	"arion.local/desktop/ui/shared/copy"
	"arion.local/desktop/ui/shared/icons"
	"arion.local/desktop/ui/shared/kit"
	"arion.local/desktop/ui/shared/runtime"
	"arion.local/desktop/ui/shared/theme"
	"arion.local/desktop/ui/shared/typography"
	"github.com/egoist/mygo/ui"
)

// processing chooses where portal tasks run and which sources the cloud
// may see, and holds scene hotwords, the model endpoint and MCP.
func processing(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	messages := store.Copy()
	prefs := store.State.Preferences.Memory
	cloudReady := store.State.Cloud.Phase == runtime.CloudConnected
	kit.Card(c, tokens).Children(func() {
		selected := 0
		if prefs.Engine == runtime.MemoryEngineCloud {
			selected = 1
		}
		kit.TipRow(c, tokens, messages.Text(copy.MemoryEngine), messages.Text(copy.MemoryEngineTip), func() {
			seg := ui.Segmented(c.Key("memory-engine"), &selected, messages.Text(copy.PolishEngineLocal), messages.Text(copy.PolishEngineCloud)).
				Label(messages.Text(copy.MemoryEngine))
			if !cloudReady && selected == 0 {
				seg.Disabled(true)
			}
			if seg.Changed() {
				engine := runtime.MemoryEngineLocal
				if selected == 1 {
					engine = runtime.MemoryEngineCloud
				}
				store.Actions.UpdatePreferences(func(p *runtime.Preferences) { p.Memory.Engine = engine })
			}
		})
		if !cloudReady {
			ui.Column(c).Padding(0, 16, 10, 16).Children(func() {
				ui.Text(c, messages.Text(copy.MemoryCloudNeedsModel)).FontSize(theme.Caption).TextColor(tokens.Muted)
			})
		}
		kit.Disclosure(c.Key("memory-cloud"), prefs.Engine == runtime.MemoryEngineCloud, func() {
			kit.Divider(c, tokens)
			ui.Column(c).Padding(10, 16, 0, 16).Children(func() {
				kit.SectionTitle(c, tokens, messages.Text(copy.MemoryCloudSources)).Margin(0)
			})
			for _, s := range runtime.MemorySources {
				if !slices.Contains(prefs.Sources, s) {
					continue
				}
				on := slices.Contains(prefs.CloudSources, s)
				kit.Row(c.Key("cloud-"+string(s)), tokens, SourceTitle(messages, s), "", func() {
					if ui.Switch(c.Key("switch"), &on).Label(SourceTitle(messages, s)).Changed() {
						store.Actions.UpdatePreferences(func(p *runtime.Preferences) {
							p.Memory.CloudSources = toggled(p.Memory.CloudSources, s, on, runtime.MemorySources)
						})
					}
				})
			}
		})
		kit.Divider(c, tokens)
		switchRow(c, store, tokens, "scene", copy.MemorySceneHotwords, copy.MemorySceneHotwordsTip, prefs.SceneHotwords,
			func(p *runtime.MemoryPreferences, on bool) { p.SceneHotwords = on })
		kit.Divider(c, tokens)
		switchRow(c, store, tokens, "endpoint", copy.MemoryEndpoint, copy.MemoryEndpointTip, prefs.Endpoint,
			func(p *runtime.MemoryPreferences, on bool) { p.Endpoint = on })
		kit.Disclosure(c.Key("memory-endpoint"), prefs.Endpoint, func() { endpoint(c, store, tokens) })
		kit.Divider(c, tokens)
		switchRow(c, store, tokens, "mcp", copy.MemoryMCP, copy.MemoryMCPTip, prefs.MCP,
			func(p *runtime.MemoryPreferences, on bool) { p.MCP = on })
		kit.Disclosure(c.Key("memory-mcp"), prefs.MCP, func() { mcp(c, store, tokens) })
	})
}

func switchRow(c *ui.Context, store runtime.Store, tokens theme.Tokens, key string, title, tip copy.Key, value bool, set func(*runtime.MemoryPreferences, bool)) {
	messages := store.Copy()
	on := value
	kit.TipRow(c.Key("row-"+key), tokens, messages.Text(title), messages.Text(tip), func() {
		if ui.Switch(c.Key("switch"), &on).Label(messages.Text(title)).Changed() {
			store.Actions.UpdatePreferences(func(p *runtime.Preferences) { set(&p.Memory, on) })
		}
	})
}

// endpoint shows the local address and the key's hint with copy and
// regenerate; the key itself never reaches the view.
func endpoint(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	messages := store.Copy()
	e := store.State.Memory.Endpoint
	ui.Column(c).Padding(0, 16, 12, 32).Gap(8).Children(func() {
		if e.Failure != "" {
			failureLine(c, tokens, messages, e.Failure)
			return
		}
		if !e.Running {
			return
		}
		value(c, tokens, messages.Text(copy.MemoryBaseURL), e.URL)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			value(c, tokens, messages.Text(copy.MemoryEndpointKey), "••••"+e.KeyHint).Grow(1)
			if kit.IconButton(c.Key("copy-key"), tokens, icons.Copy, messages.Text(copy.Copy)).Clicked() {
				store.Actions.CopyMemoryEndpointKey()
			}
			if kit.Button(c.Key("regenerate"), tokens, kit.Ghost, messages.Text(copy.MemoryRegenerateKey), true).Clicked() {
				store.Actions.RegenerateMemoryEndpointKey()
			}
		})
	})
}

// mcp shows the command an agent client runs to start the server.
func mcp(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	messages := store.Copy()
	m := store.State.Memory.MCP
	ui.Column(c).Padding(0, 16, 12, 32).Gap(8).Children(func() {
		if m.Failure != "" {
			failureLine(c, tokens, messages, m.Failure)
			return
		}
		if m.Command == "" {
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			value(c, tokens, messages.Text(copy.MemoryMCPCommand), m.Command).Grow(1)
			if kit.IconButton(c.Key("copy-command"), tokens, icons.Copy, messages.Text(copy.Copy)).Clicked() {
				store.Actions.CopyText(m.Command)
			}
		})
	})
}

// value is a caption label over selectable monospace text.
func value(c *ui.Context, tokens theme.Tokens, label, text string) ui.Element {
	return ui.Column(c).Gap(2).Shrink(1).Children(func() {
		ui.Text(c, label).FontSize(theme.Caption).TextColor(tokens.Muted)
		ui.Text(c, text).FontSize(theme.Caption).Font(typography.Mono).Selectable().SingleLine()
	})
}

// Package polish lets the user turn on polishing, choose whether it runs on
// this device or in the cloud, and shows the local model's one-time
// download and readiness. The cloud connection is features/cloud.
package polish

import (
	"arion.local/desktop/ui/entities/model"
	"arion.local/desktop/ui/shared/copy"
	"arion.local/desktop/ui/shared/kit"
	"arion.local/desktop/ui/shared/runtime"
	"arion.local/desktop/ui/shared/theme"
	"github.com/egoist/mygo/ui"
)

// Row is the switch row; the switch is disabled while the chosen engine
// cannot run here. The local model's status follows it.
func Row(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	messages := store.Copy()
	// Where the local runtime is not shipped, local polishing cannot be on,
	// whatever an earlier profile saved.
	on := runtime.PolishOn(store.State)
	cloud := store.State.Preferences.PolishEngine == runtime.PolishCloud
	detail := copy.PolishDetail
	if cloud {
		detail = copy.PolishCloudDetail
	}
	kit.TipRow(c, tokens, messages.Text(copy.PolishLabel), messages.Text(detail), func() {
		toggle := ui.Switch(c.Key("polish"), &on).Label(messages.Text(copy.PolishLabel))
		if !runtime.PolishAvailable(store.State) {
			toggle.Disabled(true)
		}
		if toggle.Changed() {
			store.Actions.UpdatePreferences(func(prefs *runtime.Preferences) { prefs.Polish = on })
		}
	})
	if !cloud {
		Status(c, store, tokens)
	}
}

// Engine chooses where polishing runs. It shows while polishing is off
// too: choosing the cloud is what makes polishing available where the
// local runtime is not shipped.
func Engine(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	messages := store.Copy()
	selected := 0
	if store.State.Preferences.PolishEngine == runtime.PolishCloud {
		selected = 1
	}
	kit.Divider(c, tokens)
	kit.TipRow(c, tokens, messages.Text(copy.PolishEngineLabel), "", func() {
		if ui.Segmented(c.Key("polish-engine"), &selected, messages.Text(copy.PolishEngineLocal), messages.Text(copy.PolishEngineCloud)).
			Label(messages.Text(copy.PolishEngineLabel)).Changed() {
			engine := runtime.PolishLocal
			if selected == 1 {
				engine = runtime.PolishCloud
			}
			store.Actions.UpdatePreferences(func(prefs *runtime.Preferences) { prefs.PolishEngine = engine })
		}
	})
}

// Punctuation chooses how polished text is punctuated, the first row of
// the Formatting card, which shows only while polishing runs. The label
// stays on the left and the mode menu on the right, at the select's natural
// width. English lists three modes. Spaces remains a saved preference and a
// Simplified Chinese option; the English menu does not show it and does not
// replace a saved spaces value.
func Punctuation(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	messages := store.Copy()
	modes := []runtime.Punctuation{runtime.PunctuationSmart, runtime.PunctuationFull, runtime.PunctuationOmit}
	keys := []copy.Key{copy.PunctuationSmart, copy.PunctuationFull, copy.PunctuationOmit}
	if store.State.Preferences.UILanguage == runtime.LanguageChinese {
		modes = append(modes, runtime.PunctuationSpaces)
		keys = append(keys, copy.PunctuationSpaces)
	}
	labels := make([]string, len(modes))
	selected := ""
	for i, mode := range modes {
		labels[i] = messages.Text(keys[i])
		if store.State.Preferences.Punctuation == mode {
			selected = labels[i]
		}
	}
	kit.TipRow(c, tokens, messages.Text(copy.PunctuationLabel), "", func() {
		if ui.Select(c.Key("punctuation"), &selected, labels).Label(messages.Text(copy.PunctuationLabel)).Changed() && selected != "" {
			for i, label := range labels {
				if label == selected {
					mode := modes[i]
					store.Actions.UpdatePreferences(func(p *runtime.Preferences) { p.Punctuation = mode })
				}
			}
		}
	})
}

// MatchApp is the switch row letting polishing follow the focused app,
// field and web site. It is shown only while polishing is on.
func MatchApp(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	if !runtime.PolishOn(store.State) {
		return
	}
	messages := store.Copy()
	on := store.State.Preferences.MatchApp
	kit.TipRow(c, tokens, messages.Text(copy.MatchAppLabel), messages.Text(copy.MatchAppDetail), func() {
		if ui.Switch(c.Key("match-app"), &on).Label(messages.Text(copy.MatchAppLabel)).Changed() {
			store.Actions.UpdatePreferences(func(prefs *runtime.Preferences) { prefs.MatchApp = on })
		}
	})
}

// ContextShown reports whether the selected polishing engine is on.
func ContextShown(store runtime.Store) bool {
	return runtime.PolishOn(store.State)
}

// Context is the card of switches for the context polishing may read,
// each explained in its tooltip. Visible window text uses Accessibility.
func Context(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	if !ContextShown(store) {
		return
	}
	messages := store.Copy()
	prefs := store.State.Preferences
	kit.Card(c, tokens).Children(func() {
		row := func(key string, label, detail copy.Key, value bool, set func(*runtime.Preferences, bool), extra func()) {
			on := value
			if key != "context-cursor" {
				kit.Divider(c, tokens)
			}
			kit.TipRow(c, tokens, messages.Text(label), messages.Text(detail), func() {
				if ui.Switch(c.Key(key), &on).Label(messages.Text(label)).Changed() {
					store.Actions.UpdatePreferences(func(p *runtime.Preferences) { set(p, on) })
				}
			})
			if extra != nil {
				extra()
			}
		}
		row("context-cursor", copy.ContextCursorLabel, copy.ContextCursorDetail, prefs.ContextCursor,
			func(p *runtime.Preferences, on bool) { p.ContextCursor = on }, nil)
		row("context-screen", copy.ContextScreenLabel, copy.ContextScreenDetail, prefs.ContextScreen,
			func(p *runtime.Preferences, on bool) { p.ContextScreen = on }, func() {
				if !prefs.ContextScreen || store.State.Permissions.Accessibility == runtime.ConsentGranted {
					return
				}
				kit.Notice(c.Key("screen-permission"), tokens, tokens.Warning, messages.Text(copy.ContextScreenPermission), func() {
					if kit.Button(c, tokens, kit.Outline, messages.Text(copy.Allow), true).Clicked() {
						store.Actions.RequestAccessibility()
					}
				}).Padding(0, 16, 12, 16)
			})
		row("context-history", copy.ContextHistoryLabel, copy.ContextHistoryDetail, prefs.ContextHistory,
			func(p *runtime.Preferences, on bool) { p.ContextHistory = on }, nil)
	})
}

// Summary is the polish setting in words: off, this device, or the cloud
// with its model.
func Summary(store runtime.Store) string {
	messages := store.Copy()
	prefs := store.State.Preferences
	switch {
	case !runtime.PolishOn(store.State):
		return messages.Text(copy.PolishOff)
	case prefs.PolishEngine == runtime.PolishCloud && prefs.CloudModel != "":
		return messages.Text(copy.PolishEngineCloud) + " · " + prefs.CloudModel
	case prefs.PolishEngine == runtime.PolishCloud:
		return messages.Text(copy.PolishEngineCloud)
	}
	return messages.Text(copy.PolishEngineLocal)
}

// Status shows the explicit download offer, progress, or a failure with
// retry. A ready model shows nothing: the switch and the chosen engine
// already say polishing runs on this device.
func Status(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	status(c, store, tokens, true)
}

func status(c *ui.Context, store runtime.Store, tokens theme.Tokens, showControls bool) {
	body := statusBody(c, store, tokens, showControls)
	if body == nil {
		return
	}
	ui.Column(c).Padding(0, 16, 12, 16).Gap(8).Children(body)
}

// statusBody is the status for the model's state, or nil when it has
// nothing to say.
func statusBody(c *ui.Context, store runtime.Store, tokens theme.Tokens, showControls bool) func() {
	messages := store.Copy()
	p := store.State.Polish
	on := store.State.Preferences.Polish
	switch {
	case p.State == runtime.PolishUnsupported:
		return func() {
			ui.Text(c, messages.Text(copy.PolishUnsupported)).FontSize(theme.Caption).TextColor(tokens.Muted)
		}
	case p.State == runtime.PolishFailed:
		return func() {
			kit.Notice(c.Key("failed"), tokens, tokens.Danger, messages.Text(model.FailureKey(p.Failure)), func() {
				if kit.Button(c, tokens, kit.Outline, messages.Text(copy.Retry), true).Clicked() {
					store.Actions.RetryPolish()
				}
			})
		}
	case p.State == runtime.PolishProvisioning || p.State == runtime.PolishLoading:
		return func() {
			label := messages.Text(model.PolishPhaseLabel(p))
			ui.Progress(c.Key("bar"), model.PolishFraction(p)).Label(label)
			ui.Row(c).Children(func() {
				ui.Text(c, label).FontSize(theme.Caption).TextColor(tokens.Muted).ContentTransition(ui.ContentTransition{})
				ui.Spacer(c)
				if p.State == runtime.PolishProvisioning && p.Phase == runtime.PhaseDownloading {
					ui.Text(c, messages.Progress(p.Done, p.Total)).FontSize(theme.Caption).TextColor(tokens.Muted).FontFeatures("tnum")
				}
			})
			if p.State == runtime.PolishProvisioning && showControls {
				cancelDownload(c.Key("cancel-download"), store, tokens, kit.Ghost)
			}
		}
	case p.State == runtime.PolishReady:
		return nil
	case on && !p.Installed:
		return func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if showControls {
					ui.Text(c, messages.DownloadSize(p.SizeBytes)).FontSize(theme.Caption).TextColor(tokens.Muted).Grow(1)
				}
				if kit.Button(c.Key("download"), tokens, kit.Outline, messages.Text(copy.PolishDownload), true).Clicked() {
					store.Actions.DownloadPolish()
				}
			})
		}
	case !p.Installed && showControls:
		return func() {
			ui.Text(c, messages.DownloadSize(p.SizeBytes)).FontSize(theme.Caption).TextColor(tokens.Muted)
		}
	}
	return nil
}

func cancelDownload(c *ui.Context, store runtime.Store, tokens theme.Tokens, variant kit.Variant) ui.Element {
	return kit.Button(c, tokens, variant, store.Copy().Text(copy.PolishCancelDownload), true).OnClick(func() {
		if store.State.Preferences.PolishEngine == runtime.PolishCloud {
			store.Actions.CancelPolishDownload()
			return
		}
		store.Actions.UpdatePreferences(func(prefs *runtime.Preferences) { prefs.Polish = false })
	})
}

// Fallback offers the same explicit local download without changing engines.
func Fallback(c *ui.Context, store runtime.Store, tokens theme.Tokens) {
	p := store.State.Polish
	if !store.State.Preferences.Polish || p.State == runtime.PolishUnsupported {
		return
	}
	messages := store.Copy()
	kit.Card(c.Key("cloud-fallback"), tokens).Children(func() {
		detail := ""
		if p.Installed && (p.State == runtime.PolishOff || p.State == runtime.PolishReady) {
			detail = messages.Text(copy.CloudFallbackReady)
		}
		kit.Row(c, tokens, messages.Text(copy.CloudFallback), detail, func() {})
		Status(c, store, tokens)
	})
}

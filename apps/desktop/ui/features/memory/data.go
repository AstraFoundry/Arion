package memory

import (
	"arion.local/desktop/ui/shared/copy"
	"arion.local/desktop/ui/shared/kit"
	"arion.local/desktop/ui/shared/runtime"
	"arion.local/desktop/ui/shared/theme"
	"github.com/egoist/mygo/ui"
)

// retentionDays are the offered retention periods.
var retentionDays = []int{7, runtime.DefaultMemoryRetentionDays, 90, runtime.MaxMemoryRetentionDays}

// data shows what is kept here, how long, and Delete all with its
// confirmation.
func data(c *ui.Context, store runtime.Store, tokens theme.Tokens, nav *Nav) {
	messages := store.Copy()
	prefs := store.State.Preferences.Memory
	st := store.State.Memory.Store
	kit.Card(c, tokens).Children(func() {
		kit.Row(c.Key("records"), tokens, messages.Text(copy.MemoryRecords), "", func() {
			ui.Text(c, messages.Count(st.Records)).FontSize(theme.Body).TextColor(tokens.Muted)
		})
		kit.Divider(c, tokens)
		days := prefs.Retention()
		kit.Row(c.Key("retention"), tokens, messages.Text(copy.MemoryRetention), "", func() {
			if kit.Select(c.Key("days"), &days, options(days, retentionDays), messages.MemoryDays, nil).
				Label(messages.Text(copy.MemoryRetention)).Changed() {
				store.Actions.UpdatePreferences(func(p *runtime.Preferences) { p.Memory.RetentionDays = days })
			}
		})
		kit.Divider(c, tokens)
		if !nav.Confirming {
			kit.RowFrame(ui.Row(c.Key("delete"))).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				label := copy.MemoryDeleteAll
				if st.Deleting {
					label = copy.MemoryDeleting
				}
				if kit.Button(c.Key("delete-all"), tokens, kit.Outline, messages.Text(label), !st.Deleting && st.Records > 0).Clicked() {
					nav.Confirming = true
				}
			})
			return
		}
		ui.Column(c.Key("confirm")).Padding(12, 16).Gap(10).Children(func() {
			kit.Notice(c, tokens, tokens.Warning, messages.Text(copy.MemoryDeleteConfirm), nil)
			ui.Row(c).Gap(8).Justify(ui.End).Wrap().Children(func() {
				if kit.Button(c.Key("cancel"), tokens, kit.Ghost, messages.Text(copy.MemoryCancel), true).Clicked() {
					nav.Confirming = false
				}
				if connected(store.State.Memory) &&
					kit.Button(c.Key("everywhere"), tokens, kit.Outline, messages.Text(copy.MemoryDeleteEverywhere), true).Clicked() {
					nav.Confirming = false
					store.Actions.DeleteMemory(true)
				}
				if kit.Button(c.Key("local"), tokens, kit.Primary, messages.Text(copy.MemoryDeleteLocal), true).Clicked() {
					nav.Confirming = false
					store.Actions.DeleteMemory(false)
				}
			})
		})
	})
}

func connected(m runtime.Memory) bool {
	for _, t := range m.Targets {
		if t.Phase == runtime.MemoryConnected {
			return true
		}
	}
	return false
}

// options keeps a saved value that is not offered, in order.
func options(current int, offered []int) []int {
	out := append([]int(nil), offered...)
	for i, v := range out {
		if v == current {
			return out
		}
		if v > current {
			return append(out[:i], append([]int{current}, out[i:]...)...)
		}
	}
	return append(out, current)
}

package memory

import (
	"slices"
	"strings"

	"arion.local/desktop/ui/shared/assets"
	"arion.local/desktop/ui/shared/config"
	"arion.local/desktop/ui/shared/copy"
	"arion.local/desktop/ui/shared/icons"
	"arion.local/desktop/ui/shared/kit"
	"arion.local/desktop/ui/shared/runtime"
	"arion.local/desktop/ui/shared/theme"
	"github.com/egoist/mygo/ui"
)

// Mark draws a memory gateway's own app icon at size DIPs.
func Mark(c *ui.Context, id string, size float32) {
	icon := map[string]*ui.Bitmap{
		runtime.MemoryTargetPowerContext: assets.PowerContext,
		runtime.MemoryTargetNowledge:     assets.Nowledge,
	}[id]
	if icon != nil {
		ui.Image(c, icon).Size(size, size)
	}
}

// summary is the section's row that opens the memory gateways: the
// connected gateways' icons with the one's name, or that none is
// connected; a warning while a connected one fails. It reports a click.
func summary(c *ui.Context, store runtime.Store, tokens theme.Tokens) bool {
	messages := store.Copy()
	var connected []string
	failing := false
	for _, id := range runtime.MemoryTargets {
		t := store.State.Memory.Target(id)
		if t.Phase == runtime.MemoryConnected {
			connected = append(connected, id)
			failing = failing || t.Failure != "" || !t.Healthy
		}
	}
	value := messages.Text(copy.MemoryNotConnected)
	switch len(connected) {
	case 0:
	case 1:
		value = Name(connected[0])
	default:
		value = messages.Text(copy.MemoryConnected)
	}
	return kit.LinkRowWith(c.Key("memory-gateways"), tokens, messages.Text(copy.MemoryGateways), nil, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(1).Children(func() {
			if failing {
				ui.Icon(c, icons.CircleAlert).FontSize(14).TextColor(tokens.Warning).Label(messages.Text(copy.MemoryUnhealthy))
			}
			for _, id := range connected {
				Mark(c, id, 16)
			}
			ui.Text(c, value).FontSize(theme.Body).TextColor(tokens.Muted).SingleLine().Shrink(1)
		})
	})
}

// gateways lists the memory gateways, each opening its page with its
// state on the right.
func gateways(c *ui.Context, store runtime.Store, tokens theme.Tokens, nav *Nav) {
	messages := store.Copy()
	kit.Card(c, tokens).Children(func() {
		for i, id := range runtime.MemoryTargets {
			if i > 0 {
				kit.Divider(c, tokens)
			}
			t := store.State.Memory.Target(id)
			trailing := func() {
				switch {
				case t.Phase == runtime.MemoryVerifying:
					ui.Spinner(c).Size(14, 14)
				case t.Phase != runtime.MemoryConnected:
					ui.Text(c, messages.Text(copy.MemoryNotConnected)).FontSize(theme.Body).TextColor(tokens.Muted).SingleLine()
				case t.Failure != "" || !t.Healthy:
					ui.Icon(c, icons.CircleAlert).FontSize(16).TextColor(tokens.Warning).Label(messages.Text(copy.MemoryUnhealthy))
				default:
					ui.Icon(c, icons.Check).FontSize(16).TextColor(tokens.AccentInk).Label(messages.Text(copy.MemoryConnected))
				}
			}
			if kit.LinkRowWith(c.Key("gateway-"+id), tokens, Name(id), func() { Mark(c, id, 20) }, trailing) {
				nav.open(t)
			}
		}
	})
}

// gateway is one gateway's page: its state with Retry and Disconnect, and
// the sources it receives, once connected; else the connect form.
func gateway(c *ui.Context, store runtime.Store, tokens theme.Tokens, nav *Nav) {
	t := store.State.Memory.Target(nav.Target)
	kit.Card(c.Key("target-"+t.ID), tokens).Children(func() {
		gatewayHeader(c, store, tokens, t)
		kit.Divider(c, tokens)
		if t.Phase == runtime.MemoryConnected {
			allowed(c, store, tokens, t)
		} else {
			connectForm(c, store, tokens, nav, t)
		}
	})
}

func gatewayHeader(c *ui.Context, store runtime.Store, tokens theme.Tokens, t runtime.MemoryTarget) {
	messages := store.Copy()
	kit.RowFrame(ui.Row(c)).Gap(12).AlignItems(ui.Center).Children(func() {
		Mark(c, t.ID, 32)
		// The page title names the gateway; the card says where it is and
		// how it is doing.
		ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			if t.Phase == runtime.MemoryConnected && t.BaseURL != "" {
				ui.Text(c, t.BaseURL).FontSize(theme.Body).FontWeight(500).Selectable().SingleLine()
			}
			targetStatus(c, store, tokens, t)
		})
		if t.Phase == runtime.MemoryConnected {
			if t.Failure != "" && kit.Button(c.Key("retry"), tokens, kit.Ghost, messages.Text(copy.Retry), true).Clicked() {
				store.Actions.RetryMemoryTarget(t.ID)
			}
			if kit.Button(c.Key("disconnect"), tokens, kit.Outline, messages.Text(copy.CloudDisconnect), true).Clicked() {
				store.Actions.DisconnectMemoryTarget(t.ID)
			}
		}
	})
}

// targetStatus says whether the destination works, where it is and what
// waits for it, in one caption line.
func targetStatus(c *ui.Context, store runtime.Store, tokens theme.Tokens, t runtime.MemoryTarget) {
	messages := store.Copy()
	switch t.Phase {
	case runtime.MemoryVerifying:
		ui.Text(c, messages.Text(copy.MemoryVerifying)).FontSize(theme.Caption).TextColor(tokens.Muted)
	case runtime.MemoryConnected:
		ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			switch {
			case t.Failure != "":
				failureLine(c, tokens, messages, t.Failure)
			case t.Healthy:
				kit.Status(c, tokens, icons.CircleCheck, tokens.Success, messages.Text(copy.MemoryConnected))
			default:
				kit.Status(c, tokens, icons.CircleAlert, tokens.Warning, messages.Text(copy.MemoryUnhealthy))
			}
			if t.Remote {
				kit.Status(c, tokens, icons.TriangleAlert, tokens.Warning, messages.Text(copy.MemoryRemote))
			}
			if t.Pending > 0 {
				ui.Text(c, messages.MemoryPending(t.Pending)).FontSize(theme.Caption).TextColor(tokens.Muted)
			}
			if key := deletionKey(t.Deletion); key != "" {
				ui.Text(c, messages.Text(key)).FontSize(theme.Caption).TextColor(tokens.Muted)
			}
		})
	default:
		ui.Text(c, messages.Text(copy.MemoryNotConnected)).FontSize(theme.Caption).TextColor(tokens.Muted)
	}
}

func deletionKey(d runtime.MemoryDeletion) copy.Key {
	switch d {
	case runtime.MemoryDeletionRequested:
		return copy.MemoryDeletionRequested
	case runtime.MemoryDeletionDone:
		return copy.MemoryDeletionDone
	case runtime.MemoryDeletionFailed:
		return copy.MemoryDeletionFailed
	case runtime.MemoryDeletionUnsupported:
		return copy.MemoryDeletionUnsupported
	}
	return ""
}

// open shows t's page, its connect form seeded with its last address.
func (n *Nav) open(t runtime.MemoryTarget) {
	n.Target, n.BaseURL, n.Key, n.Remote, n.submitted = t.ID, t.BaseURL, "", false, ""
}

// connectForm collects the address and the optional key. A non-loopback
// address asks for the remote confirmation before Connect is enabled.
func connectForm(c *ui.Context, store runtime.Store, tokens theme.Tokens, nav *Nav, t runtime.MemoryTarget) {
	messages := store.Copy()
	busy := t.Phase == runtime.MemoryVerifying
	remote := runtime.MemoryRemote(nav.BaseURL)
	ui.Column(c).Padding(14, 16).Gap(10).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, messages.Text(copy.MemoryBaseURL)).FontSize(theme.Caption).TextColor(tokens.Muted)
			field := ui.TextInput(c.Key("base"), &nav.BaseURL).Placeholder(config.MemoryDefaultURLs[t.ID]).
				Label(messages.Text(copy.MemoryBaseURL)).Disabled(busy)
			if nav.submitted == t.ID && (t.Failure == runtime.MemoryCodeAddress || t.Failure == runtime.MemoryCodeRemote) {
				kit.FieldError(c, tokens, field, messages.Text(Failure(t.Failure)), false)
			}
		})
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, messages.Text(copy.MemoryKey)).FontSize(theme.Caption).TextColor(tokens.Muted)
			ui.TextInput(c.Key("key"), &nav.Key).Password().Label(messages.Text(copy.MemoryKey)).Disabled(busy)
		})
		if remote {
			ui.Checkbox(c.Key("remote"), &nav.Remote, messages.Text(copy.MemoryRemoteConfirm)).Disabled(busy)
		}
		failed := nav.submitted == t.ID && t.Failure != "" && t.Failure != runtime.MemoryCodeAddress && t.Failure != runtime.MemoryCodeRemote
		if failed {
			failureLine(c, tokens, messages, t.Failure)
		}
		ui.Row(c).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if busy {
				ui.Spinner(c).Size(14, 14)
			}
			ready := strings.TrimSpace(nav.BaseURL) != "" && (!remote || nav.Remote) && !busy
			if kit.Button(c.Key("connect"), tokens, kit.Primary, messages.Text(copy.CloudConnect), ready).Clicked() {
				nav.submitted = t.ID
				store.Actions.ConnectMemoryTarget(t.ID, strings.TrimSpace(nav.BaseURL), nav.Key, remote && nav.Remote)
				nav.Key = ""
			}
		})
	})
}

// allowed toggles which sources a connected destination receives.
func allowed(c *ui.Context, store runtime.Store, tokens theme.Tokens, t runtime.MemoryTarget) {
	messages := store.Copy()
	ui.Column(c).Padding(12, 16).Gap(8).Children(func() {
		ui.Text(c, messages.Text(copy.MemoryAllowed)).FontSize(theme.Caption).FontWeight(600).TextColor(tokens.Muted)
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for _, s := range runtime.MemorySources {
				on := slices.Contains(t.Sources, s)
				if chip(c.Key("allow-"+string(s)), tokens, SourceTitle(messages, s), on) {
					store.Actions.SetMemoryTargetSources(t.ID, toggled(t.Sources, s, !on, runtime.MemorySources))
				}
			}
		})
		if len(t.Sources) == 0 {
			ui.Text(c, messages.Text(copy.MemoryAllowedNone)).FontSize(theme.Caption).TextColor(tokens.Muted)
		}
	})
}

// chip is a toggle pill; it reports a click.
func chip(c *ui.Context, tokens theme.Tokens, label string, on bool) bool {
	button := ui.ButtonBase(c).Height(26).Padding(0, 10).Gap(4).Radius(13).AlignItems(ui.Center).
		Label(label).Selected(on).Border(1, tokens.CardBorder)
	switch {
	case on:
		button.Background(tokens.AccentSoft).Border(1, tokens.Accent)
	case button.Hovered():
		button.Background(tokens.AccentSoft.Alpha(0.5).Over(tokens.Card))
	}
	button.Transition(ui.ElementTransition{Colors: true, Animation: &theme.Quick})
	kit.Press(button)
	button.Children(func() {
		if on {
			ui.Icon(c, icons.Check).FontSize(12).TextColor(tokens.AccentInk)
		}
		ui.Text(c, label).FontSize(theme.Caption).FontWeight(500).SingleLine()
	})
	return button.Clicked()
}

package memory

import (
	"errors"

	"arion.local/desktop/ui/shared/copy"
	"arion.local/desktop/ui/shared/icons"
	"arion.local/desktop/ui/shared/kit"
	"arion.local/desktop/ui/shared/runtime"
	"arion.local/desktop/ui/shared/theme"
	"github.com/egoist/mygo/ui"
)

// SuggestionState remembers the suggestion whose Add failed and why.
type SuggestionState struct {
	failed  string
	failure copy.Key
}

// Suggestions is the card above the vocabulary list while memory has
// terms to suggest (MPT-12): each term with where it was seen and how
// often, Add and Dismiss. It draws nothing without suggestions.
func Suggestions(c *ui.Context, store runtime.Store, tokens theme.Tokens, state *SuggestionState) {
	list := store.State.Memory.Suggestions
	if len(list) == 0 {
		return
	}
	messages := store.Copy()
	kit.Group(c, tokens, messages.Text(copy.MemorySuggestionsTitle), func() {
		kit.Card(c.Key("memory-suggestions"), tokens).Children(func() {
			for i, s := range list {
				if i > 0 {
					kit.Divider(c, tokens)
				}
				suggestion(c, store, tokens, state, s)
			}
		})
	})
}

func suggestion(c *ui.Context, store runtime.Store, tokens theme.Tokens, state *SuggestionState, s runtime.MemorySuggestion) {
	messages := store.Copy()
	row := kit.RowFrame(ui.Row(c.Key("suggestion-" + s.ID))).Gap(12).AlignItems(ui.Center)
	row.Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			ui.Text(c, s.Term).FontSize(theme.Body).FontWeight(500).Selectable()
			ui.Text(c, seen(messages, s)).FontSize(theme.Caption).TextColor(tokens.Muted)
		})
		if kit.Button(c.Key("dismiss"), tokens, kit.Ghost, messages.Text(copy.MemoryDismiss), true).Clicked() {
			store.Actions.DismissMemorySuggestion(s.ID)
		}
		add := ui.ButtonBase(c.Key("add")).Height(32).Padding(0, 12).Gap(6).Radius(theme.RadiusControl).AlignItems(ui.Center).
			Label(messages.Text(copy.Add))
		kit.Style(c, add, tokens, kit.Outline, true)
		add.Children(func() {
			ui.Icon(c, icons.Plus).FontSize(13)
			ui.Text(c, messages.Text(copy.Add)).FontSize(theme.Body).FontWeight(500).SingleLine()
		})
		if add.Clicked() {
			state.failed, state.failure = "", ""
			if err := store.Actions.AcceptMemorySuggestion(s.ID); err != nil {
				state.failed, state.failure = s.ID, addFailure(err)
			}
		}
		if state.failed == s.ID {
			kit.FieldError(c, tokens, add, messages.Text(state.failure), true)
		}
	})
}

// seen says where and how often memory saw a term: its sources, then the
// count.
func seen(messages copy.Catalog, s runtime.MemorySuggestion) string {
	text := ""
	for _, src := range s.Sources {
		if text != "" {
			text += " · "
		}
		text += SourceTitle(messages, src)
	}
	if text != "" {
		text += " · "
	}
	return text + messages.MemorySeen(s.Count)
}

func addFailure(err error) copy.Key {
	if errors.Is(err, runtime.ErrVocabularyInvalid) {
		return copy.VocabTermInvalid
	}
	return copy.VocabSaveFailed
}

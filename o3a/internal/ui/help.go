package ui

import (
	"fmt"
	"o3a/internal/ui/widgets"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// everywhere are the keys and mouse actions that work on every page.
var everywhere = []Key{
	{"↑ ↓  j k", "Move the selection"},
	{"PgUp PgDn", "Move a screen"},
	{"g  G", "First / last row"},
	{"<esc>", "Back, or first: cancel a running request / clear a filter"},
	{"<?>", "This help"},
	{"ctrl-c", "Quit"},
	{"click", "Select a row"},
	{"double-click", "Same as <enter> on that row"},
	{"double-click a panel", "Back to that panel's page"},
	{"wheel", "Scroll"},
	{"shift + drag", "Select text to copy (the mouse is otherwise used by o3a)"},
}

// helpKey opens the help with "?". It is an application-wide capture, so it must leave the
// key alone while the user is typing into an input field (a filter, a confirmation, a search).
func (a *App) helpKey(ev *tcell.EventKey) *tcell.EventKey {
	if ev.Rune() != '?' || a.helpOpen {
		return ev
	}
	// Any input field, also one wrapped in another type (the filter box embeds one).
	if _, typing := a.TV.GetFocus().(interface {
		GetText() string
		SetLabel(string) *tview.InputField
	}); typing {
		return ev
	}
	a.ShowHelp()
	return nil
}

// ShowHelp lists every key of the visible page (the header only has room for some of them)
// and the ones that work everywhere. Any of esc, q, ? or enter closes it.
func (a *App) ShowHelp() {
	var b strings.Builder
	line := func(k Key) { fmt.Fprintf(&b, "  [dodgerblue]%-22s[-]%s\n", tview.Escape(k[0]), tview.Escape(k[1])) }

	b.WriteString("[orange]On this page[-]\n")
	var keys []Key
	if h, ok := a.Top().(KeyHinter); ok {
		keys = h.Keys()
	}
	if len(keys) == 0 {
		b.WriteString("  (no keys of its own right now)\n")
	}
	for _, k := range keys {
		line(k)
	}
	b.WriteString("\n[orange]Everywhere[-]\n")
	for _, k := range everywhere {
		line(k)
	}

	view := tview.NewTextView().SetDynamicColors(true).SetText(strings.TrimRight(b.String(), "\n"))
	view.SetBorder(true).SetTitle(" Keys — <esc> close ").SetBorderColor(tcell.ColorAqua).SetTitleColor(tcell.ColorAqua)
	view.SetBackgroundColor(tcell.ColorBlack)
	previous := a.TV.GetFocus()
	closeHelp := func() {
		a.helpOpen = false
		a.root.RemovePage("help")
		if previous != nil {
			a.TV.SetFocus(previous)
		}
	}
	view.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyEnter || ev.Rune() == 'q' || ev.Rune() == '?' {
			closeHelp()
			return nil
		}
		return ev // scrolling
	})

	// The help takes no clicks, and lets none through to the page below (see widgets.ModalMouse).
	view.SetMouseCapture(func(action tview.MouseAction, ev *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if pass, consumed := widgets.ModalMouse(action); !pass {
			return consumed, nil
		}
		return action, ev
	})

	height := len(keys) + len(everywhere) + 6
	modal := widgets.Modal(view, 86, height)
	a.helpOpen = true
	a.root.AddPage("help", modal, true, true)
	a.TV.SetFocus(view)
}

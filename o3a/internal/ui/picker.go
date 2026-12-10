package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/ui/widgets"
)

// PickEnv asks for the environment, then the tenant, and connects.
func (a *App) PickEnv() {
	list := tview.NewList().ShowSecondaryText(false)
	for i, e := range a.Session.Cfg.EnvNames() {
		label := e
		if a.Session.Protected(e) {
			label = "[red::b]" + e + "[-:-:-]"
		}
		list.AddItem(label, "", rune('1'+i), func() { a.PickTenant(e) })
	}
	list.SetDoneFunc(a.closePicker)
	a.showPicker(" Environment? ", list)
	for i, e := range a.Session.Cfg.EnvNames() {
		if e == a.Session.Env {
			list.SetCurrentItem(i) // start on the environment that is open now
		}
	}
}

// PickTenant asks for a tenant of env and connects. Esc goes back to the environment list.
func (a *App) PickTenant(env string) {
	list := tview.NewList().ShowSecondaryText(false)
	var tenants []string
	if e := a.Session.Cfg.Env(env); e != nil {
		tenants = e.TenantNames()
	}
	for i, t := range tenants {
		list.AddItem(t, "", rune('1'+i), func() { a.Connect(env, t) })
	}
	list.SetDoneFunc(a.PickEnv)
	a.showPicker(fmt.Sprintf(" Tenant? (%s) ", env), list)
	for i, t := range tenants {
		if env == a.Session.Env && t == a.Session.Tenant {
			list.SetCurrentItem(i) // start on the tenant that is open now
		}
	}
}

func (a *App) showPicker(title string, list *tview.List) {
	list.SetBorder(true).SetTitle(title).SetBorderColor(tcell.ColorAqua).SetTitleColor(tcell.ColorAqua)
	list.SetBackgroundColor(tcell.ColorBlack)
	// Explicit colours for the selected item. tview's default takes them from the theme, and
	// with the terminal's own background in use that comes out as the terminal's default text
	// colour on white: unreadable wherever that default is light.
	list.SetSelectedStyle(tcell.StyleDefault.Background(tcell.ColorAqua).Foreground(tcell.ColorBlack))
	list.SetMainTextStyle(tcell.StyleDefault.Background(tcell.ColorBlack).Foreground(tcell.ColorWhite))
	list.SetShortcutStyle(tcell.StyleDefault.Background(tcell.ColorBlack).Foreground(tcell.ColorOrange))
	// Mouse, as in the tables: a click selects, a double-click chooses. tview's List would
	// choose on the first click.
	list.SetMouseCapture(func(action tview.MouseAction, ev *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if action != tview.MouseLeftClick && action != tview.MouseLeftDoubleClick {
			// Everything else is swallowed (see widgets.ModalMouse): a button-down that fell
			// through to the page below moved the focus there, and the picker stopped
			// responding to the arrow keys and <enter>.
			if pass, consumed := widgets.ModalMouse(action); !pass {
				return consumed, nil
			}
			return action, ev
		}
		x, y := ev.Position()
		left, top, width, height := list.GetInnerRect()
		offset, _ := list.GetOffset()
		index := offset + y - top // one line per item
		if x < left || x >= left+width || y < top || y >= top+height || index >= list.GetItemCount() {
			return tview.MouseConsumed, nil // a click next to the items: swallowed as well
		}
		wasCurrent := list.GetCurrentItem() == index
		list.SetCurrentItem(index)
		// A double-click only chooses the item both clicks were on (see widgets.SetKeys).
		if action == tview.MouseLeftDoubleClick && wasCurrent {
			list.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), func(tview.Primitive) {})
		}
		return tview.MouseConsumed, nil // consumed: tview redraws only then
	})
	a.root.AddPage("picker", widgets.Centered(list, 36), true, true) // replaces any previous picker
	a.TV.SetFocus(list)
}

// closePicker handles esc on the environment list: back to the current page, or quit when
// nothing was opened yet.
func (a *App) closePicker() {
	if a.Session.Orca == nil {
		a.Stop()
		return
	}
	a.root.RemovePage("picker")
	if top := a.Top(); top != nil {
		a.TV.SetFocus(top.FocusTarget())
	}
}

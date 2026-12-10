// Package widgets holds the small, stateless building blocks the pages share:
// styled tables, key/value detail panels, the confirmation input and status colours.
package widgets

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// NewTable returns a bordered, row-selectable table with a fixed header row.
func NewTable() *tview.Table {
	t := tview.NewTable().SetFixed(1, 0).SetSelectable(true, false)
	t.SetBorder(true).SetBorderColor(tcell.ColorLightSkyBlue).SetTitleColor(tcell.ColorAqua)
	t.SetSelectedStyle(tcell.StyleDefault.Background(tcell.ColorAqua).Foreground(tcell.ColorBlack))
	return t
}

// SetKeys installs a page's key handler on a table. Use it instead of SetInputCapture.
//
// tview's Table spins forever when a navigation key arrives while no row can be selected (a
// table with only its header, e.g. an empty result). The handler gets every key first; what it
// does not consume is passed on to the table only when there is a data row to move to.
//
// It also gives the table its mouse behaviour: a click selects the row (tview does that), and
// a double-click on a row does what <enter> does on it.
func SetKeys(t *tview.Table, handler func(*tcell.EventKey) *tcell.EventKey) {
	t.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		ev = handler(ev)
		if ev != nil && t.GetRowCount() <= 1 {
			return nil
		}
		return ev
	})
	t.SetMouseCapture(func(action tview.MouseAction, ev *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if action != tview.MouseLeftDoubleClick || !t.InRect(ev.Position()) {
			return action, ev // (a capture is asked about every event, also those elsewhere on the page)
		}
		row, _ := t.CellAt(ev.Position())
		if row < 1 || row >= t.GetRowCount() { // the header or the space below the rows
			return action, nil
		}
		// tview calls any two clicks in quick succession a double-click, wherever they land.
		// Only open when the row was already selected, i.e. the first click was on it too;
		// otherwise this is a quick click on another row and merely selects it.
		//
		// Both branches change what is on screen, so they report MouseConsumed: tview only
		// redraws after a mouse event that was consumed. Returning the event as "not handled"
		// left the change invisible until the next key press.
		if selected, _ := t.GetSelection(); selected != row {
			t.Select(row, 0)
			return tview.MouseConsumed, nil
		}
		// The same path a real <enter> takes: the page's handler first, then the table.
		t.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), func(tview.Primitive) {})
		return tview.MouseConsumed, nil
	})
}

// OnDoubleClick makes a display-only primitive react to one thing: a double-click on it calls
// fn. Like IgnoreMouse it never takes the keyboard focus.
func OnDoubleClick(p interface {
	SetMouseCapture(func(tview.MouseAction, *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse)) *tview.Box
	InRect(x, y int) bool
}, fn func()) {
	p.SetMouseCapture(func(action tview.MouseAction, ev *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if action == tview.MouseLeftDoubleClick && p.InRect(ev.Position()) {
			fn()
			return tview.MouseConsumed, nil // consumed: tview redraws
		}
		return action, nil
	})
}

// ModalMouse decides what a mouse event does while a modal (a picker, the help) is open on top
// of a page. A modal must swallow every button press, also those next to it: an event nothing
// consumes is offered to the page underneath, whose table would take the keyboard focus on a
// plain button-down, leaving the modal on screen but deaf to the keys.
//
// It reports whether the event should go on to the modal's own primitive (the wheel, to
// scroll) and what the capture should return when it should not.
func ModalMouse(action tview.MouseAction) (pass bool, consumed tview.MouseAction) {
	switch action {
	case tview.MouseScrollUp, tview.MouseScrollDown, tview.MouseScrollLeft, tview.MouseScrollRight:
		return true, action
	case tview.MouseMove:
		return false, action // harmless underneath, and consuming it would redraw on every movement
	}
	return false, tview.MouseConsumed
}

// IgnoreMouse makes a primitive deaf to the mouse. Without it a click would move the keyboard
// focus onto it, and the keys of the page would stop working until its table is clicked again.
func IgnoreMouse(p interface {
	SetMouseCapture(func(tview.MouseAction, *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse)) *tview.Box
}) {
	p.SetMouseCapture(func(action tview.MouseAction, _ *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		return action, nil
	})
}

// Accent recolours a table or panel border and title (delete = red, move = orange).
func Accent(box interface {
	SetBorderColor(tcell.Color) *tview.Box
	SetTitleColor(tcell.Color) *tview.Box
}, color tcell.Color) {
	box.SetBorderColor(color)
	box.SetTitleColor(color)
}

// HeaderCell is a bold, non-selectable header cell.
func HeaderCell(text string) *tview.TableCell {
	return tview.NewTableCell(text).
		SetSelectable(false).SetExpansion(1).
		SetTextColor(tcell.ColorWhite).SetAttributes(tcell.AttrBold)
}

// SetHeaders writes the header row.
func SetHeaders(t *tview.Table, headers []string) {
	for c, h := range headers {
		t.SetCell(0, c, HeaderCell(h))
	}
}

// Cell is an escaped data cell that grows with the table up to maxWidth.
func Cell(text string, color tcell.Color, maxWidth int) *tview.TableCell {
	return tview.NewTableCell(tview.Escape(text)).SetTextColor(color).SetExpansion(1).SetMaxWidth(maxWidth)
}

// ClampSelect keeps the selection on a data row after the table was refilled with n rows.
func ClampSelect(t *tview.Table, previous, n int) {
	if n > 0 {
		t.Select(min(max(previous, 1), n), 0)
	}
}

// SelectedRef returns the reference stored on the first cell of the selected data row.
func SelectedRef[T any](t *tview.Table) (T, bool) {
	var zero T
	row, _ := t.GetSelection()
	if row < 1 || row >= t.GetRowCount() {
		return zero, false
	}
	v, ok := t.GetCell(row, 0).GetReference().(T)
	return v, ok
}

// NewPanel returns the bordered, non-selectable table used for key/value details.
func NewPanel() *tview.Table {
	t := tview.NewTable().SetSelectable(false, false)
	t.SetBorder(true).SetBorderColor(tcell.ColorLightSkyBlue).SetTitleColor(tcell.ColorAqua)
	IgnoreMouse(t) // display only
	return t
}

// FillDetails renders label/value pairs in two column pairs and returns the number of rows used.
func FillDetails(t *tview.Table, details [][2]string) int {
	rows := (len(details) + 1) / 2
	t.Clear()
	for i, kv := range details {
		row, col := i, 0
		if i >= rows {
			row, col = i-rows, 2 // second column pair
		}
		t.SetCell(row, col, tview.NewTableCell(kv[0]+":").SetTextColor(tcell.ColorOrange))
		t.SetCell(row, col+1, tview.NewTableCell(tview.Escape(kv[1])+"   ").SetTextColor(tcell.ColorWhite).SetExpansion(1))
	}
	return rows
}

// FillList renders label/value pairs one per row (for step-by-step plans) and returns the row count.
func FillList(t *tview.Table, details [][2]string) int {
	t.Clear()
	for i, kv := range details {
		t.SetCell(i, 0, tview.NewTableCell(kv[0]+":").SetTextColor(tcell.ColorOrange))
		t.SetCell(i, 1, tview.NewTableCell(tview.Escape(kv[1])).SetTextColor(tcell.ColorWhite).SetExpansion(1))
	}
	return len(details)
}

// NewConfirmInput returns the bordered single-line input used for typed confirmations.
func NewConfirmInput(color tcell.Color) *tview.InputField {
	in := tview.NewInputField().SetFieldBackgroundColor(tcell.ColorDefault)
	in.SetBorder(true).SetBorderColor(color)
	// Reached with <enter> from the page only, which checks that there is something to confirm;
	// a click must not be a way around that.
	IgnoreMouse(in)
	return in
}

// Modal puts content in the middle of the screen, on top of the page, at the given size.
//
// The overlay covers the whole screen and swallows every mouse press that is not on the
// content (see ModalMouse); presses on the content are left to the content.
func Modal(content tview.Primitive, width, height int) *tview.Flex {
	overlay := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(content, height, 0, true).
			AddItem(nil, 0, 1, false), width, 0, true).
		AddItem(nil, 0, 1, false)
	overlay.SetMouseCapture(func(action tview.MouseAction, ev *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		x, y := ev.Position()
		cx, cy, cw, ch := content.GetRect()
		if x >= cx && x < cx+cw && y >= cy && y < cy+ch {
			return action, ev // on the content: its own business
		}
		if _, consumed := ModalMouse(action); consumed == tview.MouseConsumed {
			return consumed, nil
		}
		return action, nil
	})
	return overlay
}

// Centered places a list in the middle of the screen, as a modal.
func Centered(list *tview.List, width int) *tview.Flex {
	return Modal(list, width, list.GetItemCount()+2)
}

// StatusColor maps a FHIR status to the colour of its table row.
func StatusColor(status string) tcell.Color {
	switch status {
	case "active", "in-progress", "accepted":
		return tcell.ColorLightSkyBlue
	case "completed":
		return tcell.ColorGray
	case "draft", "on-hold", "unknown", "requested", "received", "ready":
		return tcell.ColorOrange
	case "revoked", "entered-in-error", "failed", "rejected", "cancelled", "(not found)":
		return tcell.ColorOrangeRed
	}
	return tcell.ColorWhite
}

// ValueOr returns v, or fallback when v is empty.
func ValueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// Filter is the "/" search box above a list: hidden until opened, it reports every change of
// its text. Enter keeps the filter and returns to the list, esc clears it.
type Filter struct {
	*tview.InputField
	box *tview.Flex
	app *tview.Application
}

// NewFilter puts a filter above list and returns it with the layout holding both.
func NewFilter(app *tview.Application, list tview.Primitive, changed func(text string)) (*Filter, *tview.Flex) {
	f := &Filter{InputField: tview.NewInputField().SetLabel("/ ").SetFieldBackgroundColor(tcell.ColorDefault), app: app}
	f.SetBorder(true).SetBorderColor(tcell.ColorAqua)
	f.SetChangedFunc(changed)
	f.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEscape {
			f.SetText("") // triggers changed, clearing the filter
		}
		f.box.ResizeItem(f, 0, 0)
		app.SetFocus(list)
	})
	f.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(f, 0, 0, false).
		AddItem(list, 0, 1, true)
	return f, f.box
}

// Open shows the box and moves the focus into it.
func (f *Filter) Open() {
	f.box.ResizeItem(f, 3, 0)
	f.app.SetFocus(f)
}

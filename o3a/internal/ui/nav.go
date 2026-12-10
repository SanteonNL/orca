package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rivo/tview"
)

// Page is one screen. The shell owns the stack of pages; a page owns its widgets, its state
// and its keys, and talks to the shell only through App (push, pop, status line).
type Page interface {
	// View is the page's root primitive.
	View() tview.Primitive
	// FocusTarget is the primitive that receives the keys while the page is on top.
	FocusTarget() tview.Primitive
	// Activate is called whenever the page becomes the visible one: after it was pushed and
	// again when a page above it was popped. It redraws and restores the status line; it must
	// not start loading data.
	Activate()
}

// Key is one key hint for the header: the key and what it does, e.g. {"<enter>", "Open"}.
type Key [2]string

// KeyHinter is implemented by pages to say which keys work on them right now. The header shows
// exactly these, so a key is only advertised where (and when) it does something.
type KeyHinter interface{ Keys() []Key }

// Closer is implemented by pages that have something to stop (in-flight requests) when they
// are popped.
type Closer interface{ Close() }

// ContextUser is implemented by pages that sit under the ServiceRequest panel.
type ContextUser interface{ ShowsContext() bool }

// FullScreen is implemented by pages that cover the header and status line too (raw JSON).
type FullScreen interface{ FullScreen() bool }

type entry struct {
	page Page
	name string
	full bool
}

// Push shows p on top of the current page.
func (a *App) Push(p Page) {
	a.seq++
	e := entry{page: p, name: "page-" + strconv.Itoa(a.seq)}
	if fs, ok := p.(FullScreen); ok && fs.FullScreen() {
		e.full = true
		a.root.AddPage(e.name, p.View(), true, false) // made visible by activateTop
	} else {
		a.body.AddAndSwitchToPage(e.name, p.View(), true)
	}
	a.stack = append(a.stack, e)
	a.activateTop()
}

// Pop closes the top page and returns to the one below it. The root page stays.
func (a *App) Pop() {
	if len(a.stack) <= 1 {
		return
	}
	a.drop()
	a.activateTop()
}

// PopTo closes the pages above p, so that p becomes the visible one. It reports whether p is
// on the stack; when it is not, nothing happens.
func (a *App) PopTo(p Page) bool {
	found := false
	for _, e := range a.stack {
		found = found || e.page == p
	}
	if !found {
		return false
	}
	for a.stack[len(a.stack)-1].page != p {
		a.drop()
	}
	a.activateTop()
	return true
}

// PopToRoot closes every page above the root page and returns the root page.
func (a *App) PopToRoot() Page {
	for len(a.stack) > 1 {
		a.drop()
	}
	a.activateTop()
	return a.stack[0].page
}

// Top returns the visible page (nil before the first Push).
func (a *App) Top() Page {
	if len(a.stack) == 0 {
		return nil
	}
	return a.stack[len(a.stack)-1].page
}

// ShowHome drops every page and starts over with a fresh root page from a.Home.
func (a *App) ShowHome() {
	for len(a.stack) > 0 {
		a.drop()
	}
	a.ClearContext()
	a.Push(a.Home(a))
}

func (a *App) drop() {
	e := a.stack[len(a.stack)-1]
	a.stack = a.stack[:len(a.stack)-1]
	if c, ok := e.page.(Closer); ok {
		c.Close()
	}
	if e.full {
		a.root.RemovePage(e.name)
	} else {
		a.body.RemovePage(e.name)
	}
}

func (a *App) activateTop() {
	if len(a.stack) == 0 {
		return
	}
	e := a.stack[len(a.stack)-1]
	if e.full {
		// Hides the main frame: with both visible, keys would still go to the frame below.
		a.root.SwitchToPage(e.name)
	} else {
		a.root.SwitchToPage("main")
		a.body.SwitchToPage(e.name)
		cu, ok := e.page.(ContextUser)
		a.showContext(ok && cu.ShowsContext())
	}
	a.TV.SetFocus(e.page.FocusTarget())
	e.page.Activate()
	a.RefreshKeys()
}

// keyRows is how many hint lines the header has; a page can show twice that many keys.
const keyRows = 5

// RefreshKeys redraws the header's key hints from the visible page. The shell calls it when
// the visible page changes; a page calls it when what its keys do changed in place.
func (a *App) RefreshKeys() {
	var hints []Key
	if h, ok := a.Top().(KeyHinter); ok {
		hints = h.Keys()
	}
	// The header has room for some keys; "?" shows all of them, so it always gets a place.
	if len(hints) > 2*keyRows-1 {
		hints = hints[:2*keyRows-1]
	}
	if len(hints) > 0 {
		hints = append(hints[:len(hints):len(hints)], Key{"<?>", "All keys"})
	}
	cell := func(i int) (string, string) {
		if i >= len(hints) {
			return "", ""
		}
		return hints[i][0], hints[i][1]
	}
	// The left labels get the width of the longest one plus a gap, so a long label never runs
	// into the key of the right column.
	width := 17
	for row := 0; row < keyRows && row < len(hints); row++ {
		width = max(width, utf8.RuneCountInString(hints[row][1])+2)
	}
	var b strings.Builder
	for row := 0; row < keyRows && row < len(hints); row++ {
		lk, ll := cell(row)
		rk, rl := cell(row + keyRows)
		fmt.Fprintf(&b, "[dodgerblue]%-9s[-]%-*s", tview.Escape(lk), width, tview.Escape(ll))
		if rk != "" {
			fmt.Fprintf(&b, "[dodgerblue]%-9s[-]%s", tview.Escape(rk), tview.Escape(rl))
		}
		b.WriteByte('\n')
	}
	a.keys.SetText(strings.TrimRight(b.String(), "\n"))
}

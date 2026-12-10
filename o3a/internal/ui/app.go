// Package ui is the shell of the terminal UI: the frame around the pages (header, status
// line, ServiceRequest panel), the page stack, the session and the environment pickers.
// It knows nothing about individual pages; those live in ui/pages and plug in through Page.
package ui

import (
	"fmt"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/config"
	"o3a/internal/ui/widgets"
)

const logo = ` ___ ____ __ _
/ _ \|_ // _` + "`" + ` |
\___/___/\__,_|`

// App is the shell. Pages reach everything they need through it.
type App struct {
	TV      *tview.Application
	Session *Session
	// Home builds the root page. It is set by whoever wires the pages in (pages.Install).
	Home func(a *App) Page

	root    *tview.Pages // "main", full-screen pages and the pickers
	main    *tview.Flex
	info    *tview.TextView
	keys    *tview.TextView // the key hints of the visible page
	context *tview.Table    // the ServiceRequest panel above pages that ask for it
	body    *tview.Pages
	status  *tview.TextView

	sideSeen     time.Time // last event with a mouse side button down (one "back" per press)
	contextRows  int       // 0: no context set
	contextOwner Page      // the page the context panel belongs to
	helpOpen     bool
	// OnConnect is told about every successful connect (main uses it to remember the last one).
	OnConnect func(env, tenant string)
	stack     []entry
	seq       int
}

// setStyles changes tview's global styles once, not per App: tests build many Apps at the
// same time, and tview reads these globals whenever it creates a widget.
var setStyles sync.Once

// New builds the shell. Nothing is shown until a root page is pushed (see ShowHome).
func New(cfg *config.Config) *App {
	setStyles.Do(func() { tview.Styles.PrimitiveBackgroundColor = tcell.ColorDefault })

	a := &App{
		TV:      tview.NewApplication(),
		Session: newSession(cfg),
		root:    tview.NewPages(),
		body:    tview.NewPages(),
		context: widgets.NewPanel(),
		info:    tview.NewTextView().SetDynamicColors(true).SetWrap(false),
		status:  tview.NewTextView().SetDynamicColors(true),
	}
	a.keys = tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	logoView := tview.NewTextView().SetTextColor(tcell.ColorOrange).SetText(logo)
	// Mouse: a click selects a table row, a double-click opens it, the wheel scrolls. The
	// frame itself takes no clicks, so the keyboard focus always stays with the page.
	a.TV.SetInputCapture(a.helpKey)
	a.TV.EnableMouse(true)
	// The panels of the pages one came through pile up above the current page. A double-click
	// on one rewinds to its page; here that is the ServiceRequest panel.
	widgets.OnDoubleClick(a.context, func() {
		if a.contextOwner != nil {
			a.PopTo(a.contextOwner)
		}
	})
	a.TV.SetMouseCapture(a.sideButtons)
	for _, view := range []*tview.TextView{a.info, a.keys, a.status, logoView} {
		widgets.IgnoreMouse(view)
	}
	header := tview.NewFlex().
		AddItem(a.info, 0, 1, false).
		AddItem(a.keys, 62, 0, false).
		AddItem(logoView, 16, 0, false)

	a.main = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, 6, 0, false).
		AddItem(a.context, 0, 0, false).
		AddItem(a.body, 0, 1, true).
		AddItem(a.status, 1, 0, false)
	a.root.AddPage("main", a.main, true, true)
	a.TV.SetRoot(a.root, true)
	a.refreshHeader()
	return a
}

// sideButtonPause separates two presses of a mouse side button.
const sideButtonPause = 250 * time.Millisecond

// sideButtons turns a press of a mouse side button (the "back" / "forward" thumb buttons)
// into the back command: exactly what <esc> does on the visible page.
//
// Whether this ever fires depends on the terminal. Terminals speaking the xterm mouse protocol
// (which includes Windows Terminal with WSL and the VS Code terminal) only report the left,
// middle and right buttons and the wheel to tcell, so there the side buttons do not arrive.
// Either side button counts, because which one a system reports as "back" differs.
func (a *App) sideButtons(ev *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
	if ev.Buttons()&(tcell.Button4|tcell.Button5) == 0 {
		a.sideSeen = time.Time{}
		return ev, action
	}
	// While the button is held, moving the mouse repeats the event; the release is not always
	// reported. So a press counts as new only after a pause in that stream of events.
	held := time.Since(a.sideSeen) < sideButtonPause
	a.sideSeen = time.Now()
	if !held {
		if focus := a.TV.GetFocus(); focus != nil {
			if handler := focus.InputHandler(); handler != nil {
				handler(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), func(p tview.Primitive) { a.TV.SetFocus(p) })
			}
		}
	}
	return nil, action // consumed: tview redraws
}

// Run starts the event loop; it returns when the application stops.
func (a *App) Run() error { return a.TV.Run() }

// Stop ends the application.
func (a *App) Stop() { a.TV.Stop() }

// SetStatus sets the status line on behalf of page p. It is ignored unless p is the visible
// page, so a page that keeps loading in the background cannot overwrite another page's status.
func (a *App) SetStatus(p Page, text string) {
	if a.Top() == p {
		a.status.SetText(text)
	}
}

// SetContext fills the panel shown above pages that implement ContextUser.
// owner is the page the panel is about: a double-click on the panel rewinds to it.
func (a *App) SetContext(owner Page, title string, details [][2]string) {
	a.contextOwner = owner
	a.contextRows = widgets.FillDetails(a.context, details)
	a.context.SetTitle(tview.Escape(title))
}

// ClearContext empties the panel; it is hidden until SetContext is called again.
func (a *App) ClearContext() {
	a.contextOwner = nil
	a.contextRows = 0
	a.context.Clear()
	a.showContext(false)
}

func (a *App) showContext(show bool) {
	height := 0
	if show && a.contextRows > 0 {
		height = a.contextRows + 2
	}
	a.main.ResizeItem(a.context, height, 0)
}

// Connect opens an environment/tenant and starts over on a fresh root page.
func (a *App) Connect(env, tenant string) {
	a.Session.connect(env, tenant)
	if a.Session.Orca != nil && a.OnConnect != nil {
		a.OnConnect(env, tenant)
	}
	a.root.RemovePage("picker")
	a.refreshHeader()
	a.ShowHome()
}

func (a *App) refreshHeader() {
	s := a.Session
	envColor := "aqua"
	if s.Env != "" && s.Protected(s.Env) {
		envColor = "red"
	}
	base := ""
	if s.Orca != nil {
		base = s.Orca.Base
	}
	a.info.SetText(fmt.Sprintf(
		"[orange]Env:    [%s::b]%s[-:-:-]\n[orange]Tenant:[-] [::b]%s[-:-:-]\n[orange]Store: [-] %s\n[orange]Mode:  [-] %s\n[orange]Config:[-] %s",
		envColor, widgets.ValueOr(s.Env, "n/a"), widgets.ValueOr(s.Tenant, "n/a"), widgets.ValueOr(base, "n/a"), s.ModeLabel(),
		tview.Escape(widgets.ValueOr(s.Cfg.Source, "n/a"))))
}

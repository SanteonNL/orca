package pages

import (
	"context"
	"errors"
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/orca"
	"o3a/internal/platform"
	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

func init() {
	taskStatusAction = openTaskStatus
	carePlanStatusAction = openCarePlanStatus
}

// statusSubject is the resource whose status a statusPage changes, and how.
type statusSubject struct {
	Kind     string // "Task" or "CarePlan"
	ID       string
	Current  string   // its status as the page it was opened from shows it
	Store    string   // label of the store it lives in, e.g. " (ORCA act/fxc)"
	Statuses []string // what can be chosen
	Terminal func(status string) bool
	// Apply makes the change and returns the status the resource had and the version it has
	// now; see orca.UpdateStatus. It writes nothing locally: the store keeps the old version.
	Apply func(ctx context.Context, status string) (previous, version string, err error)
	// Reload returns to the page that shows the resource and reloads it, because what it (and
	// the pages in between) show no longer matches the store.
	Reload     func()
	ReloadWhat string // what Reload reloads, for messages: "the ServiceRequest"
}

func (s statusSubject) key() string { return s.Kind + "/" + s.ID }

// statusPage changes the status of one resource: pick the new status, confirm, done. It is
// used for an ORCA Task and for a platform CarePlan; the change itself is in package orca.
type statusPage struct {
	app *ui.App
	sub statusSubject

	box   *tview.Flex
	info  *tview.Table
	table *tview.Table
	input *tview.InputField

	ready   bool
	running bool
	cancel  context.CancelFunc // aborts the running request
	// done locks the page: the status was changed, or it is unknown whether it was. A request
	// the store refused leaves the page usable, so another status can be picked or it retried.
	done   bool
	stale  bool // the store was contacted: what the pages below show may no longer be current
	result string
	msg    string
}

// openTaskStatus changes the status of an ORCA Task. It only ever writes through the
// session's ORCA client.
func openTaskStatus(app *ui.App, sc srContext, task *orca.Resource, from ui.Page) {
	s := app.Session
	switch {
	case !s.WritesAllowed():
		app.SetStatus(from, s.WritesDisabledStatus("Modifying data"))
		return
	case task == nil || task.Type != "Task" || task.Raw == nil:
		app.SetStatus(from, "[orange]Select a Task in the list to change its status")
		return
	}
	client, id := s.Orca, task.ID
	openStatusPage(app, statusSubject{
		Kind: "Task", ID: id, Current: task.Status, Store: s.OrcaLabel(),
		Statuses: orca.TaskStatuses, Terminal: orca.TerminalTaskStatus,
		Apply: func(ctx context.Context, status string) (string, string, error) {
			return orca.SetTaskStatus(ctx, client, id, status)
		},
		Reload:     func() { sc.backAndReload(app) },
		ReloadWhat: "the ServiceRequest",
	})
}

// openCarePlanStatus changes the status of a platform CarePlan, from the patient page that lists
// it. It writes through the platform client, whose allow-list permits exactly this: an update of
// a CarePlan. Afterwards the patient page is reloaded.
func openCarePlanStatus(dp *platformPage) {
	app, s := dp.app, dp.app.Session
	cp := dp.selected()
	switch {
	case !s.WritesAllowed():
		app.SetStatus(dp, s.WritesDisabledStatus("Modifying data"))
		return
	case !dp.loader.OK():
		app.SetStatus(dp, "[orange]Platform CarePlans are not loaded; press r to reload first")
		return
	case cp == nil:
		app.SetStatus(dp, "[orange]Select a platform CarePlan to change its status")
		return
	}
	platformClient, err := s.Platform()
	if err != nil {
		app.SetStatus(dp, "[red]"+tview.Escape(err.Error()))
		return
	}
	id := cp.ID
	openStatusPage(app, statusSubject{
		Kind: "CarePlan", ID: id, Current: cp.Status, Store: s.PlatformLabel(),
		Statuses: platform.CarePlanStatuses, Terminal: platform.TerminalCarePlanStatus,
		Apply: func(ctx context.Context, status string) (string, string, error) {
			return platform.SetCarePlanStatus(ctx, platformClient, id, status)
		},
		Reload: func() {
			if app.PopTo(dp) {
				dp.load()
			}
		},
		ReloadWhat: "the patient's CarePlans",
	})
}

func openStatusPage(app *ui.App, sub statusSubject) {
	s := app.Session
	p := &statusPage{app: app, sub: sub,
		info: widgets.NewPanel(), table: widgets.NewTable(), input: widgets.NewConfirmInput(tcell.ColorOrange)}
	widgets.Accent(p.info, tcell.ColorOrange)
	widgets.Accent(p.table, tcell.ColorOrange)
	widgets.SetKeys(p.table, p.keys)
	p.table.SetSelectionChangedFunc(func(int, int) {
		if p.ready && !p.running && !p.done {
			p.msg = ""
			p.render()
		}
	})
	p.input.SetLabel(fmt.Sprintf(" Type '%s' and press enter to apply: ", s.Phrase("set")))
	confirmation{
		Phrase:  func() string { return s.Phrase("set") },
		Locked:  func() bool { return p.running || p.done },
		Nothing: "changed",
		Refused: func(msg string) { p.msg = msg; p.render() },
		Run:     p.run,
	}.attach(app, p.input, p.table)

	widgets.SetHeaders(p.table, []string{"NEW STATUS", ""})
	current := 1
	for i, status := range sub.Statuses {
		note := ""
		if status == sub.Current {
			note, current = "(current)", i+1
		}
		p.table.SetCell(i+1, 0, widgets.Cell(status, widgets.StatusColor(status), 30))
		p.table.SetCell(i+1, 1, widgets.Cell(note, tcell.ColorGray, 30))
	}
	p.table.SetTitle(fmt.Sprintf(" Set the status of %s to ", tview.Escape(sub.key())))
	p.table.Select(current, 0)

	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.info, 3, 0, false).
		AddItem(p.table, 0, 1, true).
		AddItem(p.input, 3, 0, false)
	p.ready = true
	app.Push(p)
}

func (p *statusPage) View() tview.Primitive        { return p.box }
func (p *statusPage) FocusTarget() tview.Primitive { return p.table }
func (p *statusPage) Activate()                    { p.render() }
func (p *statusPage) ShowsContext() bool           { return true }

func (p *statusPage) selected() string {
	row, _ := p.table.GetSelection()
	if row < 1 || row > len(p.sub.Statuses) {
		return ""
	}
	return p.sub.Statuses[row-1]
}

func (p *statusPage) render() {
	defer p.refreshKeys()
	sub := p.sub
	details := [][2]string{
		{sub.Kind, sub.key() + sub.Store},
		{"Current", widgets.ValueOr(sub.Current, "(none)")},
		{"New", p.selected()},
	}
	if sub.Terminal(sub.Current) {
		details = append(details, [2]string{"Warning", "the " + sub.Kind + " is currently " + sub.Current + ", which is normally final"})
	}
	if p.result != "" {
		details = append(details, [2]string{"Result", p.result})
	}
	rows := widgets.FillList(p.info, details)
	p.info.SetTitle(fmt.Sprintf(" CHANGE %s status%s ", sub.Kind, sub.Store))
	p.box.ResizeItem(p.info, rows+2, 0)

	switch {
	case p.running:
		p.app.SetStatus(p, "[orange]Applying…[-] — <esc> to cancel")
	case p.msg != "":
		p.app.SetStatus(p, p.msg)
	default:
		p.app.SetStatus(p, "[orange]Select the new status[-]")
	}
}

func (p *statusPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case (ev.Key() == tcell.KeyEscape || ev.Rune() == 'q') && p.running:
		p.cancel() // the running request is aborted; its outcome is reported when it returns
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.close()
	case ev.Key() == tcell.KeyEnter:
		switch {
		case p.running || p.done:
		case p.selected() == p.sub.Current:
			p.msg = "[orange]Nothing to change:[-] the " + p.sub.Kind + " already has status " + p.sub.Current
			p.render()
		default:
			p.app.TV.SetFocus(p.input)
		}
	case p.running || p.done:
		// the choice is fixed once applied: swallow navigation
	default:
		return ev
	}
	return nil
}

func (p *statusPage) run() {
	s := p.app.Session
	status := p.selected()
	if status == "" || !s.WritesAllowed() { // re-checked here; the client refuses as well
		return
	}
	apply, reloadWhat := p.sub.Apply, p.sub.ReloadWhat
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.running, p.stale, p.msg = true, true, ""
	p.render()

	go func() {
		previous, version, err := apply(ctx, status)
		cancel()
		p.app.TV.QueueUpdateDraw(func() {
			p.running = false
			switch {
			case err == nil:
				p.done = true
				p.result = fmt.Sprintf("status %s → %s", widgets.ValueOr(previous, "(none)"), status)
				p.msg = "[green]Status changed.[-] " + savedVersion(p.sub.Kind+"/"+p.sub.ID, version)
			case errors.Is(err, orca.ErrOutcomeUnknown):
				// The update was sent but not answered: it may have been applied. Do not offer
				// another attempt on a state nobody knows; <esc> reloads from the store.
				p.done = true
				p.result = fmt.Sprintf("unknown: status may be %s or still %s", status, widgets.ValueOr(previous, "(none)"))
				p.msg = "[red]Outcome unknown:[-] " + tview.Escape(err.Error()) + " — <esc> reloads " + reloadWhat + " to show the actual status"
			default:
				// The store (or the client) said no: nothing was changed, and the page stays
				// usable so another status can be picked or the same one tried again.
				p.msg = "[red]Nothing changed:[-] " + tview.Escape(err.Error()) + " — pick a status to try again, or <esc> to go back"
			}
			p.render()
		})
	}()
}

func (p *statusPage) close() {
	if p.running {
		return // handled in keys: esc cancels a running request first
	}
	if p.stale {
		// The store was changed, may have been, or told us our picture of the resource is out
		// of date: back to the reloaded page that shows it, whatever page this was opened from.
		p.sub.Reload()
		return
	}
	p.app.Pop()
}

// Keys lists what works while changing a status.
func (p *statusPage) Keys() []ui.Key {
	switch {
	case p.running:
		return []ui.Key{{"<esc>", "Cancel request"}}
	case p.done:
		return []ui.Key{{"<esc>", "Back"}}
	}
	return []ui.Key{{"<enter>", "Confirm"}, {"<esc>", "Cancel"}}
}

// refreshKeys updates the header when this page is the visible one: its keys depend on its state.
func (p *statusPage) refreshKeys() {
	if p.app.Top() == ui.Page(p) {
		p.app.RefreshKeys()
	}
}

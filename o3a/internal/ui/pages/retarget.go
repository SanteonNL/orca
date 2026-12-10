package pages

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/orca"
	"o3a/internal/platform"
	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

func init() { retargetAction = openRetarget }

// retargetPage points an existing platform CarePlan of the patient at the ORCA Task of the task
// page it was opened from: the CarePlan's event-basedOn extension is set to that Task, also when
// it references another Task now. Then the Task becomes in-progress and the Task the CarePlan
// referenced before, when it exists in this ORCA store, cancelled.
// The page only gathers the choice and the confirmation; the change is orca.RetargetCarePlan.
type retargetPage struct {
	app *ui.App
	dp  *platformPage // the task page

	box   *tview.Flex
	info  *tview.Table
	table *tview.Table
	input *tview.InputField

	task       *orca.Resource
	candidates []*platform.CarePlan // the patient's CarePlans that do not reference the Task yet
	already    []string             // ids of the CarePlans that do

	ready   bool
	running bool
	done    bool
	applied int
	unknown bool
	steps   []string
	msg     string
}

func openRetarget(dp *platformPage) {
	app, s := dp.app, dp.app.Session
	switch {
	case dp.res.Type != "Task":
		return // only on a task page
	case !s.WritesAllowed():
		app.SetStatus(dp, s.WritesDisabledStatus("Modifying data"))
		return
	case !dp.loader.OK():
		app.SetStatus(dp, "[orange]Platform CarePlans are not loaded; press r to reload first")
		return
	}
	p := &retargetPage{app: app, dp: dp, task: dp.res,
		info: widgets.NewPanel(), table: widgets.NewTable(), input: widgets.NewConfirmInput(tcell.ColorOrange)}
	for _, cp := range dp.all {
		if slices.Contains(cp.TaskIDs, p.task.ID) {
			p.already = append(p.already, cp.ID)
		} else {
			p.candidates = append(p.candidates, cp)
		}
	}
	if len(p.candidates) == 0 {
		app.SetStatus(dp, "[orange]This platform Patient has no CarePlan that could be retargeted to this Task")
		return
	}
	widgets.Accent(p.info, tcell.ColorOrange)
	widgets.Accent(p.table, tcell.ColorOrange)
	widgets.SetKeys(p.table, p.keys)
	p.table.SetSelectionChangedFunc(func(int, int) {
		if p.ready && !p.running && !p.done {
			p.msg = ""
			p.render()
		}
	})
	p.input.SetLabel(fmt.Sprintf(" Type '%s' and press enter to apply: ", s.Phrase("retarget")))
	confirmation{
		Phrase:  func() string { return s.Phrase("retarget") },
		Locked:  func() bool { return p.running || p.done },
		Nothing: "changed",
		Refused: func(msg string) { p.msg = msg; p.render() },
		Run:     p.run,
	}.attach(app, p.input, p.table)

	widgets.SetHeaders(p.table, platform.CarePlanHeaders)
	for i, cp := range p.candidates {
		for c, text := range cp.Columns() {
			p.table.SetCell(i+1, c, widgets.Cell(text, widgets.StatusColor(cp.Status), 50))
		}
	}
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" Retarget which CarePlan to this Task? Platform CarePlans of the patient(%s)[%d] ", s.Env, len(p.candidates))))
	p.table.Select(1, 0)
	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.info, 3, 0, false).
		AddItem(p.table, 0, 1, true).
		AddItem(p.input, 3, 0, false)
	p.ready = true
	app.Push(p)
}

func (p *retargetPage) View() tview.Primitive        { return p.box }
func (p *retargetPage) FocusTarget() tview.Primitive { return p.table }
func (p *retargetPage) Activate()                    { p.render() }
func (p *retargetPage) ShowsContext() bool           { return true }

func (p *retargetPage) Keys() []ui.Key {
	switch {
	case p.running:
		return nil
	case p.done:
		return []ui.Key{{"<esc>", "Back"}}
	}
	return []ui.Key{{"<enter>", "Confirm"}, {"<esc>", "Cancel"}}
}

func (p *retargetPage) selected() *platform.CarePlan {
	row, _ := p.table.GetSelection()
	if row < 1 || row > len(p.candidates) {
		return nil
	}
	return p.candidates[row-1]
}

// problem says why the selected CarePlan cannot be retargeted ("" when it can).
func (p *retargetPage) problem(cp *platform.CarePlan) string {
	if cp != nil && len(cp.TaskIDs) > 1 {
		return fmt.Sprintf("CarePlan/%s references %d Tasks; it is not clear which reference to replace", cp.ID, len(cp.TaskIDs))
	}
	return ""
}

// render shows what will happen (or, after a run, what happened) above the list.
func (p *retargetPage) render() {
	defer p.refreshKeys()
	s := p.app.Session
	details := [][2]string{{"Task", p.task.Key() + " (" + widgets.ValueOr(p.task.Status, "no status") + ")"}}
	if cp := p.selected(); cp != nil {
		details = append(details, [2]string{"CarePlan", carePlanLabel(cp)})
		switch {
		case p.problem(cp) != "":
			details = append(details, [2]string{"Problem", p.problem(cp)})
		case len(cp.TaskIDs) == 1:
			old := cp.TaskIDs[0]
			details = append(details,
				[2]string{"Change", "its event-basedOn: Task/" + old + " → " + p.task.Key()},
				[2]string{"Then", p.thenTask()},
				[2]string{"And", "old Task/" + old + " → cancelled, if it exists in ORCA " + s.Env + "/" + s.Tenant})
		default:
			details = append(details,
				[2]string{"Change", "add event-basedOn → " + p.task.Key() + " (it references no Task now)"},
				[2]string{"Then", p.thenTask()})
		}
	}
	if len(p.already) > 0 {
		details = append(details, [2]string{"Note", "already referencing this Task, and left as they are: CarePlan/" + joinIDs(p.already)})
	}
	for _, step := range p.steps {
		details = append(details, [2]string{"Step", step})
	}
	rows := widgets.FillList(p.info, details)
	p.info.SetTitle(fmt.Sprintf(" RETARGET a platform CarePlan (platform %s + ORCA %s/%s) ", s.Env, s.Env, s.Tenant))
	p.box.ResizeItem(p.info, rows+2, 0)

	switch {
	case p.running:
		p.app.SetStatus(p, "[orange]Applying…")
	case p.msg != "":
		p.app.SetStatus(p, p.msg)
	default:
		p.app.SetStatus(p, "[orange]Select the CarePlan that should reference this Task")
	}
}

func (p *retargetPage) thenTask() string {
	switch {
	case p.task.Status == "in-progress":
		return p.task.Key() + " is already in-progress (left as is)"
	case orca.TerminalTaskStatus(p.task.Status):
		return p.task.Key() + " status " + p.task.Status + " → in-progress   WARNING: the Task is currently " + p.task.Status
	}
	return p.task.Key() + " status " + widgets.ValueOr(p.task.Status, "?") + " → in-progress"
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ", CarePlan/"
		}
		out += id
	}
	return out
}

func (p *retargetPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.close()
	case ev.Key() == tcell.KeyEnter:
		cp := p.selected()
		switch {
		case p.running || p.done || cp == nil:
		case p.problem(cp) != "":
			p.msg = "[red]Cannot retarget:[-] " + tview.Escape(p.problem(cp))
			p.render()
		default:
			p.app.TV.SetFocus(p.input)
		}
	case p.running || p.done:
		// the choice is fixed once a run has started: swallow navigation
	default:
		return ev
	}
	return nil
}

func (p *retargetPage) run() {
	s := p.app.Session
	cp := p.selected()
	if cp == nil || p.problem(cp) != "" || !s.WritesAllowed() { // re-checked here; the clients refuse as well
		return
	}
	platformClient, err := s.Platform()
	if err != nil {
		p.msg = "[red]Nothing changed:[-] " + tview.Escape(err.Error())
		p.render()
		return
	}
	orcaClient, tenant, taskID, carePlanID := s.Orca, s.Tenant, p.task.ID, cp.ID
	patients := slices.Clone(p.dp.patients)
	p.running, p.msg = true, ""
	p.render()

	go func() {
		outcome, err := platform.RetargetCarePlan(context.Background(), orcaClient, platformClient, tenant, taskID, carePlanID, patients)
		p.app.TV.QueueUpdateDraw(func() {
			p.running, p.done = false, true
			p.applied, p.unknown, p.steps = outcome.Applied, outcome.Unknown, outcome.Steps
			switch {
			case err == nil:
				p.msg = "[green]Retargeted.[-] The previous versions stay in the stores' history."
			case errors.Is(err, orca.ErrOutcomeUnknown):
				p.msg = "[red]Outcome unknown:[-] " + tview.Escape(err.Error()) + " — <esc> reloads the ServiceRequest to show the actual state"
			case outcome.Applied == 0:
				p.msg = "[red]Nothing changed:[-] " + tview.Escape(err.Error())
			default:
				p.msg = fmt.Sprintf("[red]Stopped halfway (%d resource(s) updated):[-] %s. Their previous versions stay in the stores' history.",
					outcome.Applied, tview.Escape(err.Error()))
			}
			p.render()
		})
	}()
}

func (p *retargetPage) close() {
	if p.running {
		return // let it finish
	}
	if p.applied > 0 || p.unknown {
		// Tasks and a CarePlan changed (or may have): back to a freshly loaded ServiceRequest page.
		p.dp.sc.backAndReload(p.app)
		return
	}
	p.app.Pop()
}

// refreshKeys updates the header when this page is the visible one: its keys depend on its state.
func (p *retargetPage) refreshKeys() {
	if p.app.Top() == ui.Page(p) {
		p.app.RefreshKeys()
	}
}

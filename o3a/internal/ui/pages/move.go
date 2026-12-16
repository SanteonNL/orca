package pages

import (
	"context"
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/orca"
	"o3a/internal/platform"
	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

func init() { moveAction = openMove }

// movePage moves an event-basedOn extension from one platform CarePlan to another CarePlan of
// the same platform Patient, after which the ORCA Task it references is set to in-progress.
// It only gathers the choices and the confirmation; the move itself is orca.MoveEventBasedOn.
type movePage struct {
	app *ui.App
	dp  *platformPage // the patient or task page it was opened from

	box   *tview.Flex
	info  *tview.Table
	table *tview.Table
	input *tview.InputField

	src     *platform.CarePlan
	targets []*platform.CarePlan
	taskID  string   // the ORCA Task whose extension is being moved ("" while still choosing)
	tasks   []string // set while choosing: the source CarePlan references several Tasks

	ready   bool
	running bool
	done    bool
	applied int // resources updated by the last run
	steps   []string
	msg     string
}

// openMove starts from the CarePlan selected on a patient or task page. On a task page the
// Task is the page's own; on the patient page it is the Task the CarePlan references (asked
// for when it references more than one).
func openMove(dp *platformPage) {
	app, s := dp.app, dp.app.Session
	src := dp.selected()
	switch {
	case !s.WritesAllowed():
		app.SetStatus(dp, s.WritesDisabledStatus("Modifying data"))
		return
	case !dp.loader.OK():
		app.SetStatus(dp, "[orange]Platform CarePlans are not loaded; press r to reload first")
		return
	case src == nil:
		app.SetStatus(dp, "[orange]No platform CarePlan selected, so there is nothing to move")
		return
	}
	tasks := src.TaskIDs
	if dp.taskID != "" {
		tasks = []string{dp.taskID}
	}
	if len(tasks) == 0 {
		app.SetStatus(dp, "[orange]CarePlan/"+src.ID+" has no event-basedOn extension to move")
		return
	}
	var targets []*platform.CarePlan
	for _, cp := range dp.all {
		if cp.ID != src.ID && cp.Patient == src.Patient {
			targets = append(targets, cp)
		}
	}
	if len(targets) == 0 {
		app.SetStatus(dp, "[orange]This platform Patient has no other CarePlan to move the reference to")
		return
	}

	p := &movePage{app: app, dp: dp, src: src, targets: targets,
		info: widgets.NewPanel(), table: widgets.NewTable(), input: widgets.NewConfirmInput(tcell.ColorOrange)}
	widgets.Accent(p.info, tcell.ColorOrange)
	widgets.Accent(p.table, tcell.ColorOrange)
	widgets.SetKeys(p.table, p.keys)
	p.table.SetSelectionChangedFunc(func(int, int) {
		if p.ready && !p.running && !p.done {
			p.render()
		}
	})
	p.input.SetLabel(fmt.Sprintf(" Type '%s' and press enter to apply: ", s.Phrase("move")))
	confirmation{
		Phrase:  func() string { return p.app.Session.Phrase("move") },
		Locked:  func() bool { return p.running || p.done },
		Nothing: "changed",
		Refused: func(msg string) { p.msg = msg; p.render() },
		Run:     p.run,
	}.attach(app, p.input, p.table)
	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.info, 3, 0, false).
		AddItem(p.table, 0, 1, true).
		AddItem(p.input, 3, 0, false)

	if len(tasks) > 1 {
		p.showTaskChoice(tasks)
	} else {
		p.showTargets(tasks[0])
	}
	p.ready = true
	app.Push(p)
}

func (p *movePage) View() tview.Primitive        { return p.box }
func (p *movePage) FocusTarget() tview.Primitive { return p.table }
func (p *movePage) Activate()                    { p.render() }
func (p *movePage) ShowsContext() bool           { return true }

// orcaTaskStatus returns the status of an ORCA Task when it is among the current
// ServiceRequest's related resources, "" otherwise (e.g. a Task of another ServiceRequest).
func (p *movePage) orcaTaskStatus(id string) string {
	for _, r := range p.dp.sc.Rows() {
		if r.Type == "Task" && r.ID == id {
			return r.Status
		}
	}
	return ""
}

// showTaskChoice asks which of the source CarePlan's event-basedOn references to move.
func (p *movePage) showTaskChoice(tasks []string) {
	p.tasks = tasks
	p.table.Clear()
	widgets.SetHeaders(p.table, []string{"ORCA TASK (event-basedOn)", "STATUS"})
	for i, id := range tasks {
		status := widgets.ValueOr(p.orcaTaskStatus(id), "(not part of this ServiceRequest)")
		p.table.SetCell(i+1, 0, tview.NewTableCell(tview.Escape(id)).SetExpansion(1))
		p.table.SetCell(i+1, 1, tview.NewTableCell(tview.Escape(status)).SetExpansion(1))
	}
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" Which Task reference of CarePlan/%s should move? [%d] ", p.src.ID, len(tasks))))
	p.table.Select(1, 0)
}

// showTargets lists the CarePlans the reference to taskID can be moved to.
func (p *movePage) showTargets(taskID string) {
	p.taskID, p.tasks = taskID, nil
	p.table.Clear()
	widgets.SetHeaders(p.table, platform.CarePlanHeaders)
	for i, cp := range p.targets {
		for c, text := range cp.Columns() {
			p.table.SetCell(i+1, c, widgets.Cell(text, widgets.StatusColor(cp.Status), 50))
		}
	}
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" Move to which CarePlan? Other platform CarePlans of Patient/%s(%s)[%d] ",
		p.src.Patient, p.app.Session.Env, len(p.targets))))
	p.table.Select(1, 0)
}

func (p *movePage) target() *platform.CarePlan {
	row, _ := p.table.GetSelection()
	if p.taskID == "" || row < 1 || row > len(p.targets) { // no target while still choosing the Task
		return nil
	}
	return p.targets[row-1]
}

func carePlanLabel(cp *platform.CarePlan) string {
	label := "CarePlan/" + cp.ID + " (" + widgets.ValueOr(cp.Status, "no status")
	if cp.Conditions != "" {
		label += ", " + cp.Conditions
	}
	return label + ")"
}

// render shows what will happen (or, after a run, what happened) above the list.
func (p *movePage) render() {
	defer p.refreshKeys()
	s := p.app.Session
	var details [][2]string
	if p.taskID == "" {
		details = [][2]string{
			{"Move", "one of the event-basedOn references listed below"},
			{"From", carePlanLabel(p.src)},
		}
	} else {
		status := p.orcaTaskStatus(p.taskID)
		then := "Task status " + widgets.ValueOr(status, "(read when applying)") + " → in-progress"
		switch {
		case status == "in-progress":
			then = "Task is already in-progress (left as is)"
		case orca.TerminalTaskStatus(status):
			then += "   WARNING: the Task is currently " + status
		}
		details = [][2]string{
			{"Move", "event-basedOn → Task/" + p.taskID},
			{"From", carePlanLabel(p.src)},
			{"Then", then},
		}
	}
	if t := p.target(); t != nil { // "To" goes between "From" and "Then"
		details = append(details[:2], append([][2]string{{"To", carePlanLabel(t)}}, details[2:]...)...)
	}
	for _, step := range p.steps {
		details = append(details, [2]string{"Step", step})
	}
	rows := widgets.FillList(p.info, details)
	p.info.SetTitle(fmt.Sprintf(" MOVE event-basedOn (platform %s + ORCA %s/%s) ", s.Env, s.Env, s.Tenant))
	p.box.ResizeItem(p.info, rows+2, 0)

	switch {
	case p.running:
		p.app.SetStatus(p, "[orange]Applying…")
	case p.msg != "":
		p.app.SetStatus(p, p.msg)
	case p.taskID == "":
		p.app.SetStatus(p, "[orange]This CarePlan references several Tasks: select the reference to move[-]")
	default:
		p.app.SetStatus(p, "[orange]Select the CarePlan that should reference the Task[-]")
	}
}

func (p *movePage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.close()
	case ev.Key() == tcell.KeyEnter && p.taskID == "":
		if row, _ := p.table.GetSelection(); row >= 1 && row <= len(p.tasks) {
			p.showTargets(p.tasks[row-1])
			p.render()
		}
	case ev.Key() == tcell.KeyEnter:
		if !p.running && !p.done && p.target() != nil {
			p.app.TV.SetFocus(p.input)
		}
	case p.running || p.done:
		// the target is fixed once a run has started: swallow navigation
	default:
		return ev
	}
	return nil
}

func (p *movePage) run() {
	s := p.app.Session
	target := p.target()
	if target == nil || !s.WritesAllowed() { // re-checked here; the clients refuse as well
		return
	}
	platformClient, err := s.Platform()
	if err != nil {
		p.msg = "[red]Nothing changed:[-] " + tview.Escape(err.Error())
		p.render()
		return
	}
	orcaClient, taskID, fromID, toID := s.Orca, p.taskID, p.src.ID, target.ID
	p.running, p.msg = true, ""
	p.render()

	go func() {
		outcome, err := platform.MoveEventBasedOn(context.Background(), orcaClient, platformClient, taskID, fromID, toID)
		p.app.TV.QueueUpdateDraw(func() {
			p.running, p.done = false, true
			p.applied, p.steps = outcome.Applied, outcome.Steps
			switch {
			case err == nil:
				p.msg = "[green]Moved.[-] The previous versions stay in the stores' history."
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

func (p *movePage) close() {
	if p.running {
		return // let it finish
	}
	if p.applied > 0 {
		// The Task and the CarePlans changed: back to a freshly loaded ServiceRequest page.
		p.dp.sc.backAndReload(p.app)
		return
	}
	p.app.Pop()
}

// Keys lists what works while moving an event-basedOn extension.
func (p *movePage) Keys() []ui.Key {
	switch {
	case p.running:
		return nil
	case p.done:
		return []ui.Key{{"<esc>", "Back"}}
	case p.taskID == "":
		return []ui.Key{{"<enter>", "Choose this Task"}, {"<esc>", "Cancel"}}
	}
	return []ui.Key{{"<enter>", "Confirm"}, {"<esc>", "Cancel"}}
}

// refreshKeys updates the header when this page is the visible one: its keys depend on its state.
func (p *movePage) refreshKeys() {
	if p.app.Top() == ui.Page(p) {
		p.app.RefreshKeys()
	}
}

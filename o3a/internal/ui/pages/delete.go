package pages

import (
	"context"
	"fmt"
	"net/url"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/orca"
	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

func init() {
	deleteAction = openDelete
	taskDeleteAction = openTaskDelete
}

// deleteSpec says what a delete plan is about. The page is the same for a whole
// ServiceRequest and for a single Task; what may be deleted is decided in package orca
// (BuildDeletePlan, TaskDeletePlan), never here.
type deleteSpec struct {
	Title    string // what is deleted, e.g. "ServiceRequest/x" or "Task/x and its subtasks"
	BackupID string // suffix of the backup directory
	// Load builds the plan in the background (for plans that query the store first).
	Load func(ctx context.Context) ([]*orca.DeleteItem, error)
	// Deleted is called when the page is left after something was deleted.
	Deleted func()
}

// deletePage shows a delete plan: every resource with what will happen to it, a typed
// confirmation, and afterwards the result per resource. It only ever deletes through the ORCA
// client of the session.
type deletePage struct {
	app    *ui.App
	spec   deleteSpec
	box    *tview.Flex
	table  *tview.Table
	input  *tview.InputField
	loader *ui.Loader

	plan    []*orca.DeleteItem
	hard    bool // hard delete (also removes history); off every time the plan is opened
	running bool
	done    bool
	deleted int
	msg     string // outcome shown in the status line
	closed  bool
}

func openDelete(rel *relatedPage) {
	app, s := rel.app, rel.app.Session
	switch {
	case !s.WritesAllowed():
		app.SetStatus(rel, s.WritesDisabledStatus("Deleting"))
		return
	case rel.loader.Loading:
		app.SetStatus(rel, "[orange]Still loading related resources — try again when the list is complete")
		return
	case rel.loader.Err != "" || len(rel.rows) == 0:
		app.SetStatus(rel, "[red]Related resources are not loaded; press r to reload before deleting")
		return
	}

	client := s.Orca
	p := newDeletePage(app, deleteSpec{
		Title:    "ServiceRequest/" + rel.sr.ID,
		BackupID: rel.sr.ID,
		Deleted: func() {
			// The ServiceRequest (or part of it) is gone: back to a freshly loaded list.
			if list, ok := app.PopToRoot().(*listPage); ok {
				list.Reload()
			}
		},
	})
	p.plan = orca.BuildDeletePlan(rel.rows, client.Base)

	// Tell the user whether the Patient is used by other ServiceRequests before they confirm.
	for _, it := range p.plan {
		if it.Res.Type != "Patient" || !it.Allowed {
			continue
		}
		it.Note = "checking other ServiceRequests… <space> to keep"
		go func() {
			n, err := client.Count(context.Background(), "ServiceRequest?subject="+url.QueryEscape(it.Res.Key()))
			app.TV.QueueUpdateDraw(func() {
				if p.closed {
					return
				}
				switch {
				case err != nil:
					it.Note = "could not check whether other ServiceRequests use it — <space> to keep"
				case n > 1:
					it.Note = fmt.Sprintf("SHARED: subject of %d other ServiceRequest(s) — <space> to keep", n-1)
				default:
					it.Note = "no other ServiceRequest uses it"
				}
				p.render()
			})
		}()
	}
	app.Push(p)
}

// openTaskDelete starts deleting one ORCA Task from a ServiceRequest's page. The Task and all
// Tasks that are partOf it go together; see orca.TaskDeletePlan.
func openTaskDelete(rel *relatedPage, task *orca.Resource) {
	app, s := rel.app, rel.app.Session
	switch {
	case !s.WritesAllowed():
		app.SetStatus(rel, s.WritesDisabledStatus("Deleting"))
		return
	case task == nil || task.Type != "Task" || task.Raw == nil:
		app.SetStatus(rel, "[orange]Select a Task in the list to delete it[-]")
		return
	}
	client, id := s.Orca, task.ID
	p := newDeletePage(app, deleteSpec{
		Title:    "Task/" + id + " and its subtasks",
		BackupID: "task_" + id,
		Load:     func(ctx context.Context) ([]*orca.DeleteItem, error) { return orca.TaskDeletePlan(ctx, client, id) },
		Deleted: func() {
			rel.context().backAndReload(app) // the ServiceRequest page no longer matches the store
		},
	})
	app.Push(p)
	p.load()
}

func newDeletePage(app *ui.App, spec deleteSpec) *deletePage {
	p := &deletePage{app: app, spec: spec, table: widgets.NewTable(), input: widgets.NewConfirmInput(tcell.ColorOrangeRed)}
	p.loader = ui.NewLoader(app, p.render)
	widgets.Accent(p.table, tcell.ColorOrangeRed)
	widgets.SetKeys(p.table, p.keys)
	confirmation{
		Phrase:  p.phrase,
		Locked:  func() bool { return p.running || p.done },
		Nothing: "deleted",
		Refused: func(msg string) { p.msg = msg; p.render() },
		Run:     p.run,
	}.attach(app, p.input, p.table)
	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.table, 0, 1, true).
		AddItem(p.input, 3, 0, false)
	p.table.Select(1, 0)
	return p
}

// load builds the plan with spec.Load, for plans that are read from the store.
func (p *deletePage) load() {
	p.plan = nil
	p.loader.Start(func(ctx context.Context, post func(func())) error {
		plan, err := p.spec.Load(ctx)
		if err != nil {
			return err
		}
		post(func() { p.plan = plan })
		return nil
	})
}

func (p *deletePage) View() tview.Primitive        { return p.box }
func (p *deletePage) FocusTarget() tview.Primitive { return p.table }
func (p *deletePage) Activate()                    { p.render() }
func (p *deletePage) Close()                       { p.closed = true; p.loader.Stop() }

// phrase is what must be typed to start deleting. Hard deletes and protected environments
// each make it more explicit: "delete", "hard delete", "delete prd", "hard delete prd"; a hard
// delete without backupDir adds " without backup".
func (p *deletePage) phrase() string {
	if p.hard {
		return p.app.Session.IrreversiblePhrase("hard delete")
	}
	return p.app.Session.Phrase("delete")
}

func (p *deletePage) keys(ev *tcell.EventKey) *tcell.EventKey {
	editable := !p.running && !p.done && p.loader.OK() && len(p.plan) > 0
	switch {
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.close()
	case (ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR) && p.spec.Load != nil:
		if !p.running && !p.done {
			p.load()
		}
	case ev.Rune() == ' ':
		row, _ := p.table.GetSelection()
		if row >= 1 && row <= len(p.plan) && editable {
			if it := p.plan[row-1]; it.Allowed && !it.Locked {
				it.Delete = !it.Delete
				orca.SyncFollowers(p.plan) // a QuestionnaireResponse follows the Tasks referencing it
				p.msg = ""                 // show the new count again
				p.render()
			}
		}
	case ev.Key() == tcell.KeyEnter:
		if editable {
			p.app.TV.SetFocus(p.input)
		}
	case ev.Rune() == 'h':
		if editable {
			p.hard = !p.hard
			p.msg = ""
			p.render()
		}
	case ev.Key() == tcell.KeyCtrlD || ev.Key() == tcell.KeyCtrlT:
		// swallow: no nested delete
	default:
		return ev
	}
	return nil
}

func (p *deletePage) run() {
	s := p.app.Session
	if !s.WritesAllowed() { // re-checked here; the client refuses as well
		return
	}
	items := orca.DeleteOrder(p.plan)
	// Always the ORCA client: this page has no way to reach the platform store.
	client, env, tenant, srID, root, hard := s.Orca, s.Env, s.Tenant, p.spec.BackupID, s.BackupRoot, p.hard
	// Only a hard delete removes what the store's history would otherwise keep, so only a hard
	// delete keeps a copy, and only in the configured backupDir.
	keep := hard && root != ""
	p.running, p.msg = true, ""
	p.render()

	go func() {
		update := func(f func()) { p.app.TV.QueueUpdateDraw(func() { f(); p.render() }) }

		kept := "" // what the result says about the deleted data
		switch {
		case keep:
			dir, err := orca.WriteBackup(root, env, tenant, srID, items)
			if err != nil {
				update(func() {
					p.running, p.done = false, true
					p.msg = "[red]Nothing deleted:[-] could not write backup: " + tview.Escape(err.Error())
				})
				return
			}
			kept = "Backup: " + dir
		case hard:
			kept = "No backup was kept."
		default:
			kept = "The deleted versions stay in the store's history."
		}
		failed := ""
		for _, it := range items {
			if failed != "" {
				update(func() { it.Result = "not attempted" })
				continue
			}
			err := client.Delete(context.Background(), it.Res.Type, it.Res.ID, hard)
			update(func() {
				if err != nil {
					it.Result = "FAILED: " + err.Error()
				} else {
					it.Result = "deleted"
					p.deleted++
				}
			})
			if err != nil {
				failed = it.Res.Key()
			}
		}
		update(func() {
			p.running, p.done = false, true
			if failed != "" {
				p.msg = fmt.Sprintf("[red]Stopped at %s:[-] %d of %d deleted. %s", failed, p.deleted, len(items), kept)
			} else {
				kind := "Deleted"
				if hard {
					kind = "Hard deleted"
				}
				p.msg = fmt.Sprintf("[green]%s %d resource(s).[-] %s", kind, p.deleted, kept)
			}
		})
	}()
}

func (p *deletePage) close() {
	if p.running {
		return // let it finish; a half-shown result is worse than waiting
	}
	if p.deleted > 0 {
		p.spec.Deleted()
		return
	}
	p.app.Pop()
}

func (p *deletePage) render() {
	defer p.refreshKeys()
	s := p.app.Session
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, []string{"TYPE", "ID", "STATUS", "ACTION", "NOTE / RESULT"})
	toDelete := 0
	for i, it := range p.plan {
		action, color := "keep", tcell.ColorGray
		if it.Delete {
			action, color = "DELETE", tcell.ColorOrangeRed
			toDelete++
		}
		if it.Locked {
			action += " (fixed)"
		}
		if !it.Allowed {
			it.Delete = false // belt and braces: never show or run a delete for a disallowed resource
			action = "keep (fixed)"
		}
		note := it.Note
		if it.Result != "" {
			note = it.Result
			if it.Result == "deleted" {
				color = tcell.ColorGreen
			}
		}
		for c, text := range []string{it.Res.Columns()[0], it.Res.ID, it.Res.Status, action, note} {
			p.table.SetCell(i+1, c, widgets.Cell(text, color, 80))
		}
	}
	widgets.ClampSelect(p.table, selected, len(p.plan))
	verb, how := "DELETE", "deleted"
	if p.hard {
		verb, how = "HARD DELETE", "HARD deleted (history removed too, cannot be restored in the store)"
		if !s.KeepsBackups() {
			how += " and no backup is kept"
		}
	}
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" %s %s from ORCA %s/%s ", verb, p.spec.Title, s.Env, s.Tenant)))
	if !p.running && !p.done {
		p.input.SetLabel(fmt.Sprintf(" Type '%s' and press enter to delete: ", p.phrase()))
	}

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus())
	case p.loader.Loading:
		p.app.SetStatus(p, "[orange]Reading the Task, its subtasks and their QuestionnaireResponses…[-] — <esc> to cancel")
	case p.running:
		p.app.SetStatus(p, fmt.Sprintf("[orange]Deleting… %d done", p.deleted))
	case p.done:
		p.app.SetStatus(p, p.msg)
	case p.msg != "":
		p.app.SetStatus(p, p.msg)
	default:
		p.app.SetStatus(p, fmt.Sprintf("[red]%d resource(s) will be %s[-]", toDelete, how))
	}
}

// Keys lists what works in a delete plan at this moment.
func (p *deletePage) Keys() []ui.Key {
	if p.running {
		return nil // nothing can be done until it finished
	}
	if p.done {
		return []ui.Key{{"<esc>", "Back"}}
	}
	var keys []ui.Key
	for _, it := range p.plan {
		if it.Allowed && !it.Locked {
			keys = append(keys, ui.Key{"<space>", "Keep / delete"})
			break
		}
	}
	keys = append(keys, ui.Key{"<h>", "Hard delete on/off"}, ui.Key{"<enter>", "Confirm"})
	if p.spec.Load != nil {
		keys = append(keys, ui.Key{"<r>", "Reload"})
	}
	return append(keys, ui.Key{"<esc>", "Cancel"})
}

// refreshKeys updates the header when this page is the visible one: its keys depend on its state.
func (p *deletePage) refreshKeys() {
	if p.app.Top() == ui.Page(p) {
		p.app.RefreshKeys()
	}
}

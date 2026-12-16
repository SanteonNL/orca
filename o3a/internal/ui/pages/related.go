package pages

import (
	"context"
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/orca"
	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

// relatedPage is the page of one ServiceRequest: its details in the shell's context panel and
// below it every related resource (Tasks, subtasks, and what those reference).
type relatedPage struct {
	app    *ui.App
	sr     *orca.ServiceRequest
	table  *tview.Table
	loader *ui.Loader
	rows   []*orca.Resource
}

func openRelated(app *ui.App, sr *orca.ServiceRequest) {
	p := &relatedPage{app: app, sr: sr, table: widgets.NewTable()}
	p.loader = ui.NewLoader(app, p.render)
	p.table.SetSelectedFunc(func(int, int) { p.open() })
	widgets.SetKeys(p.table, p.keys)

	// The ServiceRequest panel stays above this page and every page opened from it.
	app.SetContext(p, fmt.Sprintf(" ServiceRequest/%s ", sr.ID), sr.Details())
	app.Push(p)
	p.load()
}

func (p *relatedPage) View() tview.Primitive        { return p.table }
func (p *relatedPage) FocusTarget() tview.Primitive { return p.table }
func (p *relatedPage) Activate()                    { p.render() }
func (p *relatedPage) Close()                       { p.loader.Stop() }
func (p *relatedPage) ShowsContext() bool           { return true }

func (p *relatedPage) load() {
	client, sr := p.app.Session.Orca, p.sr
	p.rows = nil
	p.loader.Start(func(ctx context.Context, post func(func())) error {
		rows, err := orca.Related(ctx, client, sr)
		if err != nil {
			return err
		}
		post(func() { p.rows = rows })
		return nil
	})
}

func (p *relatedPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape && p.loader.Loading:
		p.loader.Cancel() // first esc only stops the in-flight request; a second one goes back
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	case ev.Key() == tcell.KeyCtrlD:
		if deleteAction != nil {
			deleteAction(p)
		}
	case ev.Key() == tcell.KeyCtrlT:
		if taskDeleteAction != nil && p.loader.OK() {
			selected, _ := widgets.SelectedRef[*orca.Resource](p.table)
			taskDeleteAction(p, selected)
		}
	case ev.Rune() == 's':
		if taskStatusAction != nil && p.loader.OK() {
			selected, _ := widgets.SelectedRef[*orca.Resource](p.table)
			taskStatusAction(p.app, p.context(), selected, p)
		}
	case ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR:
		p.load()
	case ev.Rune() == 'd':
		if r, ok := widgets.SelectedRef[*orca.Resource](p.table); ok && r.Raw != nil {
			showJSON(p.app, r.Key()+p.app.Session.OrcaLabel(), r.Raw)
		}
	case ev.Rune() == 'h' || ev.Rune() == 'a':
		r, ok := widgets.SelectedRef[*orca.Resource](p.table)
		if ok {
			handleHistoryKeys(p.app, p, ev, orcaRef(r), true)
		}
	default:
		return ev
	}
	return nil
}

// context is what pages opened from here may know about this ServiceRequest.
func (p *relatedPage) context() srContext {
	return srContext{SR: p.sr, Rows: func() []*orca.Resource { return p.rows }, Reload: p.load, Page: p}
}

// open handles <enter>: a resource type with a registered page opens it, anything else its JSON.
func (p *relatedPage) open() {
	r, ok := widgets.SelectedRef[*orca.Resource](p.table)
	if !ok || r.Raw == nil {
		return
	}
	if o := openers[r.Type]; o != nil {
		o(p.app, p.context(), r)
		return
	}
	showJSON(p.app, r.Key()+p.app.Session.OrcaLabel(), r.Raw)
}

func (p *relatedPage) render() {
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, orca.RelHeaders)
	for i, r := range p.rows {
		for c, text := range r.Columns() {
			cell := widgets.Cell(text, widgets.StatusColor(r.Status), 50)
			if c == 0 {
				cell.SetReference(r)
			}
			p.table.SetCell(i+1, c, cell)
		}
	}
	widgets.ClampSelect(p.table, selected, len(p.rows))
	count := len(orca.Unique(p.rows)) // a Questionnaire listed under several Tasks counts once
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" Related resources[%d] ", count)))

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus())
	case p.loader.Loading:
		p.app.SetStatus(p, "[orange]Loading related resources…[-] — <esc> to cancel")
	default:
		p.app.SetStatus(p, fmt.Sprintf("[green]%d related resources[-]", count))
	}
}

// Keys lists what works on a ServiceRequest's page; the modifying keys only where writes are allowed.
func (p *relatedPage) Keys() []ui.Key {
	keys := []ui.Key{
		{"<enter>", "Open"},
		{"<d>", "View JSON"},
		{"<r>", "Reload"},
		{"<esc>", "Back"},
		{"<h>", "History"},
		{"<a>", "Audit trail"},
	}
	if p.app.Session.WritesAllowed() {
		keys = append(keys,
			ui.Key{"<s>", "Task status"},
			ui.Key{"<ctrl-t>", "Delete Task"},
			ui.Key{"<ctrl-d>", "Delete ServiceRequest"})
	}
	return keys
}

package pages

import (
	"context"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/fhir"
	"o3a/internal/orca"
	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

// resourceRef names one resource in one of the two stores. It is what the history and the
// audit trail are asked for, from whatever page the resource is shown on.
type resourceRef struct {
	Type, ID string
	Platform bool // the platform store instead of the ORCA store
}

func (r resourceRef) key() string { return r.Type + "/" + r.ID }

func orcaRef(r *orca.Resource) resourceRef { return resourceRef{Type: r.Type, ID: r.ID} }

// client returns the store the resource lives in, and its label for titles.
func (r resourceRef) client(app *ui.App) (*fhir.Client, string, error) {
	if r.Platform {
		c, err := app.Session.Platform()
		return c, app.Session.PlatformLabel(), err
	}
	return app.Session.Orca, app.Session.OrcaLabel(), nil
}

// historyKeys are the two keys every page showing a resource shares.
var historyKeys = []ui.Key{{"<h>", "History"}, {"<a>", "Audit trail"}}

// handleHistoryKeys opens the history (<h>) or the audit trail (<a>) of ref and reports
// whether the key was one of those. ok is false when the page has no resource to offer.
func handleHistoryKeys(app *ui.App, from ui.Page, ev *tcell.EventKey, ref resourceRef, ok bool) bool {
	if ev.Rune() != 'h' && ev.Rune() != 'a' {
		return false
	}
	if !ok || ref.Type == "" || ref.ID == "" {
		return true // nothing selected: swallow the key
	}
	client, label, err := ref.client(app)
	if err != nil {
		app.SetStatus(from, "[red]"+tview.Escape(err.Error()))
		return true
	}
	if ev.Rune() == 'h' {
		openHistory(app, client, ref, label)
	} else {
		openAudit(app, client, ref, label)
	}
	return true
}

// ---------- history ----------

// historyPage lists the versions of one resource, newest first. <enter> shows what a version
// changed compared with the one before it.
type historyPage struct {
	app    *ui.App
	client *fhir.Client
	ref    resourceRef
	label  string
	table  *tview.Table
	loader *ui.Loader
	rows   []*orca.Version
}

func openHistory(app *ui.App, client *fhir.Client, ref resourceRef, label string) {
	p := &historyPage{app: app, client: client, ref: ref, label: label, table: widgets.NewTable()}
	p.loader = ui.NewLoader(app, p.render)
	p.table.SetSelectedFunc(func(int, int) { p.diff() })
	widgets.SetKeys(p.table, p.keys)
	app.Push(p)
	p.load()
}

func (p *historyPage) View() tview.Primitive        { return p.table }
func (p *historyPage) FocusTarget() tview.Primitive { return p.table }
func (p *historyPage) Activate()                    { p.render() }
func (p *historyPage) Close()                       { p.loader.Stop() }
func (p *historyPage) ShowsContext() bool           { return true }
func (p *historyPage) Keys() []ui.Key {
	return []ui.Key{{"<enter>", "What changed"}, {"<d>", "View JSON"}, {"<r>", "Reload"}, {"<esc>", "Back"}}
}

func (p *historyPage) load() {
	client, ref := p.client, p.ref
	p.rows = nil
	p.loader.Start(func(ctx context.Context, post func(func())) error {
		rows, err := orca.History(ctx, client, ref.Type, ref.ID)
		if err != nil {
			return err
		}
		post(func() { p.rows = rows })
		return nil
	})
}

func (p *historyPage) selected() (int, *orca.Version) {
	row, _ := p.table.GetSelection()
	if row < 1 || row > len(p.rows) {
		return -1, nil
	}
	return row - 1, p.rows[row-1]
}

// diff shows what the selected version changed compared with the version before it.
func (p *historyPage) diff() {
	i, v := p.selected()
	if v == nil {
		return
	}
	title := fmt.Sprintf("%s version %s%s", p.ref.key(), v.VersionID, p.label)
	details := [][2]string{{"Version", v.VersionID}, {"Change", v.Change}, {"When", v.When}}
	spec := detailTable{Title: title, What: "Changed elements", Headers: orca.DiffHeaders, Raw: v.Raw}
	switch {
	case v.Deleted:
		details = append(details, [2]string{"Note", "this version is the deletion: the resource has no content here"})
	case i+1 < len(p.rows) && !p.rows[i+1].Deleted:
		older := p.rows[i+1]
		details = append(details, [2]string{"Compared with", "version " + older.VersionID + " (" + older.When + ")"})
		for _, c := range orca.Diff(older.Raw, v.Raw) {
			spec.Rows = append(spec.Rows, c.Columns())
		}
	default:
		details = append(details, [2]string{"Compared with", "nothing: this is the first version (or the one before was a deletion)"})
		for _, c := range orca.Diff(nil, v.Raw) {
			spec.Rows = append(spec.Rows, c.Columns())
		}
	}
	spec.Details = details
	openDetailTable(p.app, spec)
}

func (p *historyPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape && p.loader.Loading:
		p.loader.Cancel()
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	case ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR:
		p.load()
	case ev.Rune() == 'd':
		if _, v := p.selected(); v != nil {
			showJSON(p.app, fmt.Sprintf("%s version %s%s", p.ref.key(), v.VersionID, p.label), v.Raw)
		}
	default:
		return ev
	}
	return nil
}

func (p *historyPage) render() {
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, orca.HistoryHeaders)
	for i, v := range p.rows {
		color := widgets.StatusColor(v.Status)
		if v.Deleted {
			color = tcell.ColorOrangeRed
		}
		for c, text := range v.Columns() {
			p.table.SetCell(i+1, c, widgets.Cell(text, color, 70))
		}
	}
	widgets.ClampSelect(p.table, selected, len(p.rows))
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" History of %s%s[%d] ", p.ref.key(), p.label, len(p.rows))))

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus())
	case p.loader.Loading:
		p.app.SetStatus(p, "[orange]Loading the history…[-] — <esc> to cancel")
	default:
		p.app.SetStatus(p, fmt.Sprintf("[green]%d version(s), newest first[-]", len(p.rows)))
	}
}

// ---------- audit trail ----------

// auditLimit is how many AuditEvents an audit trail loads at most: a much-read resource can
// have a great many, and the newest are the interesting ones.
const auditLimit = 1000

// auditPage lists the AuditEvents that mention one resource: who read or changed it, when.
type auditPage struct {
	app    *ui.App
	client *fhir.Client
	ref    resourceRef
	label  string
	table  *tview.Table
	loader *ui.Loader
	rows   []*orca.Resource
	more   bool // the store has more than auditLimit
}

func openAudit(app *ui.App, client *fhir.Client, ref resourceRef, label string) {
	p := &auditPage{app: app, client: client, ref: ref, label: label, table: widgets.NewTable()}
	p.loader = ui.NewLoader(app, p.render)
	p.table.SetSelectedFunc(func(int, int) { p.showJSON() })
	widgets.SetKeys(p.table, p.keys)
	app.Push(p)
	p.load()
}

func (p *auditPage) View() tview.Primitive        { return p.table }
func (p *auditPage) FocusTarget() tview.Primitive { return p.table }
func (p *auditPage) Activate()                    { p.render() }
func (p *auditPage) Close()                       { p.loader.Stop() }
func (p *auditPage) ShowsContext() bool           { return true }
func (p *auditPage) Keys() []ui.Key {
	return []ui.Key{{"<enter>", "View JSON"}, {"<r>", "Reload"}, {"<esc>", "Back"}}
}

func (p *auditPage) load() {
	client, ref := p.client, p.ref
	p.rows, p.more = nil, false
	p.loader.Start(func(ctx context.Context, post func(func())) error {
		have := 0
		for url := orca.FirstResourcePage(client, orca.AuditTrailQuery(ref.Type, ref.ID)); url != ""; {
			events, next, err := orca.ResourcePage(ctx, client, url)
			if err != nil {
				return err
			}
			have += len(events)
			more := have >= auditLimit && next != ""
			if more {
				next = ""
			}
			post(func() { p.rows, p.more = append(p.rows, events...), more })
			url = next
		}
		return nil
	})
}

func (p *auditPage) showJSON() {
	if r, ok := widgets.SelectedRef[*orca.Resource](p.table); ok {
		showJSON(p.app, r.Key()+p.label, r.Raw)
	}
}

func (p *auditPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape && p.loader.Loading:
		p.loader.Cancel()
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	case ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR:
		p.load()
	case ev.Rune() == 'd':
		p.showJSON()
	default:
		return ev
	}
	return nil
}

func (p *auditPage) render() {
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, orca.AuditHeaders)
	for i, r := range p.rows {
		cells := r.AuditColumns()
		color := tcell.ColorWhite
		if strings.HasSuffix(cells[3], "failure") {
			color = tcell.ColorOrangeRed
		}
		for c, text := range cells {
			cell := widgets.Cell(text, color, 60)
			if c == 0 {
				cell.SetReference(r)
			}
			p.table.SetCell(i+1, c, cell)
		}
	}
	widgets.ClampSelect(p.table, selected, len(p.rows))
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" Audit trail of %s%s[%d] ", p.ref.key(), p.label, len(p.rows))))

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus())
	case p.loader.Loading:
		p.app.SetStatus(p, fmt.Sprintf("[orange]Loading audit events… %d so far[-] — <esc> to cancel", len(p.rows)))
	case len(p.rows) == 0:
		p.app.SetStatus(p, "[orange]The store has no audit events that mention this resource[-]")
	case p.more:
		p.app.SetStatus(p, fmt.Sprintf("[orange]The newest %d audit events; the store has more[-]", len(p.rows)))
	default:
		p.app.SetStatus(p, fmt.Sprintf("[green]%d audit event(s), newest first[-]", len(p.rows)))
	}
}

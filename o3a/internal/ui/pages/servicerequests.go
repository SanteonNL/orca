package pages

import (
	"context"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/orca"
	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

// listPage is the root page: every ServiceRequest of the store, newest first, with a filter.
type listPage struct {
	app    *ui.App
	box    *tview.Flex
	table  *tview.Table
	filter *widgets.Filter
	loader *ui.Loader

	rows       []*orca.ServiceRequest
	filterText string
}

func newListPage(app *ui.App) *listPage {
	p := &listPage{app: app, table: widgets.NewTable()}
	p.loader = ui.NewLoader(app, p.render)
	p.table.SetSelectedFunc(func(int, int) {
		if sr, ok := widgets.SelectedRef[*orca.ServiceRequest](p.table); ok {
			openRelated(app, sr)
		}
	})
	widgets.SetKeys(p.table, p.keys)

	p.filter, p.box = widgets.NewFilter(app.TV, p.table, func(text string) {
		p.filterText = text
		p.render()
	})

	switch s := app.Session; {
	case s.Orca != nil:
		p.Reload()
	case s.ConnectErr != nil:
		p.loader.Fail(s.ConnectErr.Error())
	default:
		p.render() // not connected yet: an empty table behind the environment picker
	}
	return p
}

func (p *listPage) View() tview.Primitive        { return p.box }
func (p *listPage) FocusTarget() tview.Primitive { return p.table }
func (p *listPage) Activate()                    { p.render() }
func (p *listPage) Close()                       { p.loader.Stop() }

// Reload (re)fetches every ServiceRequest, page by page, filling the table as pages arrive.
func (p *listPage) Reload() {
	client := p.app.Session.Orca
	if client == nil {
		return
	}
	p.rows = nil
	p.loader.Start(func(ctx context.Context, post func(func())) error {
		for url := orca.FirstServiceRequestPage(client); url != ""; {
			items, next, err := orca.ServiceRequestPage(ctx, client, url)
			if err != nil {
				return err
			}
			post(func() { p.rows = append(p.rows, items...) })
			url = next
		}
		return nil
	})
}

func (p *listPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Rune() == 'q':
		p.app.Stop()
	case ev.Rune() == '/':
		p.filter.Open()
	case ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR:
		p.Reload()
	case ev.Rune() == 'c':
		p.app.PickEnv()
	case ev.Rune() == 'd':
		if sr, ok := widgets.SelectedRef[*orca.ServiceRequest](p.table); ok {
			showJSON(p.app, "ServiceRequest/"+sr.ID+p.app.Session.OrcaLabel(), sr.Raw)
		}
	case ev.Key() == tcell.KeyEscape:
		if p.loader.Loading { // first esc stops the in-flight request; rows loaded so far stay
			p.loader.Cancel()
		} else {
			p.filter.SetText("")
		}
	case listKeys[ev.Rune()] != nil && p.app.Session.Orca != nil:
		listKeys[ev.Rune()](p.app)
	default:
		return ev
	}
	return nil
}

func (p *listPage) render() {
	s := p.app.Session
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, orca.SRHeaders)

	needle := strings.ToLower(p.filterText)
	shown, missing := 0, 0
	for _, sr := range p.rows {
		if sr.MissingLink() {
			missing++
		}
	}
	for _, sr := range p.rows {
		if needle != "" && !strings.Contains(sr.Search, needle) {
			continue
		}
		shown++
		for c, text := range sr.Columns() {
			cell := widgets.Cell(text, widgets.StatusColor(sr.Status), 40)
			if c == orca.SRLinkColumn && sr.MissingLink() {
				cell.SetTextColor(tcell.ColorOrangeRed) // the warning stands out whatever the row colour
			}
			if c == 0 {
				cell.SetReference(sr)
			}
			p.table.SetCell(shown, c, cell)
		}
	}
	widgets.ClampSelect(p.table, selected, shown)

	title := fmt.Sprintf(" ServiceRequests(%s/%s)[%d] ", s.Env, s.Tenant, shown)
	if s.Orca == nil {
		title = " ServiceRequests "
	}
	if p.filterText != "" {
		title += fmt.Sprintf("</%s> ", p.filterText)
	}
	p.table.SetTitle(tview.Escape(title))

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus()+fmt.Sprintf(" (%d ServiceRequests loaded)", len(p.rows)))
	case p.loader.Loading:
		p.app.SetStatus(p, fmt.Sprintf("[orange]Loading… %d ServiceRequests so far[-] — <esc> to cancel", len(p.rows)))
	case s.Orca != nil:
		status := fmt.Sprintf("[green]%d ServiceRequests loaded[-]", len(p.rows))
		if missing > 0 {
			status += fmt.Sprintf(" — [orangered]⚠ %d without encounter or workflow id[-]", missing)
		}
		p.app.SetStatus(p, status)
	default:
		p.app.SetStatus(p, "")
	}
}

// Keys lists what works on the ServiceRequest list.
func (p *listPage) Keys() []ui.Key {
	s := p.app.Session
	if s.Orca == nil { // nothing opened yet
		return []ui.Key{{"<c>", "Choose env/tenant"}, {"<q>", "Quit"}}
	}
	keys := []ui.Key{
		{"<enter>", "Open"},
		{"<d>", "View JSON"},
		{"</>", "Filter"},
		{"<r>", "Reload"},
		{"<esc>", "Cancel / clear"},
		{"<c>", "Switch env/tenant"},
		{"<b>", "Browse all resources"},
	}
	if s.PurgeAllowed() {
		keys = append(keys, ui.Key{"<x>", "Deleted patients"})
	}
	return append(keys, ui.Key{"<q>", "Quit"})
}

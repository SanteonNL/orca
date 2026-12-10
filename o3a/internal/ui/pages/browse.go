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

// The resource browser: a second top-level view next to the ServiceRequest (enrollment) list.
// It walks a whole store top-down: the ORCA store of the open tenant or, toggled with <tab> on
// the first page, the platform store of the open environment. It walks it along the hierarchy defined in orca/hierarchy.go:
//
//	browseRootsPage     the top-level resource types
//	browseListPage      the resources of one type, or one group of children of a resource
//	browseResourcePage  one resource: its details, what hangs under it, and what it points at
//
// It is read-only and knows no resource type: everything type-specific comes from package orca.

func init() { listKeys['b'] = openBrowseRoots }

// ---------- the top-level types ----------

// browseStore is the store being browsed: the ORCA store of the open tenant, or the platform
// store of the open environment. The pages below the top-level one keep the store they were
// opened for.
type browseStore struct {
	client   *fhir.Client
	label    string // for titles, e.g. " (ORCA act/fxc)" or " (platform act)"
	platform bool
}

func (st browseStore) ref(r *orca.Resource) resourceRef {
	return resourceRef{Type: r.Type, ID: r.ID, Platform: st.platform}
}

func orcaStore(app *ui.App) browseStore {
	return browseStore{client: app.Session.Orca, label: app.Session.OrcaLabel()}
}

type browseRootsPage struct {
	app    *ui.App
	store  browseStore
	table  *tview.Table
	counts map[string]string // type -> number of resources, "…" while counting
	gen    int               // counts of an earlier store or recount are ignored
	notice string            // an error for the status line, kept until the next action
	closed bool
}

func openBrowseRoots(app *ui.App) {
	p := &browseRootsPage{app: app, store: orcaStore(app), table: widgets.NewTable(), counts: map[string]string{}}
	p.table.SetSelectedFunc(func(row, _ int) {
		if row >= 1 && row <= len(orca.RootTypes) {
			t := orca.RootTypes[row-1].Type
			openBrowseList(app, p.store, t, t, t)
		}
	})
	widgets.SetKeys(p.table, p.keys)
	app.Push(p)
	p.count()
}

func (p *browseRootsPage) View() tview.Primitive        { return p.table }
func (p *browseRootsPage) FocusTarget() tview.Primitive { return p.table }
func (p *browseRootsPage) Activate()                    { p.render() }
func (p *browseRootsPage) Close()                       { p.closed = true }

// count asks the store how many resources each top-level type has.
func (p *browseRootsPage) count() {
	p.notice = ""
	client := p.store.client
	p.gen++
	gen := p.gen
	for _, root := range orca.RootTypes {
		p.counts[root.Type] = "…"
		go func() {
			n, err := client.Count(context.Background(), root.Type)
			p.app.TV.QueueUpdateDraw(func() {
				if p.closed || gen != p.gen {
					return
				}
				p.counts[root.Type] = fmt.Sprint(n)
				if err != nil {
					p.counts[root.Type] = "?"
				}
				p.render()
			})
		}()
	}
	p.render()
}

func (p *browseRootsPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	case ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR:
		p.count()
	case ev.Key() == tcell.KeyTab:
		p.toggleStore()
	default:
		return ev
	}
	return nil
}

// toggleStore switches between the ORCA store of the open tenant and the platform store of the
// open environment. Browsing is read-only in both.
func (p *browseRootsPage) toggleStore() {
	if p.store.platform {
		p.store = orcaStore(p.app)
	} else {
		client, err := p.app.Session.Platform()
		if err != nil {
			// render shows it, so counts that finish later do not overwrite it
			p.notice = "[red]" + tview.Escape(err.Error())
			p.render()
			return
		}
		p.store = browseStore{client: client, label: p.app.Session.PlatformLabel(), platform: true}
	}
	p.count()
	p.app.RefreshKeys()
}

func (p *browseRootsPage) render() {
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, []string{"RESOURCE TYPE", "COUNT", "WHAT"})
	for i, root := range orca.RootTypes {
		p.table.SetCell(i+1, 0, widgets.Cell(root.Type, tcell.ColorWhite, 30))
		p.table.SetCell(i+1, 1, widgets.Cell(p.counts[root.Type], tcell.ColorLightSkyBlue, 12))
		p.table.SetCell(i+1, 2, widgets.Cell(root.What, tcell.ColorGray, 90))
	}
	widgets.ClampSelect(p.table, selected, len(orca.RootTypes))
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" Browse FHIR resources%s ", p.store.label)))
	if p.notice != "" {
		p.app.SetStatus(p, p.notice)
	} else {
		p.app.SetStatus(p, "[green]Top-level resource types[-] of the "+p.storeName())
	}
}

func (p *browseRootsPage) storeName() string {
	if p.store.platform {
		return "platform store"
	}
	return "ORCA store"
}

// ---------- a list of resources ----------

// browsePageSize is how many resources a list loads before it waits for <m>: some types
// (AuditEvent, Observation) can hold far more than anyone wants to page through unasked.
const browsePageSize = 1000

type browseListPage struct {
	app    *ui.App
	store  browseStore
	path   string // breadcrumb, e.g. "Patient/p2 › ServiceRequest"
	title  string
	query  string // "Patient" or "Task?focus=ServiceRequest%2Fx"
	box    *tview.Flex
	table  *tview.Table
	filter *widgets.Filter
	loader *ui.Loader

	rows       []*orca.Resource
	next       string // the page to continue with when more was held back
	limit      int
	filterText string
}

func openBrowseList(app *ui.App, store browseStore, path, title, query string) {
	p := &browseListPage{app: app, store: store, path: path, title: title, query: query, table: widgets.NewTable()}
	p.loader = ui.NewLoader(app, p.render)
	p.table.SetSelectedFunc(func(int, int) {
		if r, ok := widgets.SelectedRef[*orca.Resource](p.table); ok {
			openBrowseResource(app, p.store, p.path, r)
		}
	})
	widgets.SetKeys(p.table, p.keys)
	p.filter, p.box = widgets.NewFilter(app.TV, p.table, func(text string) {
		p.filterText = text
		p.render()
	})
	app.Push(p)
	p.reload()
}

func (p *browseListPage) View() tview.Primitive        { return p.box }
func (p *browseListPage) FocusTarget() tview.Primitive { return p.table }
func (p *browseListPage) Activate()                    { p.render() }
func (p *browseListPage) Close()                       { p.loader.Stop() }

func (p *browseListPage) reload() {
	p.rows, p.limit = nil, browsePageSize
	p.load(orca.FirstResourcePage(p.store.client, p.query))
}

// load fetches pages starting at from until the list is complete or holds limit resources.
func (p *browseListPage) load(from string) {
	client, limit, have := p.store.client, p.limit, len(p.rows)
	p.next = ""
	p.loader.Start(func(ctx context.Context, post func(func())) error {
		for url := from; url != ""; {
			resources, next, err := orca.ResourcePage(ctx, client, url)
			if err != nil {
				return err
			}
			have += len(resources)
			held := ""
			if have >= limit {
				held, next = next, "" // stop here; <m> continues
			}
			post(func() { p.rows, p.next = append(p.rows, resources...), held })
			url = next
		}
		return nil
	})
}

func (p *browseListPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Rune() == '/':
		p.filter.Open()
	case ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR:
		p.reload()
	case ev.Rune() == 'm':
		if p.next != "" && !p.loader.Loading {
			p.limit += browsePageSize
			p.load(p.next)
		}
	case ev.Rune() == 'd':
		if r, ok := widgets.SelectedRef[*orca.Resource](p.table); ok {
			showJSON(p.app, r.Key()+p.store.label, r.Raw)
		}
	case ev.Rune() == 'h' || ev.Rune() == 'a':
		if r, ok := widgets.SelectedRef[*orca.Resource](p.table); ok {
			handleHistoryKeys(p.app, p, ev, p.store.ref(r), true)
		}
	case ev.Key() == tcell.KeyEscape && p.loader.Loading:
		p.loader.Cancel() // first esc stops the in-flight request; rows loaded so far stay
	case ev.Key() == tcell.KeyEscape && p.filterText != "":
		p.filter.SetText("")
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	default:
		return ev
	}
	return nil
}

func (p *browseListPage) render() {
	defer p.refreshKeys()
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, orca.GenericHeaders)
	needle := strings.ToLower(p.filterText)
	shown := 0
	for _, r := range p.rows {
		cells := r.GenericColumns()
		if needle != "" && !strings.Contains(strings.ToLower(strings.Join(cells, "\x00")), needle) {
			continue
		}
		shown++
		for c, text := range cells {
			cell := widgets.Cell(text, widgets.StatusColor(r.Status), 70)
			if c == 0 {
				cell.SetReference(r)
			}
			p.table.SetCell(shown, c, cell)
		}
	}
	widgets.ClampSelect(p.table, selected, shown)
	title := fmt.Sprintf(" %s[%d] ", crumbs(p.path), shown)
	if p.filterText != "" {
		title += fmt.Sprintf("</%s> ", p.filterText)
	}
	p.table.SetTitle(tview.Escape(title))

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus()+fmt.Sprintf(" (%d loaded)", len(p.rows)))
	case p.loader.Loading:
		p.app.SetStatus(p, fmt.Sprintf("[orange]Loading… %d %s so far[-] — <esc> to cancel", len(p.rows), p.title))
	case p.next != "":
		p.app.SetStatus(p, fmt.Sprintf("[orange]%d %s loaded, there are more[-]", len(p.rows), p.title))
	default:
		p.app.SetStatus(p, fmt.Sprintf("[green]%d %s[-]", len(p.rows), p.title))
	}
}

// ---------- one resource ----------

// browseRow is a line of a resource page: a group of children, or one resource it points at.
type browseRow struct {
	children *orca.Children
	outgoing *orca.Outgoing
	count    string
}

type browseResourcePage struct {
	app    *ui.App
	store  browseStore
	path   string
	res    *orca.Resource
	box    *tview.Flex
	table  *tview.Table
	loader *ui.Loader // fetches a referenced resource before opening it
	rows   []*browseRow
	closed bool
}

func openBrowseResource(app *ui.App, store browseStore, parentPath string, r *orca.Resource) {
	p := &browseResourcePage{app: app, store: store, res: r, table: widgets.NewTable()}
	p.path = r.Key()
	if parentPath != "" && !strings.HasSuffix(parentPath, r.Type) {
		p.path = parentPath + " › " + r.Key()
	} else if i := strings.LastIndex(parentPath, " › "); i >= 0 {
		p.path = parentPath[:i] + " › " + r.Key() // "… › Task" becomes "… › Task/id"
	}
	p.loader = ui.NewLoader(app, p.render)
	p.table.SetSelectedFunc(func(int, int) { p.open() })
	widgets.SetKeys(p.table, p.keys)

	info := widgets.NewPanel()
	rows := widgets.FillDetails(info, orca.DetailsOf(r))
	info.SetTitle(tview.Escape(" " + r.Key() + store.label + " "))
	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(info, rows+2, 0, false).
		AddItem(p.table, 0, 1, true)

	client := store.client
	for _, c := range orca.ChildrenOf(r) {
		row := &browseRow{children: &c, count: "…"}
		p.rows = append(p.rows, row)
		go func() {
			n, err := client.Count(context.Background(), c.Query)
			app.TV.QueueUpdateDraw(func() {
				if p.closed {
					return
				}
				row.count = fmt.Sprint(n)
				if err != nil {
					row.count = "?"
				}
				p.render()
			})
		}()
	}
	for _, o := range orca.OutgoingOf(r, client.Base) {
		p.rows = append(p.rows, &browseRow{outgoing: &o})
	}
	p.table.Select(1, 0)
	app.Push(p)
}

func (p *browseResourcePage) View() tview.Primitive        { return p.box }
func (p *browseResourcePage) FocusTarget() tview.Primitive { return p.table }
func (p *browseResourcePage) Activate()                    { p.render() }
func (p *browseResourcePage) Close()                       { p.closed = true; p.loader.Stop() }

func (p *browseResourcePage) selected() *browseRow {
	row, _ := p.table.GetSelection()
	if row < 1 || row > len(p.rows) {
		return nil
	}
	return p.rows[row-1]
}

// open handles <enter>: a group of children opens its list, a reference the resource itself.
func (p *browseResourcePage) open() {
	row := p.selected()
	switch {
	case row == nil:
	case row.children != nil:
		openBrowseList(p.app, p.store, p.path+" › "+row.children.Type, row.children.Type, row.children.Query)
	default:
		client, o := p.store.client, *row.outgoing
		p.loader.Start(func(ctx context.Context, post func(func())) error {
			r, err := orca.ReadResource(ctx, client, o.Type, o.ID)
			if err != nil {
				return err
			}
			post(func() { openBrowseResource(p.app, p.store, p.path, r) })
			return nil
		})
	}
}

func (p *browseResourcePage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape && p.loader.Loading:
		p.loader.Cancel()
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	case ev.Rune() == 'd':
		showJSON(p.app, p.res.Key()+p.store.label, p.res.Raw)
	case ev.Rune() == 'h' || ev.Rune() == 'a':
		handleHistoryKeys(p.app, p, ev, p.store.ref(p.res), true)
	default:
		return ev
	}
	return nil
}

func (p *browseResourcePage) render() {
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, []string{"", "RESOURCE", "VIA", "COUNT"})
	for i, row := range p.rows {
		kind, name, via, color := "↳ under it", "", "", tcell.ColorWhite
		if row.children != nil {
			name, via = row.children.Type, row.children.Type+"."+row.children.Via
			if row.count == "0" {
				color = tcell.ColorGray
			}
		} else {
			kind, name, via, color = "→ points at", row.outgoing.Key(), p.res.Type+"."+row.outgoing.Via, tcell.ColorLightSkyBlue
		}
		for c, text := range []string{kind, name, via, row.count} {
			p.table.SetCell(i+1, c, widgets.Cell(text, color, 70))
		}
	}
	widgets.ClampSelect(p.table, selected, len(p.rows))
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" %s ", crumbs(p.path))))

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus())
	case p.loader.Loading:
		p.app.SetStatus(p, "[orange]Reading the referenced resource…[-] — <esc> to cancel")
	case len(p.rows) == 0:
		p.app.SetStatus(p, "[green]Nothing hangs under this resource and it points at nothing[-]")
	default:
		p.app.SetStatus(p, "[green]↳ what hangs under it, → what it points at[-]")
	}
}

// crumbs shortens a breadcrumb to its last three steps.
func crumbs(path string) string {
	steps := strings.Split(path, " › ")
	if len(steps) > 3 {
		return "… › " + strings.Join(steps[len(steps)-3:], " › ")
	}
	return path
}

func (p *browseRootsPage) Keys() []ui.Key {
	other := "Switch to the platform store"
	if p.store.platform {
		other = "Switch to the ORCA store"
	}
	return []ui.Key{{"<enter>", "List resources"}, {"<tab>", other}, {"<r>", "Recount"}, {"<esc>", "Back"}}
}

func (p *browseListPage) Keys() []ui.Key {
	keys := []ui.Key{{"<enter>", "Open"}, {"<d>", "View JSON"}, {"</>", "Filter"}, {"<r>", "Reload"}}
	if p.next != "" {
		keys = append(keys, ui.Key{"<m>", "Load more"})
	}
	keys = append(keys, historyKeys...)
	return append(keys, ui.Key{"<esc>", "Back"})
}

func (p *browseResourcePage) Keys() []ui.Key {
	return append([]ui.Key{{"<enter>", "Open"}, {"<d>", "View JSON"}, {"<esc>", "Back"}}, historyKeys...)
}

// refreshKeys updates the header when this page is the visible one: its keys depend on its state.
func (p *browseListPage) refreshKeys() {
	if p.app.Top() == ui.Page(p) {
		p.app.RefreshKeys()
	}
}

package pages

import (
	"encoding/json"
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

// detailTable describes a read-only page of one resource: a details panel above a table.
type detailTable struct {
	Title   string      // of the details panel and the JSON view, e.g. "CarePlan/x (ORCA act/fxc)"
	Details [][2]string // the panel
	What    string      // what the table rows are, e.g. "Activities"
	Headers []string
	Rows    [][]string
	Raw     json.RawMessage // shown by <d>
	// Above, when set, is an extra panel kept on top: the resource this one was opened from
	// (the Patient or Task whose platform CarePlans were listed).
	Above *panelSpec
	// Ref, when set, is the resource the page shows: <h> and <a> open its history and audit trail.
	Ref *resourceRef
	// Open, when set, is an extra action under <o>; OpenHint names it in the status line.
	Open     func(from ui.Page)
	OpenHint string
	// NarrowFirst keeps the first column as small as its content (short ids), so the text
	// columns get the room.
	NarrowFirst bool
}

// panelSpec is a titled details panel.
type panelSpec struct {
	Title   string
	Details [][2]string
	Page    ui.Page // the page this panel belongs to: a double-click on the panel rewinds to it
}

// detailTablePage renders a detailTable. Pages that only show a resource in a readable form
// (Questionnaire, QuestionnaireResponse, CarePlan) are built on it.
type detailTablePage struct {
	app   *ui.App
	spec  detailTable
	box   *tview.Flex
	table *tview.Table
}

func openDetailTable(app *ui.App, spec detailTable) {
	p := &detailTablePage{app: app, spec: spec, table: widgets.NewTable()}
	info := widgets.NewPanel()
	n := widgets.FillDetails(info, spec.Details)
	info.SetTitle(tview.Escape(" " + spec.Title + " "))

	for c, h := range spec.Headers {
		cell := widgets.HeaderCell(h + "  ")
		if spec.NarrowFirst {
			cell.SetExpansion(min(c, 1))
		}
		p.table.SetCell(0, c, cell)
	}
	for i, row := range spec.Rows {
		for c, text := range row {
			color, width, expand := tcell.ColorWhite, 90, 1
			if c == 0 && spec.NarrowFirst {
				color, width, expand = tcell.ColorGray, 30, 0
			}
			p.table.SetCell(i+1, c, tview.NewTableCell(tview.Escape(text)+"  ").SetTextColor(color).SetExpansion(expand).SetMaxWidth(width))
		}
	}
	p.table.Select(1, 0).ScrollToBeginning()
	p.table.SetTitle(fmt.Sprintf(" %s[%d] ", spec.What, len(spec.Rows)))
	widgets.SetKeys(p.table, p.keys)

	p.box = tview.NewFlex().SetDirection(tview.FlexRow)
	if spec.Above != nil {
		above := widgets.NewPanel()
		rows := widgets.FillDetails(above, spec.Above.Details)
		above.SetTitle(tview.Escape(" " + spec.Above.Title + " "))
		if page := spec.Above.Page; page != nil {
			widgets.OnDoubleClick(above, func() { app.PopTo(page) })
		}
		p.box.AddItem(above, rows+2, 0, false)
	}
	p.box.AddItem(info, n+2, 0, false).
		AddItem(p.table, 0, 1, true)
	app.Push(p)
}

func (p *detailTablePage) View() tview.Primitive        { return p.box }
func (p *detailTablePage) FocusTarget() tview.Primitive { return p.table }
func (p *detailTablePage) ShowsContext() bool           { return true }
func (p *detailTablePage) Activate() {
	p.app.SetStatus(p, fmt.Sprintf("[green]%d item(s)[-]", len(p.spec.Rows)))
}

func (p *detailTablePage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	case ev.Rune() == 'd' || ev.Key() == tcell.KeyEnter:
		showJSON(p.app, p.spec.Title, p.spec.Raw)
	case ev.Rune() == 'o' && p.spec.Open != nil:
		p.spec.Open(p)
	case (ev.Rune() == 'h' || ev.Rune() == 'a') && p.spec.Ref != nil:
		handleHistoryKeys(p.app, p, ev, *p.spec.Ref, true)
	default:
		return ev
	}
	return nil
}

// Keys lists what works on a details page.
func (p *detailTablePage) Keys() []ui.Key {
	keys := []ui.Key{{"<d>", "View JSON"}, {"<esc>", "Back"}}
	if p.spec.Open != nil {
		keys = append(keys, ui.Key{"<o>", p.spec.OpenHint})
	}
	if p.spec.Ref != nil {
		keys = append(keys, historyKeys...)
	}
	return keys
}

package pages

import (
	"context"
	"fmt"
	"slices"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/orca"
	"o3a/internal/platform"
	"o3a/internal/ui"
	"o3a/internal/ui/widgets"
)

// platformPage is the two-panel page shared by the patient and the task page: details of an
// ORCA resource above the CarePlans of that patient in the platform store.
//
// The CarePlans are resolved by BSN (see platform.CarePlans: POST body only, never a URL).
// With taskID set, only the CarePlans whose event-basedOn extension references that Task are
// listed: that reference cannot be searched on, so the filtering happens here.
type platformPage struct {
	app    *ui.App
	sc     srContext
	res    *orca.Resource // the ORCA Patient or Task the page is about
	bsn    string
	taskID string
	panel  panelSpec // the details panel of res, reused above a CarePlan opened from here

	box    *tview.Flex
	table  *tview.Table
	loader *ui.Loader

	patients []string             // platform Patient ids found for the BSN
	all      []*platform.CarePlan // every CarePlan of the patient (the move targets come from here)
	plans    []*platform.CarePlan // the ones listed
}

func openPlatformPage(app *ui.App, sc srContext, res *orca.Resource, details [][2]string, bsn, taskID string) {
	p := &platformPage{app: app, sc: sc, res: res, bsn: bsn, taskID: taskID, table: widgets.NewTable()}
	p.loader = ui.NewLoader(app, p.render)
	p.table.SetSelectedFunc(func(int, int) {
		if cp := p.selected(); cp != nil {
			openPlatformCarePlan(app, sc, cp, &p.panel)
		}
	})
	widgets.SetKeys(p.table, p.keys)

	p.panel = panelSpec{Title: res.Key() + app.Session.OrcaLabel(), Details: details, Page: p}
	info := widgets.NewPanel()
	rows := widgets.FillDetails(info, p.panel.Details)
	info.SetTitle(tview.Escape(" " + p.panel.Title + " "))
	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(info, rows+2, 0, false).
		AddItem(p.table, 0, 1, true)
	app.Push(p)
	p.load()
}

func (p *platformPage) View() tview.Primitive        { return p.box }
func (p *platformPage) FocusTarget() tview.Primitive { return p.table }
func (p *platformPage) Activate()                    { p.render() }
func (p *platformPage) Close()                       { p.loader.Stop() }
func (p *platformPage) ShowsContext() bool           { return true }

// load fetches the patient's CarePlans from the platform store, resolved by BSN.
func (p *platformPage) load() {
	p.patients, p.all, p.plans = nil, nil, nil
	if p.bsn == "" {
		p.loader.Fail("no BSN found for this " + p.res.Type + ", cannot look up platform CarePlans")
		return
	}
	client, err := p.app.Session.Platform()
	if err != nil {
		p.loader.Fail(err.Error())
		return
	}
	bsn, taskID := p.bsn, p.taskID
	p.loader.Start(func(ctx context.Context, post func(func())) error {
		patients, plans, err := platform.CarePlansByBSN(ctx, client, bsn)
		if err != nil {
			return err
		}
		post(func() {
			p.patients, p.all, p.plans = patients, plans, plans
			if taskID != "" {
				p.plans = nil
				for _, cp := range plans {
					if slices.Contains(cp.TaskIDs, taskID) {
						p.plans = append(p.plans, cp)
					}
				}
			}
		})
		return nil
	})
}

func (p *platformPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Key() == tcell.KeyEscape && p.loader.Loading:
		p.loader.Cancel() // first esc only stops the in-flight request; a second one goes back
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	case ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR:
		p.load()
	case ev.Rune() == 'd':
		p.showJSON()
	case ev.Rune() == 'h' || ev.Rune() == 'a':
		handleHistoryKeys(p.app, p, ev, orcaRef(p.res), true) // of the Patient / Task the page is about
	case ev.Rune() == 'o':
		if cp := p.selected(); cp != nil {
			openInBackoffice(p.app, p, cp.ID)
		}
	case ev.Rune() == 'm':
		if moveAction != nil {
			moveAction(p)
		}
	case ev.Rune() == 't' && p.res.Type == "Task":
		if retargetAction != nil {
			retargetAction(p)
		}
	case ev.Rune() == 's' && p.res.Type == "Patient":
		// On the patient page <s> is about the selected platform CarePlan; on the task page (below)
		// it is about the ORCA Task the page shows.
		if carePlanStatusAction != nil {
			carePlanStatusAction(p)
		}
	case ev.Rune() == 's' && p.res.Type == "Task":
		// The ORCA Task this page is about - never one of the platform resources listed below.
		if taskStatusAction != nil {
			taskStatusAction(p.app, p.sc, p.res, p)
		}
	default:
		return ev
	}
	return nil
}

func (p *platformPage) selected() *platform.CarePlan {
	cp, _ := widgets.SelectedRef[*platform.CarePlan](p.table)
	return cp
}

func (p *platformPage) showJSON() {
	if cp := p.selected(); cp != nil {
		showJSON(p.app, "CarePlan/"+cp.ID+p.app.Session.PlatformLabel(), cp.Raw)
	}
}

func (p *platformPage) render() {
	env := p.app.Session.Env
	selected, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, platform.CarePlanHeaders)
	for i, cp := range p.plans {
		for c, text := range cp.Columns() {
			cell := widgets.Cell(text, widgets.StatusColor(cp.Status), 50)
			if c == 0 {
				cell.SetReference(cp)
			}
			p.table.SetCell(i+1, c, cell)
		}
	}
	widgets.ClampSelect(p.table, selected, len(p.plans))
	title := fmt.Sprintf(" Platform CarePlans(%s)[%d] ", env, len(p.plans))
	if p.taskID != "" {
		title = fmt.Sprintf(" Platform CarePlans referencing this Task(%s)[%d] ", env, len(p.plans))
	}
	p.table.SetTitle(tview.Escape(title))

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus())
	case p.loader.Loading:
		p.app.SetStatus(p, "[orange]Looking up platform Patient by BSN and loading CarePlans…[-] — <esc> to cancel")
	case len(p.patients) == 0:
		p.app.SetStatus(p, "[orange]No Patient with this BSN in the "+env+" platform store")
	case p.taskID != "":
		p.app.SetStatus(p, fmt.Sprintf("[green]%d of the patient's %d platform CarePlans reference this Task[-] (event-basedOn)",
			len(p.plans), len(p.all)))
	default:
		p.app.SetStatus(p, fmt.Sprintf("[green]%d platform CarePlans[-] for %d platform Patient(s)",
			len(p.plans), len(p.patients)))
	}
}

// Keys lists what works on the patient / task page.
func (p *platformPage) Keys() []ui.Key {
	s := p.app.Session
	keys := []ui.Key{
		{"<enter>", "CarePlan details"},
		{"<d>", "View JSON"},
		{"<esc>", "Back"},
	}
	if e := s.Cfg.Env(s.Env); e != nil && e.BackofficeURL != "" {
		keys = append(keys, ui.Key{"<o>", "Open in Backoffice"})
	}
	if s.WritesAllowed() {
		keys = append(keys, ui.Key{"<m>", "Move event-basedOn"})
		if p.res.Type == "Task" {
			keys = append(keys, ui.Key{"<t>", "Retarget a CarePlan"}, ui.Key{"<s>", "Task status"})
		} else {
			keys = append(keys, ui.Key{"<s>", "CarePlan status"})
		}
	}
	// Last: the header shows the first nine, and these are the ones to miss least ("?" has all).
	return append(keys,
		ui.Key{"<h>", p.res.Type + " history"},
		ui.Key{"<a>", p.res.Type + " audit trail"},
		ui.Key{"<r>", "Reload"})
}

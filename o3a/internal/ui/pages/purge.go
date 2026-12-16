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

func init() { listKeys['x'] = openPurge }

// purgePage lists the soft-deleted Patients of the ORCA store and hard-deletes the ones the
// user picks. Nothing is selected by default. It only exists in environments whose
// configuration sets "allowPurge".
type purgePage struct {
	app    *ui.App
	box    *tview.Flex
	table  *tview.Table
	input  *tview.InputField
	loader *ui.Loader

	rows     []*orca.DeletedPatient
	selected map[string]bool
	results  map[string]string
	scanned  int // history entries read so far
	running  bool
	done     bool
	purged   int
	msg      string
}

func openPurge(app *ui.App) {
	s := app.Session
	if !s.PurgeAllowed() {
		reason := `not enabled for this environment (set "allowPurge": true for it in the configuration)`
		if !s.WritesAllowed() {
			reason = "disabled: " + s.Env + " is protected"
		}
		app.SetStatus(app.Top(), "[red]Purging soft-deleted Patients is "+reason+"[-]")
		return
	}
	p := &purgePage{app: app, table: widgets.NewTable(), input: widgets.NewConfirmInput(tcell.ColorOrangeRed)}
	p.loader = ui.NewLoader(app, p.render)
	widgets.Accent(p.table, tcell.ColorOrangeRed)
	widgets.SetKeys(p.table, p.keys)
	p.input.SetLabel(fmt.Sprintf(" Type '%s' and press enter to hard delete the selected Patients: ", s.IrreversiblePhrase("purge")))
	confirmation{
		Phrase:  func() string { return p.app.Session.IrreversiblePhrase("purge") },
		Locked:  func() bool { return p.running || p.done },
		Nothing: "purged",
		Refused: func(msg string) { p.msg = msg; p.render() },
		Run:     p.run,
	}.attach(app, p.input, p.table)
	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.table, 0, 1, true).
		AddItem(p.input, 3, 0, false)
	app.Push(p)
	p.load()
}

func (p *purgePage) View() tview.Primitive        { return p.box }
func (p *purgePage) FocusTarget() tview.Primitive { return p.table }
func (p *purgePage) Activate()                    { p.render() }
func (p *purgePage) Close()                       { p.loader.Stop() }

// load scans the Patient history for soft-deleted Patients.
func (p *purgePage) load() {
	client := p.app.Session.Orca
	p.rows, p.selected, p.results = nil, map[string]bool{}, map[string]string{}
	p.scanned, p.done, p.purged, p.msg = 0, false, 0, ""
	p.loader.Start(func(ctx context.Context, post func(func())) error {
		rows, err := orca.DeletedPatients(ctx, client, func(n int) { post(func() { p.scanned = n }) })
		if err != nil {
			return err
		}
		post(func() { p.rows = rows })
		return nil
	})
}

func (p *purgePage) current() *orca.DeletedPatient {
	row, _ := p.table.GetSelection()
	if row < 1 || row > len(p.rows) {
		return nil
	}
	return p.rows[row-1]
}

func (p *purgePage) picked() []*orca.DeletedPatient {
	var out []*orca.DeletedPatient
	for _, r := range p.rows {
		if p.selected[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

func (p *purgePage) keys(ev *tcell.EventKey) *tcell.EventKey {
	editable := !p.running && !p.done && !p.loader.Loading
	switch {
	case ev.Key() == tcell.KeyEscape && p.loader.Loading:
		p.loader.Cancel() // first esc only stops the scan; a second one goes back
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		if !p.running { // let a purge finish
			p.app.Pop()
		}
	case ev.Rune() == 'r' || ev.Key() == tcell.KeyCtrlR:
		if !p.running {
			p.load()
		}
	case ev.Rune() == ' ':
		if r := p.current(); r != nil && editable {
			p.selected[r.ID] = !p.selected[r.ID]
			p.msg = ""
			p.render()
		}
	case ev.Rune() == 'd':
		if r := p.current(); r != nil && r.LastVersion != nil {
			showJSON(p.app, "Patient/"+r.ID+" (last version before delete)"+p.app.Session.OrcaLabel(), r.LastVersion)
		}
	case ev.Key() == tcell.KeyEnter:
		switch {
		case !editable:
		case len(p.picked()) == 0:
			p.msg = "[orange]Nothing selected:[-] mark the Patients to purge with <space> first"
			p.render()
		default:
			p.app.TV.SetFocus(p.input)
		}
	default:
		return ev
	}
	return nil
}

func (p *purgePage) run() {
	s := p.app.Session
	if !s.PurgeAllowed() { // re-checked here; the client refuses as well when writes are off
		return
	}
	items := p.picked()
	client, env, tenant, root := s.Orca, s.Env, s.Tenant, s.BackupRoot
	p.running, p.msg = true, ""
	p.render()

	go func() {
		update := func(f func()) { p.app.TV.QueueUpdateDraw(func() { f(); p.render() }) }

		// A purge removes the history too, so the only copy is the one kept here, and only in
		// the configured backupDir; without it nothing is written locally.
		kept := "No backup was kept."
		if root != "" {
			dir, err := orca.WritePurgeBackup(root, env, tenant, items)
			if err != nil {
				update(func() {
					p.running, p.done = false, true
					p.msg = "[red]Nothing purged:[-] could not write backup: " + tview.Escape(err.Error())
				})
				return
			}
			kept = "Last versions saved in: " + dir
		}
		failed := 0
		for _, it := range items {
			err := client.Delete(context.Background(), "Patient", it.ID, true)
			update(func() {
				if err != nil {
					p.results[it.ID] = "FAILED: " + err.Error()
					failed++
				} else {
					p.results[it.ID] = "purged"
					p.purged++
				}
			})
		}
		update(func() {
			p.running, p.done = false, true
			if failed > 0 {
				p.msg = fmt.Sprintf("[red]%d of %d failed[-], %d purged. %s", failed, len(items), p.purged, kept)
			} else {
				p.msg = fmt.Sprintf("[green]Purged %d Patient(s).[-] %s", p.purged, kept)
			}
		})
	}()
}

func (p *purgePage) render() {
	defer p.refreshKeys()
	s := p.app.Session
	selectedRow, _ := p.table.GetSelection()
	p.table.Clear()
	widgets.SetHeaders(p.table, orca.DeletedPatientHeaders)
	picked := 0
	for i, r := range p.rows {
		mark, color := "[ ]", tcell.ColorWhite
		if p.selected[r.ID] {
			mark, color = "[x]", tcell.ColorOrangeRed
			picked++
		}
		result := p.results[r.ID]
		if result == "purged" {
			color = tcell.ColorGreen
		}
		for c, text := range []string{mark, r.ID, r.Summary, r.DeletedAt, result} {
			p.table.SetCell(i+1, c, widgets.Cell(text, color, 60))
		}
	}
	widgets.ClampSelect(p.table, selectedRow, len(p.rows))
	p.table.SetTitle(tview.Escape(fmt.Sprintf(" Soft-deleted Patients in ORCA %s/%s[%d] ", s.Env, s.Tenant, len(p.rows))))

	switch {
	case p.loader.Err != "":
		p.app.SetStatus(p, p.loader.ErrorStatus())
	case p.loader.Loading:
		p.app.SetStatus(p, fmt.Sprintf("[orange]Scanning the Patient history… %d entries read[-] — <esc> to cancel", p.scanned))
	case p.running:
		p.app.SetStatus(p, fmt.Sprintf("[orange]Purging… %d done", p.purged))
	case p.done:
		p.app.SetStatus(p, p.msg)
	case p.msg != "":
		p.app.SetStatus(p, p.msg)
	case len(p.rows) == 0:
		p.app.SetStatus(p, fmt.Sprintf("[green]No soft-deleted Patients[-] (%d history entries read)", p.scanned))
	default:
		backup := ""
		if !s.KeepsBackups() {
			backup = ", no backup is kept"
		}
		p.app.SetStatus(p, fmt.Sprintf("[red]%d of %d selected for hard delete (cannot be undone%s)[-]",
			picked, len(p.rows), backup))
	}
}

// Keys lists what works on the deleted-patients page at this moment.
func (p *purgePage) Keys() []ui.Key {
	switch {
	case p.running:
		return nil
	case p.done:
		return []ui.Key{{"<r>", "Rescan"}, {"<esc>", "Back"}}
	}
	return []ui.Key{
		{"<space>", "Select"},
		{"<enter>", "Purge selected"},
		{"<d>", "Last version"},
		{"<r>", "Rescan"},
		{"<esc>", "Back"},
	}
}

// refreshKeys updates the header when this page is the visible one: its keys depend on its state.
func (p *purgePage) refreshKeys() {
	if p.app.Top() == ui.Page(p) {
		p.app.RefreshKeys()
	}
}

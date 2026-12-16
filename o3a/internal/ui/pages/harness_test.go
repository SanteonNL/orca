package pages

import (
	"io/fs"
	"net/http/httptest"
	"o3a/internal/config"
	"o3a/internal/config/configtest"
	"o3a/internal/fakefhir"
	"o3a/internal/fhir"
	"o3a/internal/ui"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// textOf turns screen cells into text, one line per row.
func textOf(cells []tcell.SimCell, w, h int) string {
	var b strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if r := cells[y*w+x].Runes; len(r) > 0 {
				b.WriteString(string(r))
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// contents returns a copy of the screen's cells. While the application runs it is read in the
// event loop, which also draws, so a test never reads the screen halfway through a draw.
func (h *harness) contents() ([]tcell.SimCell, int, int) {
	read := func() ([]tcell.SimCell, int, int) {
		cells, w, height := h.screen.GetContents()
		out := make([]tcell.SimCell, len(cells))
		for i, c := range cells {
			out[i] = tcell.SimCell{Bytes: append([]byte(nil), c.Bytes...), Style: c.Style, Runes: append([]rune(nil), c.Runes...)}
		}
		return out, w, height
	}
	select {
	case <-h.exited: // no event loop any more: nothing draws, and nothing would run the read
		return read()
	default:
	}
	type screen struct {
		cells []tcell.SimCell
		w, h  int
	}
	got := make(chan screen, 1)
	// QueueUpdate blocks when the loop has ended in the meantime, so it gets its own goroutine.
	go h.app.TV.QueueUpdate(func() {
		cells, w, height := read()
		got <- screen{cells, w, height}
	})
	select {
	case s := <-got:
		return s.cells, s.w, s.h
	case <-h.exited:
		return read()
	case <-time.After(5 * time.Second):
		h.t.Fatal("the application did not respond to a screen read")
		return nil, 0, 0
	}
}

// text is the screen as text (see contents).
func (h *harness) text() string { return textOf(h.contents()) }

// harness runs the UI on a simulated screen against fake ORCA + platform stores.
type harness struct {
	t        *testing.T
	app      *ui.App
	screen   tcell.SimulationScreen
	done     chan error
	deletes  *fakefhir.Log // DELETEs and PUTs received by the fake ORCA store
	platform *httptest.Server
	exited   chan struct{} // closed when the event loop has ended
	puts     *fakefhir.Log // PUTs received by the fake platform store
}

// startUI builds the UI; setup runs before the event loop starts (pick env, connect, set flags).
func startUI(t *testing.T, setup func(app *ui.App)) *harness {
	t.Helper()
	srv, deletes := fakefhir.StoreRecording(t)
	platformSrv, puts := fakefhir.PlatformRecording(t)
	h := &harness{t: t, app: ui.New(testConfig(t)), screen: tcell.NewSimulationScreen("UTF-8"), done: make(chan error, 1), deletes: deletes, platform: platformSrv, puts: puts}
	h.app.Session.NewClient = func(env, tenant string) (*fhir.Client, error) { return fakefhir.Client(srv), nil }
	h.app.Session.NewPlatformClient = func(env string) (*fhir.Client, error) { return fakefhir.Client(platformSrv), nil }
	h.app.Session.BackupRoot = t.TempDir()
	h.app.TV.SetScreen(h.screen) // initialises the screen
	h.screen.SetSize(150, 26)
	Install(h.app)
	setup(h.app)
	h.exited = make(chan struct{})
	go func() {
		err := h.app.TV.Run()
		close(h.exited)
		h.done <- err
	}()
	return h
}

// waitFor polls the screen until it contains every wanted string.
func (h *harness) waitFor(what string, wants ...string) string {
	h.t.Helper()
	var text string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		h.app.TV.QueueUpdateDraw(func() {})
		text = h.text()
		ok := true
		for _, w := range wants {
			ok = ok && strings.Contains(text, w)
		}
		if ok {
			h.t.Logf("--- %s ---\n%s", what, text)
			return text
		}
	}
	h.t.Fatalf("%s: screen never showed %q:\n%s", what, wants, text)
	return ""
}

func (h *harness) key(k tcell.Key, r rune) { h.screen.InjectKey(k, r, tcell.ModNone) }

func (h *harness) typeText(text string) {
	for _, r := range text {
		h.key(tcell.KeyRune, r)
	}
}

func (h *harness) quit() {
	h.t.Helper()
	// Stop the event loop directly: pressing q until the app exits costs a timeout per page.
	h.app.TV.Stop()
	select {
	case err := <-h.done:
		if err != nil {
			h.t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		h.t.Fatal("the application did not stop")
	}
}

// noLocalFiles fails the test when anything was written to the backup directory: updates and
// soft deletes keep no local copy (the store's history has the previous versions).
func (h *harness) noLocalFiles() {
	h.t.Helper()
	_ = filepath.WalkDir(h.app.Session.BackupRoot, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			h.t.Errorf("written locally: %s", path)
		}
		return nil
	})
}

// waitLine polls until the screen line containing key also contains want, for values that
// arrive after the line itself (counts loaded in the background show "…" first).
func (h *harness) waitLine(what, key, want string) string {
	h.t.Helper()
	var line string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		h.app.TV.QueueUpdateDraw(func() {})
		if line = lineWith(h.text(), key); strings.Contains(line, want) {
			return line
		}
	}
	h.t.Fatalf("%s: the line with %q never showed %q: %s", what, key, want, line)
	return ""
}

// selectRow selects the row of the focused table that has a cell reading exactly id (after
// trimming the tree marks), as if the user had moved there with the arrow keys; it fails the
// test when there is no such row. Prefer it over counting arrow presses: it says which row is
// meant and survives changes to the order of the fake data.
func (h *harness) selectRow(id string) {
	h.t.Helper()
	found := make(chan bool, 1)
	h.app.TV.QueueUpdateDraw(func() {
		table, ok := h.app.TV.GetFocus().(*tview.Table)
		if !ok {
			found <- false
			return
		}
		for row := 0; row < table.GetRowCount(); row++ {
			for col := 0; col < table.GetColumnCount(); col++ {
				if c := table.GetCell(row, col); c != nil && strings.Trim(c.Text, "└─├│ ") == id {
					table.Select(row, 0)
					found <- true
					return
				}
			}
		}
		found <- false
	})
	select {
	case ok := <-found:
		if !ok {
			h.t.Fatalf("selectRow: the focused table has no row %q:\n%s", id, h.text())
		}
	case <-time.After(5 * time.Second):
		h.t.Fatalf("selectRow %q: the application did not respond", id)
	}
}

// openRelatedOfSR2 connects straight to env/fxc and opens the related page of sr-2.
func openRelatedOfSR2(t *testing.T, env string, setup func(app *ui.App)) *harness {
	t.Helper()
	h := startUI(t, func(app *ui.App) {
		if setup != nil {
			setup(app)
		}
		app.Connect(env, "fxc")
	})
	h.waitFor("list", "ServiceRequests("+env+"/fxc)[2]", "2 ServiceRequests loaded")
	h.selectRow("sr-2")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("related", "ServiceRequest/sr-2 ", "9 related resources")
	return h
}

// testConfig is the built-in configuration (the real environment and tenant names; tests never
// contact its URLs because they inject fake clients).

// testConfig is the fixture configuration (see configtest): environments dev, tst, act and prd
// with the tenants the tests use. The built-in configuration is not used, so editing it cannot
// break a test; no test contacts the fixture's URLs because they inject fake clients.
func testConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Parse([]byte(configtest.JSON), "fixture")
	if err != nil {
		t.Fatalf("fixture config is invalid: %v", err)
	}
	return cfg
}

// openTaskPage opens the page of Task/t-main, which platform CarePlan pf-cp-1 references.
func openTaskPage(t *testing.T, env string, setup func(app *ui.App)) *harness {
	t.Helper()
	h := openRelatedOfSR2(t, env, setup)
	h.selectRow("t-main")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("task page", "Task/t-main (ORCA "+env+"/fxc)", "Platform CarePlans referencing this Task("+env+")[1]", "pf-cp-1")
	return h
}

// openPatientPage opens the patient page of Patient/p2 (platform CarePlans pf-cp-1 and pf-cp-2).
func openPatientPage(t *testing.T, env string) *harness {
	t.Helper()
	h := openRelatedOfSR2(t, env, nil)
	h.selectRow("p2")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("patient page", "Patient/p2 (ORCA "+env+"/fxc)", "Platform CarePlans("+env+")[2]")
	return h
}

// colourOf returns the foreground colour of the first cell of text on the screen.
func (h *harness) colourOf(text string) tcell.Color {
	h.t.Helper()
	fg, _ := h.coloursOf(text)
	return fg
}

// coloursOf returns the foreground and background colour of the first cell of text on the screen.
func (h *harness) coloursOf(text string) (tcell.Color, tcell.Color) {
	h.t.Helper()
	cells, w, height := h.contents()
	for y := 0; y < height; y++ {
		var line strings.Builder
		starts := []int{} // byte offset in line -> cell index
		for x := 0; x < w; x++ {
			starts = append(starts, line.Len())
			if r := cells[y*w+x].Runes; len(r) > 0 {
				line.WriteString(string(r))
			} else {
				line.WriteByte(' ')
			}
		}
		if at := strings.Index(line.String(), text); at >= 0 {
			for x, off := range starts {
				if off == at {
					fg, bg, _ := cells[y*w+x].Style.Decompose()
					return fg, bg
				}
			}
		}
	}
	h.t.Fatalf("%q is not on the screen", text)
	return tcell.ColorDefault, tcell.ColorDefault
}

// openRelatedOfSR2WithStore is openRelatedOfSR2, handing the test the fake ORCA server so it
// can change the store behind the application's back.
func openRelatedOfSR2WithStore(t *testing.T, env string, got func(app *ui.App, orca *httptest.Server)) *harness {
	t.Helper()
	var log *fakefhir.Log
	h := startUI(t, func(app *ui.App) {
		srv, l := fakefhir.StoreRecording(t)
		log = l
		app.Session.NewClient = func(env, tenant string) (*fhir.Client, error) { return fakefhir.Client(srv), nil }
		got(app, srv)
		app.Connect(env, "fxc")
	})
	h.deletes = log
	h.waitFor("list", "ServiceRequests("+env+"/fxc)[2]", "2 ServiceRequests loaded")
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.waitFor("related", "ServiceRequest/sr-2 ", "9 related resources")
	return h
}

// locate returns the screen position of the first cell of text.
func (h *harness) locate(text string) (int, int) {
	h.t.Helper()
	h.app.TV.QueueUpdateDraw(func() {})
	for y, line := range strings.Split(h.text(), "\n") {
		if at := strings.Index(line, text); at >= 0 {
			return len([]rune(line[:at])), y
		}
	}
	h.t.Fatalf("%q is not on the screen", text)
	return 0, 0
}

// Gestures are separated by more than the double-click interval, so that two single clicks
// in a row are not taken for one double-click.
const testDoubleClick = 60 * time.Millisecond

func init() { tview.DoubleClickInterval = testDoubleClick }

// click presses and releases the left mouse button on text; doubleClick does it twice.
func (h *harness) click(text string) {
	h.t.Helper()
	x, y := h.locate(text)
	time.Sleep(2 * testDoubleClick)
	h.screen.InjectMouse(x, y, tcell.Button1, tcell.ModNone)
	h.screen.InjectMouse(x, y, tcell.ButtonNone, tcell.ModNone)
}

func (h *harness) doubleClick(text string) {
	h.t.Helper()
	x, y := h.locate(text)
	time.Sleep(2 * testDoubleClick)
	for i := 0; i < 2; i++ {
		h.screen.InjectMouse(x, y, tcell.Button1, tcell.ModNone)
		h.screen.InjectMouse(x, y, tcell.ButtonNone, tcell.ModNone)
	}
}

// waitSelected waits until the row showing text is the selected one (black on aqua).
func (h *harness) waitSelected(text string) {
	h.t.Helper()
	var fg, bg tcell.Color
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		h.app.TV.QueueUpdateDraw(func() {})
		if fg, bg = h.coloursOf(text); fg == tcell.ColorBlack && bg == tcell.ColorAqua {
			return
		}
	}
	h.t.Errorf("%q is not selected (%v on %v)", text, fg, bg)
}

// drawnSelected waits until the row showing text is drawn as selected WITHOUT asking the
// application to redraw: it only passes when the application redrew by itself after the last
// input. (waitFor and waitSelected force a redraw, which would hide a missing one.)
func (h *harness) drawnSelected(text string) {
	h.t.Helper()
	var fg, bg tcell.Color
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if strings.Contains(h.text(), text) {
			if fg, bg = h.rawColoursOf(text); fg == tcell.ColorBlack && bg == tcell.ColorAqua {
				return
			}
		}
	}
	h.t.Errorf("after the click the screen was not redrawn: %q is not shown as selected (%v on %v)", text, fg, bg)
}

// drawn is drawnSelected for plain text: it must appear without a forced redraw.
func (h *harness) drawn(wants ...string) {
	h.t.Helper()
	var text string
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		text = h.text()
		ok := true
		for _, w := range wants {
			ok = ok && strings.Contains(text, w)
		}
		if ok {
			return
		}
	}
	h.t.Errorf("after the click the screen was not redrawn; never showed %q:\n%s", wants, text)
}

func (h *harness) rawColoursOf(text string) (tcell.Color, tcell.Color) {
	cells, w, height := h.contents()
	for y := 0; y < height; y++ {
		var line strings.Builder
		var starts []int
		for x := 0; x < w; x++ {
			starts = append(starts, line.Len())
			if r := cells[y*w+x].Runes; len(r) > 0 {
				line.WriteString(string(r))
			} else {
				line.WriteByte(' ')
			}
		}
		if at := strings.Index(line.String(), text); at >= 0 {
			for x, off := range starts {
				if off == at {
					fg, bg, _ := cells[y*w+x].Style.Decompose()
					return fg, bg
				}
			}
		}
	}
	return tcell.ColorDefault, tcell.ColorDefault
}

// waitPicked waits until the picker item shown as e.g. "(3) act" is the selected one. The
// name alone will not do: it also appears in the header.
func (h *harness) waitPicked(item string) {
	h.t.Helper()
	var fg, bg tcell.Color
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		x, y := h.locate(item)
		cells, w, _ := h.contents()
		fg, bg, _ = cells[y*w+x+len("(n) ")].Style.Decompose()
		if fg == tcell.ColorBlack && bg == tcell.ColorAqua {
			return
		}
	}
	h.t.Errorf("picker item %q is not the selected one (%v on %v)", item, fg, bg)
}

// waitGone waits until text is no longer on the screen.
func (h *harness) waitGone(what, text string) {
	h.t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		h.app.TV.QueueUpdateDraw(func() {})
		if !strings.Contains(h.text(), text) {
			return
		}
	}
	h.t.Fatalf("%s is still on the screen (%q)", what, text)
}

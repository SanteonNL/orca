package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/config"
	"o3a/internal/config/configtest"
)

// fakePage records what the shell does with it.
type fakePage struct {
	name        string
	view        *tview.Box
	log         *[]string
	context     bool
	full        bool
	activations int
}

func (p *fakePage) View() tview.Primitive        { return p.view }
func (p *fakePage) FocusTarget() tview.Primitive { return p.view }
func (p *fakePage) Activate()                    { p.activations++; *p.log = append(*p.log, "activate "+p.name) }
func (p *fakePage) Close()                       { *p.log = append(*p.log, "close "+p.name) }
func (p *fakePage) ShowsContext() bool           { return p.context }
func (p *fakePage) FullScreen() bool             { return p.full }

func testApp(t *testing.T) *App {
	t.Helper()
	cfg, err := config.Parse([]byte(configtest.JSON), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	a := New(cfg)
	a.TV.SetScreen(tcell.NewSimulationScreen("UTF-8"))
	return a
}

func TestPageStack(t *testing.T) {
	a := testApp(t)
	var log []string
	page := func(name string) *fakePage { return &fakePage{name: name, view: tview.NewBox(), log: &log} }
	home, sub, json := page("home"), page("sub"), page("json")
	sub.context, json.full = true, true
	a.Home = func(*App) Page { return home }

	a.ShowHome()
	a.SetContext(home, " ServiceRequest/x ", [][2]string{{"ID", "x"}, {"Status", "active"}, {"Intent", "order"}})
	a.Push(sub)
	if _, h := itemHeight(a); h != 4 { // 2 rows of details + border
		t.Errorf("context height under a ContextUser page = %d, want 4", h)
	}
	a.Push(json)
	if a.Top() != Page(json) {
		t.Error("Top is not the pushed page")
	}
	a.Pop() // back to sub: re-activated, json closed
	a.Pop() // back to home: context hidden again
	if _, h := itemHeight(a); h != 0 {
		t.Errorf("context height on a page without context = %d, want 0", h)
	}
	a.Pop() // the root page never pops
	if a.Top() != Page(home) {
		t.Error("root page was popped")
	}
	want := "activate home, activate sub, activate json, close json, activate sub, close sub, activate home"
	if got := strings.Join(log, ", "); got != want {
		t.Errorf("shell calls:\n got %s\nwant %s", got, want)
	}

	// PopTo returns to a page further down, closing what is above it; an unknown page is a no-op.
	log = nil
	a.Push(sub)
	a.Push(json)
	if !a.PopTo(sub) || a.Top() != Page(sub) {
		t.Error("PopTo did not return to the page")
	}
	if a.PopTo(page("never pushed")) || a.Top() != Page(sub) {
		t.Error("PopTo of a page that is not on the stack must do nothing")
	}
	if got := strings.Join(log, ", "); got != "activate sub, activate json, close json, activate sub" {
		t.Errorf("PopTo calls: %s", got)
	}
	a.PopToRoot()

	// PopToRoot closes everything above the root in order.
	log = nil
	a.Push(sub)
	a.Push(json)
	a.PopToRoot()
	if got := strings.Join(log, ", "); got != "activate sub, activate json, close json, close sub, activate home" {
		t.Errorf("PopToRoot calls: %s", got)
	}
}

func itemHeight(a *App) (int, int) {
	// The context panel is the second item of the main column; Flex has no getter for the
	// fixed size, so draw once and read the panel's height.
	a.main.SetRect(0, 0, 100, 40)
	a.main.Draw(tcell.NewSimulationScreen("UTF-8"))
	_, _, w, h := a.context.GetRect()
	return w, h
}

func TestSessionWriteGate(t *testing.T) {
	a := testApp(t)
	s := a.Session
	if !s.WritesAllowedIn("tst") || s.WritesAllowedIn("prd") || s.WritesAllowedIn("not-configured") {
		t.Error("protected and unknown environments must be read-only by default")
	}
	s.Env = "prd"
	if got := s.Phrase("delete"); got != "delete prd" {
		t.Errorf("phrase in prd = %q", got)
	}
	s.AllowProtectedWrites = true
	if !s.WritesAllowedIn("prd") {
		t.Error("--allow-protected-writes must enable protected environments")
	}
	s.Env = "tst"
	if got := s.Phrase("delete"); got != "delete" {
		t.Errorf("phrase in tst = %q", got)
	}
}

func TestLoader(t *testing.T) {
	a := testApp(t)
	go a.Run()
	defer a.Stop()
	sync := func(f func()) { // run f on the UI goroutine and wait for it
		done := make(chan struct{})
		a.TV.QueueUpdate(func() { f(); close(done) })
		<-done
	}
	eventually := func(what string, cond func() bool) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			ok := false
			sync(func() { ok = cond() })
			if ok {
				return
			}
		}
		t.Fatalf("never happened: %s", what)
	}

	var l *Loader
	var got []string
	renders := 0
	sync(func() { l = NewLoader(a, func() { renders++ }) })

	// A normal run: partial results arrive through post, then Loading drops.
	sync(func() {
		l.Start(func(ctx context.Context, post func(func())) error {
			post(func() { got = append(got, "page 1") })
			post(func() { got = append(got, "page 2") })
			return nil
		})
	})
	eventually("load finished", func() bool { return l.OK() && len(got) == 2 })

	// A failing run keeps what was posted and reports the error.
	sync(func() {
		l.Start(func(ctx context.Context, post func(func())) error { return errors.New("boom") })
	})
	eventually("error reported", func() bool { return !l.Loading && strings.Contains(l.ErrorStatus(), "Error: boom") })

	// Cancel aborts the context; nothing the aborted run still posts is applied.
	release := make(chan struct{})
	aborted := make(chan struct{})
	sync(func() {
		got = nil
		l.Start(func(ctx context.Context, post func(func())) error {
			<-ctx.Done()
			close(aborted)
			<-release
			post(func() { got = append(got, "late") })
			return ctx.Err()
		})
	})
	sync(func() { l.Cancel() })
	<-aborted
	close(release)
	eventually("cancelled state", func() bool {
		return !l.Loading && strings.Contains(l.ErrorStatus(), "Request cancelled")
	})
	time.Sleep(50 * time.Millisecond)
	sync(func() {
		if len(got) != 0 {
			t.Errorf("results of a cancelled run were applied: %v", got)
		}
		if l.OK() {
			t.Error("a cancelled loader must not report OK")
		}
	})
	if renders == 0 {
		t.Error("render was never called")
	}
}

func TestSessionFollowsTheConfiguration(t *testing.T) {
	cfg, err := config.Parse([]byte(`{"environments":[
	  {"name":"sandbox","tenants":[{"name":"one","orcaUrl":"https://one.example/"}]},
	  {"name":"live","protected":true,"platformUrl":"https://platform.example",
	   "tenants":[{"name":"b","orcaUrl":"https://b.example"},{"name":"a","orcaUrl":"https://a.example"}]}]}`), "test")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	configtest.UseHome(t, home)
	a := New(cfg)
	a.TV.SetScreen(tcell.NewSimulationScreen("UTF-8"))
	s := a.Session
	// Backups only go to backupDir from the configuration (here: none), never to ~/.o3a.
	if s.BackupRoot != "" || s.KeepsBackups() {
		t.Errorf("backups go to %q without backupDir in the configuration", s.BackupRoot)
	}
	if !s.WritesAllowedIn("sandbox") || s.WritesAllowedIn("live") || s.WritesAllowedIn("not-configured") {
		t.Error("write protection does not follow the configuration")
	}
	s.Env = "live"
	if got := s.Phrase("delete"); got != "delete live" {
		t.Errorf("confirm phrase = %q", got)
	}
	if c, err := s.NewClient("live", "a"); err != nil || c.Base != "https://a.example" {
		t.Errorf("client for live/a = %v, %v", c, err)
	}
	if _, err := s.NewPlatformClient("sandbox"); err == nil {
		t.Error("expected an error for an environment without platformUrl")
	}

	// Connecting applies the write gate to the ORCA client, and the platform client gets the same.
	s.connect("live", "a")
	if s.Orca == nil || s.Orca.AllowWrites {
		t.Error("ORCA client of a protected environment must be read-only")
	}
	if d, err := s.Platform(); err != nil || d.AllowWrites {
		t.Errorf("platform client of a protected environment must be read-only (%v)", err)
	}
	s.AllowProtectedWrites = true
	s.connect("live", "a")
	if d, _ := s.Platform(); !s.Orca.AllowWrites || !d.AllowWrites {
		t.Error("--allow-protected-writes must enable both clients")
	}
}

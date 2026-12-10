package pages

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"o3a/internal/ui"

	"github.com/gdamore/tcell/v2"
)

// TestScreenshots writes the screenshots of the documentation (o3a/doc/images) as SVG files,
// plus each screen as a .txt file (readable without an image viewer),
// driving the UI against the in-memory fake stores of fakefhir (no az, no configured URL is
// ever contacted), so they never show or change real data: keep it that way, and never point
// it at a real store, least of all a protected one. The scenes that confirm a change only
// change the fake stores, which are thrown away with the test. It only runs when
// $O3A_SCREENSHOTS names the directory to write to:
//
//	O3A_SCREENSHOTS=$PWD/doc/images go test ./internal/ui/pages -run TestScreenshots
func TestScreenshots(t *testing.T) {
	t.Parallel()
	dir := os.Getenv("O3A_SCREENSHOTS")
	if dir == "" {
		t.Skip("set O3A_SCREENSHOTS to the directory to write the documentation screenshots to")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	shoot := func(h *harness, name string, wants ...string) {
		t.Helper()
		h.waitFor(name, wants...)
		time.Sleep(200 * time.Millisecond) // let a load that finished just now draw its last state
		h.app.TV.QueueUpdateDraw(func() {})
		time.Sleep(50 * time.Millisecond)
		cells, w, height := h.contents()
		if err := os.WriteFile(filepath.Join(dir, name+".svg"), []byte(screenSVG(cells, w, height)), 0o644); err != nil {
			t.Fatal(err)
		}
		// The same screen as text, for readers that cannot see images (agents, diffs in review).
		if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(screenTXT(cells, w, height)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	big := func(h *harness) *harness {
		h.screen.SetSize(150, 34)
		_ = h.screen.PostEvent(tcell.NewEventResize(150, 34))
		return h
	}
	down := func(h *harness, n int) {
		for i := 0; i < n; i++ {
			h.key(tcell.KeyDown, 0)
		}
	}

	t.Run("pickers", func(t *testing.T) {
		h := big(startUI(t, func(app *ui.App) { app.PickEnv() }))
		shoot(h, "picker-environment", "Environment?", "prd")
		down(h, 2)
		h.key(tcell.KeyEnter, 0)
		shoot(h, "picker-tenant", "Tenant? (act)")
		h.key(tcell.KeyEnter, 0)
		h.waitFor("list", "2 ServiceRequests loaded")
		h.quit()
	})

	t.Run("list", func(t *testing.T) {
		h := big(openList(t, "act", nil))
		shoot(h, "servicerequests", "2 ServiceRequests loaded")
		h.key(tcell.KeyRune, '?')
		shoot(h, "help", "On this page", "Everywhere")
		h.key(tcell.KeyEscape, 0)
		h.key(tcell.KeyDown, 0)
		h.key(tcell.KeyRune, 'd')
		h.key(tcell.KeyRune, '/')
		h.typeText("status")
		h.key(tcell.KeyEnter, 0)
		shoot(h, "json-find", "/status/ 1 of")
		h.key(tcell.KeyEscape, 0)
		h.key(tcell.KeyEscape, 0)
		h.waitFor("list", "2 ServiceRequests loaded")
		h.quit()
	})

	t.Run("related", func(t *testing.T) {
		h := big(openRelatedOfSR2(t, "act", nil))
		shoot(h, "related", "9 related resources")
		down(h, 2) // -> cp-1
		h.key(tcell.KeyEnter, 0)
		shoot(h, "careplan-orca", "CarePlan/cp-1 (ORCA act/fxc)", "Title:")
		h.key(tcell.KeyEscape, 0)
		h.waitFor("related", "9 related resources")
		down(h, 4) // -> q-1
		h.key(tcell.KeyEnter, 0)
		shoot(h, "questionnaire", "Questionnaire/q-1")
		h.key(tcell.KeyEscape, 0)
		h.waitFor("related", "9 related resources")
		h.key(tcell.KeyDown, 0) // -> qr-1
		h.key(tcell.KeyEnter, 0)
		shoot(h, "questionnaireresponse", "QuestionnaireResponse/qr-1")
		h.key(tcell.KeyEscape, 0)
		h.quit()
	})

	t.Run("history", func(t *testing.T) {
		h := big(openRelatedOfSR2(t, "act", nil))
		down(h, 3) // -> t-main
		h.key(tcell.KeyRune, 'h')
		shoot(h, "history", "History of Task/t-main (ORCA act/fxc)[3]")
		h.key(tcell.KeyEnter, 0)
		shoot(h, "history-diff", "Changed elements")
		h.key(tcell.KeyEscape, 0)
		h.key(tcell.KeyEscape, 0)
		h.waitFor("related", "9 related resources")
		h.key(tcell.KeyRune, 'a')
		shoot(h, "audit-trail", "Audit trail of Task/t-main (ORCA act/fxc)[2]")
		h.key(tcell.KeyEscape, 0)
		h.quit()
	})

	t.Run("patient", func(t *testing.T) {
		h := big(openPatientPage(t, "act"))
		shoot(h, "patient", "Platform CarePlans(act)[2]")
		h.key(tcell.KeyEnter, 0)
		shoot(h, "careplan-platform", "BSN:", "CarePlan/pf-cp-1")
		h.key(tcell.KeyEscape, 0)
		h.waitFor("patient", "Platform CarePlans(act)[2]")
		h.key(tcell.KeyRune, 's')
		down(h, 3)
		shoot(h, "careplan-status", "CHANGE CarePlan status (platform act)", "New:", "completed")
		h.key(tcell.KeyEscape, 0)
		h.quit()
	})

	t.Run("task", func(t *testing.T) {
		h := big(openTaskPage(t, "act", nil))
		shoot(h, "task", "pf-cp-1")
		h.key(tcell.KeyRune, 'm')
		shoot(h, "move", "MOVE event-basedOn", "From:")
		h.key(tcell.KeyEnter, 0)
		h.typeText("move")
		h.key(tcell.KeyEnter, 0)
		shoot(h, "move-done", "Moved.")
		h.quit()
	})

	t.Run("retarget", func(t *testing.T) {
		h := big(openSubTaskPage(t, "act"))
		h.key(tcell.KeyRune, 't')
		shoot(h, "retarget", "RETARGET a platform CarePlan", "its event-basedOn: Task/t-main → Task/t-sub2")
		h.key(tcell.KeyEscape, 0)
		h.quit()
	})

	t.Run("taskstatus", func(t *testing.T) {
		h := big(openRelatedOfSR2(t, "act", nil))
		down(h, 3) // -> t-main
		h.key(tcell.KeyRune, 's')
		down(h, 5)
		shoot(h, "task-status", "CHANGE Task status (ORCA act/fxc)", "New:", "on-hold")
		h.key(tcell.KeyEscape, 0)
		h.quit()
	})

	t.Run("delete", func(t *testing.T) {
		h := big(openRelatedOfSR2(t, "act", nil))
		h.key(tcell.KeyCtrlD, 0)
		shoot(h, "delete-servicerequest", "7 resource(s) will be deleted")
		h.key(tcell.KeyRune, 'h')
		shoot(h, "delete-hard", "7 resource(s) will be HARD deleted")
		h.key(tcell.KeyEscape, 0)
		h.waitFor("related", "9 related resources")
		down(h, 3) // -> t-main
		h.ctrl(tcell.KeyCtrlT)
		shoot(h, "delete-task", "DELETE Task/t-main and its subtasks", "4 resource(s) will be deleted")
		h.key(tcell.KeyEscape, 0)
		h.quit()
	})

	t.Run("purge", func(t *testing.T) {
		h := big(openList(t, "tst", nil))
		h.key(tcell.KeyRune, 'x')
		h.waitFor("deleted patients", "p-del-1")
		h.key(tcell.KeyDown, 0)
		h.key(tcell.KeyRune, ' ')
		shoot(h, "purge", "1 of 2 selected for hard delete")
		h.key(tcell.KeyEscape, 0)
		h.quit()
	})

	t.Run("browse", func(t *testing.T) {
		h := big(openList(t, "act", nil))
		h.key(tcell.KeyRune, 'b')
		shoot(h, "browse-roots", "Browse FHIR resources (ORCA act/fxc)", "Practitioner")
		h.key(tcell.KeyEnter, 0)
		shoot(h, "browse-list", "Patient[")
		h.key(tcell.KeyDown, 0)
		h.key(tcell.KeyEnter, 0)
		shoot(h, "browse-resource", "↳ under it", "Task.patient")
		h.key(tcell.KeyEscape, 0)
		h.key(tcell.KeyEscape, 0)
		h.waitFor("roots", "Browse FHIR resources (ORCA act/fxc)")
		h.key(tcell.KeyTab, 0)
		shoot(h, "browse-platform", "Browse FHIR resources (platform act)")
		h.key(tcell.KeyEscape, 0)
		h.quit()
	})
}

// screenTXT is the screen as text, with the same placeholders as the image and without
// trailing blanks.
func screenTXT(cells []tcell.SimCell, w, h int) string {
	lines := strings.Split(textOf(placeholders(cells, w, h), w, h), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

// screenSVG renders the simulated screen as an SVG image: one rectangle per run of background
// colour and one text element per run of style, each stretched to its cells so the columns
// line up whatever monospace font the viewer has.
func screenSVG(cells []tcell.SimCell, w, h int) string {
	const cw, ch, font = 8.4, 18.0, 14
	cells = placeholders(cells, w, h)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.1f %.1f">`+"\n",
		float64(w)*cw+16, float64(h)*ch+16, float64(w)*cw+16, float64(h)*ch+16)
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" rx="6" fill="#000000"/>`+"\n")
	fmt.Fprintf(&b, `<g transform="translate(8 8)" font-family="'Cascadia Mono','DejaVu Sans Mono',Menlo,Consolas,monospace" font-size="%d">`+"\n", font)

	type look struct {
		fg, bg string
		bold   bool
		under  bool
	}
	lookOf := func(c tcell.SimCell) (look, string) {
		fg, bg, attr := c.Style.Decompose()
		l := look{fg: colourHex(fg, "#d0d0d0"), bg: colourHex(bg, "#000000"), bold: attr&tcell.AttrBold != 0, under: attr&tcell.AttrUnderline != 0}
		if attr&tcell.AttrReverse != 0 {
			l.fg, l.bg = l.bg, l.fg
		}
		text := " "
		if len(c.Runes) > 0 && c.Runes[0] != 0 {
			text = string(c.Runes)
		}
		return l, text
	}
	for y := 0; y < h; y++ {
		// backgrounds
		for x := 0; x < w; {
			l, _ := lookOf(cells[y*w+x])
			end := x + 1
			for end < w {
				m, _ := lookOf(cells[y*w+end])
				if m.bg != l.bg {
					break
				}
				end++
			}
			if l.bg != "#000000" {
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`+"\n", float64(x)*cw, float64(y)*ch, float64(end-x)*cw, ch, l.bg)
			}
			x = end
		}
		// text
		for x := 0; x < w; {
			l, first := lookOf(cells[y*w+x])
			var run strings.Builder
			run.WriteString(first)
			end := x + 1
			for end < w {
				m, text := lookOf(cells[y*w+end])
				if m.fg != l.fg || m.bold != l.bold || m.under != l.under {
					break
				}
				run.WriteString(text)
				end++
			}
			if text := run.String(); strings.TrimSpace(text) != "" {
				attrs := ""
				if l.bold {
					attrs += ` font-weight="bold"`
				}
				if l.under {
					attrs += ` text-decoration="underline"`
				}
				fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="%s" textLength="%.1f" lengthAdjust="spacingAndGlyphs" xml:space="preserve"%s>%s</text>`+"\n",
					float64(x)*cw, float64(y)*ch+ch*0.75, l.fg, float64(end-x)*cw, attrs, html.EscapeString(text))
			}
			x = end
		}
	}
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}

func colourHex(c tcell.Color, fallback string) string {
	if c == tcell.ColorDefault {
		return fallback
	}
	r, g, bl := c.RGB()
	if r < 0 {
		return fallback
	}
	return fmt.Sprintf("#%02x%02x%02x", r, g, bl)
}

// shown replaces what only the test setup has (the fake stores' random ports, the fixture
// configuration's name) with what a user would see, so a regenerated image only differs when
// the screen does. The replacement keeps the cells' style and takes the room of the original
// plus the blanks after it.
var shown = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`http://127\.0\.0\.1:\d+ *`), "https://fhir-store.example"},
	{regexp.MustCompile(`Config: fixture *`), "Config: ~/.o3a/config.json"},
	// backup directories: the test's temporary directory and the time of the run
	{regexp.MustCompile(`/tmp/TestScreenshots[^/ ]*/[0-9]+/[0-9]{8}_[0-9]{6}(\S*)`), "~/.o3a/20261127_101500$1"},
}

func placeholders(in []tcell.SimCell, w, h int) []tcell.SimCell {
	cells := append([]tcell.SimCell(nil), in...)
	for y := 0; y < h; y++ {
		row := cells[y*w : (y+1)*w]
		var line []rune
		for _, c := range row {
			if len(c.Runes) == 1 && c.Runes[0] != 0 {
				line = append(line, c.Runes[0])
			} else {
				line = append(line, ' ') // a blank, or a cell that is not one plain rune: never matched
			}
		}
		for _, sub := range shown {
			for _, at := range sub.re.FindAllStringIndex(string(line), -1) {
				start := len([]rune(string(line)[:at[0]]))
				n := len([]rune(string(line)[at[0]:at[1]]))
				with := []rune(sub.re.ReplaceAllString(string(line)[at[0]:at[1]], sub.with))
				if len(with) > n {
					continue // no room: leave it as it is
				}
				// The padding looks like what follows the match, so a shorter replacement does
				// not leave a run of styled blanks whose length depends on the original.
				text, pad := row[start].Style, tcell.StyleDefault
				if start+n < w {
					pad = row[start+n].Style
				}
				for i := 0; i < n; i++ {
					c := tcell.SimCell{Runes: []rune{' '}, Style: pad}
					if i < len(with) {
						c = tcell.SimCell{Runes: []rune{with[i]}, Style: text}
					}
					row[start+i] = c
				}
			}
		}
	}
	return cells
}

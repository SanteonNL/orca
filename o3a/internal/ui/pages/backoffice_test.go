package pages

import (
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// browserLog replaces the real browser: it records what would have been opened.
func browserLog(h *harness) *[]string {
	var opened []string
	h.app.Session.OpenURL = func(url string) error {
		opened = append(opened, url)
		return nil
	}
	return &opened
}

func TestOpenPlatformCarePlanInBackoffice(t *testing.T) {
	t.Parallel()
	h := openPatientPage(t, "act") // the fixture configures a Backoffice for act only
	opened := browserLog(h)
	h.expectKeys("patient page", []string{"<o>", "Open in Backoffice"}, nil)

	// From the list of platform CarePlans.
	h.key(tcell.KeyRune, 'o')
	h.waitFor("opened", "Opened in the browser:", "https://backoffice.act.example/careplans/pf-cp-1")

	// From the details page of another one.
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.waitFor("details", "CarePlan/pf-cp-2 (platform act)")
	h.expectKeys("platform CarePlan", []string{"<o>", "open in Backoffice"}, nil)
	h.key(tcell.KeyRune, 'o')
	h.waitFor("opened from details", "Opened in the browser:", "/careplans/pf-cp-2")

	if got := strings.Join(*opened, " "); got != "https://backoffice.act.example/careplans/pf-cp-1 https://backoffice.act.example/careplans/pf-cp-2" {
		t.Errorf("opened = %q", got)
	}

	// When the browser cannot be started, the address is shown so it can be copied.
	h.app.Session.OpenURL = func(string) error { return errors.New("no browser here") }
	h.key(tcell.KeyRune, 'o')
	h.waitFor("failed", "Could not open the browser:", "no browser here", "https://backoffice.act.example/careplans/pf-cp-2")
	h.key(tcell.KeyEscape, 0)
	h.quit()
	if h.deletes.List() != "" || h.puts.List() != "" {
		t.Errorf("opening the Backoffice wrote to a store: orca %q platform %q", h.deletes.List(), h.puts.List())
	}
}

func TestBackofficeNeedsToBeConfigured(t *testing.T) {
	t.Parallel()
	h := openPatientPage(t, "tst") // no backofficeUrl in the fixture
	opened := browserLog(h)
	h.key(tcell.KeyRune, 'o')
	h.waitFor("not configured", "no Backoffice configured for tst", "backofficeUrl")
	if len(*opened) != 0 {
		t.Errorf("opened %v without a configured Backoffice", *opened)
	}
	h.quit()
}

// An ORCA CarePlan has no page in the Backoffice: its details page does not offer the key.
func TestOrcaCarePlanIsNotOpenedInBackoffice(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	opened := browserLog(h)
	h.selectRow("cp-1")
	h.key(tcell.KeyEnter, 0)
	text := h.waitFor("orca careplan", "CarePlan/cp-1 (ORCA act/fxc)", "2 item(s)")
	if strings.Contains(text, "Backoffice") {
		t.Error("the ORCA CarePlan page offers the Backoffice")
	}
	h.key(tcell.KeyRune, 'o')
	h.waitFor("unchanged", "CarePlan/cp-1 (ORCA act/fxc)", "2 item(s)")
	if len(*opened) != 0 {
		t.Errorf("opened %v for an ORCA CarePlan", *opened)
	}
	h.quit()
}

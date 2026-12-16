package pages

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestResourceHistory(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.expectKeys("ServiceRequest page", []string{"<h>", "History", "<a>", "Audit trail"}, nil)
	h.selectRow("t-main")
	h.key(tcell.KeyRune, 'h')
	// Newest first, whatever order the store sent them in; the oldest is the creation.
	text := h.waitFor("history", "History of Task/t-main (ORCA act/fxc)[3]", "VERSION", "CHANGE", "WHEN",
		"accepted", "received", "requested", "created", "updated", "3 version(s), newest first")
	if !(strings.Index(text, "accepted") < strings.Index(text, "received") && strings.Index(text, "received") < strings.Index(text, "requested")) {
		t.Errorf("versions are not listed newest first")
	}

	// <enter> on the newest version: what it changed compared with the one before.
	h.key(tcell.KeyEnter, 0)
	text = h.waitFor("diff", "Task/t-main version 3 (ORCA act/fxc)", "Compared with:", "version 2", "Changed elements[2]",
		"ELEMENT", "BEFORE", "AFTER", "status", "received", "accepted", "for.reference", "Patient/p2")
	for _, unchanged := range []string{"focus.reference", "owner.display", "meta.versionId", "meta.lastUpdated"} {
		if strings.Contains(text, unchanged) {
			t.Errorf("%s did not change (or always changes) and must not be listed", unchanged)
		}
	}
	h.key(tcell.KeyRune, 'd') // the whole version
	h.waitFor("version json", "Task/t-main version 3 (ORCA act/fxc)", `"status": "accepted"`)
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.waitFor("history again", "History of Task/t-main")

	// The first version has nothing before it: everything in it is new.
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.waitFor("first version", "Task/t-main version 1 (ORCA act/fxc)", "this is the first version", "status", "requested")
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related", "9 related resources")
	h.quit()
	if h.deletes.List() != "" || h.puts.List() != "" {
		t.Errorf("looking at history wrote: orca %q platform %q", h.deletes.List(), h.puts.List())
	}
}

func TestResourceAuditTrail(t *testing.T) {
	t.Parallel()
	h := openRelatedOfSR2(t, "act", nil)
	h.selectRow("t-main")
	h.key(tcell.KeyRune, 'a')
	h.waitFor("audit trail", "Audit trail of Task/t-main (ORCA act/fxc)[2]", "RECORDED", "ACTION", "WHO",
		"update", "RESTful Operation update", "success", "Dr. A. Jansen", "ORCA",
		"create", "serious failure", "integration-user", "2 audit event(s), newest first")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("audit event json", "AuditEvent/ae-2 (ORCA act/fxc)", `"action": "U"`)
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyEscape, 0)

	// A resource nobody logged anything about.
	h.waitFor("related", "9 related resources")
	h.selectRow("t-sub2")
	h.key(tcell.KeyRune, 'a')
	h.waitFor("empty trail", "Audit trail of Task/t-sub2 (ORCA act/fxc)[0]", "no audit events that mention this resource")
	h.key(tcell.KeyDown, 0) // an empty table must not freeze
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related again", "9 related resources")
	h.quit()
}

// The same two keys work wherever one resource is shown: here on the task page, for the Task.
func TestHistoryFromTheTaskPage(t *testing.T) {
	t.Parallel()
	h := openTaskPage(t, "act", nil)
	h.expectKeys("task page", []string{"<h>", "Task history", "<a>", "Task audit trail"}, nil)
	h.key(tcell.KeyRune, 'h')
	h.waitFor("history", "History of Task/t-main (ORCA act/fxc)[3]")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("task page", "Platform CarePlans referencing this Task(act)[1]")
	h.quit()
}

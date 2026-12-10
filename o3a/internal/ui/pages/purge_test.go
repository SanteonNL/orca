package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"o3a/internal/ui"
)

// The built-in configuration enables purging for tst only.
func openList(t *testing.T, env string, setup func(app *ui.App)) *harness {
	t.Helper()
	h := startUI(t, func(app *ui.App) {
		if setup != nil {
			setup(app)
		}
		app.Connect(env, "fxc")
	})
	h.waitFor("list", "ServiceRequests("+env+"/fxc)[2]", "2 ServiceRequests loaded")
	return h
}

func TestPurgeSoftDeletedPatients(t *testing.T) {
	t.Parallel()
	h := openList(t, "tst", nil)
	h.key(tcell.KeyRune, 'x')
	// p-del-2 was deleted last, so it is listed first, with the name of its newest real version.
	// p-alive-3 was never deleted and p-back-4 was restored after its delete: neither is listed.
	text := h.waitFor("deleted patients", "Soft-deleted Patients in ORCA tst/fxc[2]", "p-del-1", "Anna Test",
		"p-del-2", "Carla Test", "0 of 2 selected for hard delete", "[ ]")
	for _, absent := range []string{"p-alive-3", "p-back-4", "Carla-old", "[x]"} {
		if strings.Contains(text, absent) {
			t.Errorf("%q must not be on the page", absent)
		}
	}
	if strings.Index(text, "p-del-2") > strings.Index(text, "p-del-1") {
		t.Error("most recently deleted Patient should be listed first")
	}

	// Nothing is selected by default, so enter does nothing yet.
	h.key(tcell.KeyEnter, 0)
	h.waitFor("nothing selected", "Nothing selected")
	if got := h.deletes.List(); got != "" {
		t.Fatalf("purged without a selection: %s", got)
	}

	h.selectRow("p-del-1")
	h.key(tcell.KeyRune, ' ')
	h.waitFor("one selected", "1 of 2 selected for hard delete", "[x]")

	h.key(tcell.KeyEnter, 0)
	h.typeText("delete") // not the purge phrase
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing purged", "did not match 'purge'")
	if got := h.deletes.List(); got != "" {
		t.Fatalf("purged without confirmation: %s", got)
	}

	h.key(tcell.KeyEnter, 0)
	h.typeText("purge")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("purged", "Purged 1 Patient(s).", "Last versions saved in:", "purged")
	// Only the picked Patient, and as a hard delete.
	if got := h.deletes.List(); got != "Patient/p-del-1?hardDelete=true" {
		t.Errorf("DELETEs = %q", got)
	}
	backup, _ := filepath.Glob(filepath.Join(h.app.Session.BackupRoot, "*_tst_fxc_o3a-purge-patients", "Patient_p-del-1.json"))
	if len(backup) != 1 {
		t.Fatalf("no backup of the purged Patient's last version")
	}
	if data, _ := os.ReadFile(backup[0]); !strings.Contains(string(data), `"Anna"`) {
		t.Errorf("backup does not hold the last version: %s", data)
	}

	h.key(tcell.KeyRune, 'r') // rescan: the purged Patient has no history left
	text = h.waitFor("rescanned", "Soft-deleted Patients in ORCA tst/fxc[1]", "p-del-2", "0 of 1 selected")
	if strings.Contains(text, "p-del-1") {
		t.Error("purged Patient is still listed")
	}
	h.key(tcell.KeyEscape, 0)
	h.waitFor("back on list", "2 ServiceRequests loaded")
	h.quit()
}

func TestPurgeOnlyWhereTheConfigurationEnablesIt(t *testing.T) {
	t.Parallel()
	// act: writes are allowed, but purging is not switched on.
	h := openList(t, "act", nil)
	h.key(tcell.KeyRune, 'x')
	h.waitFor("not enabled", "Purging soft-deleted Patients is not enabled for this environment", "allowPurge")
	if strings.Contains(h.text(), "Soft-deleted Patients in ORCA") {
		t.Error("purge page opened in an environment without allowPurge")
	}
	h.quit()

	// prd: protected, and not switched on either, even with the write flag.
	h = openList(t, "prd", func(app *ui.App) { app.Session.AllowProtectedWrites = true })
	h.key(tcell.KeyRune, 'x')
	h.waitFor("not enabled in prd", "Purging soft-deleted Patients is not enabled")
	h.quit()
	if got := h.deletes.List(); got != "" {
		t.Errorf("DELETEs = %q", got)
	}

	// A protected environment that does switch it on still needs the write flag.
	h = openList(t, "prd", func(app *ui.App) { app.Session.Cfg.Env("prd").AllowPurge = true })
	h.key(tcell.KeyRune, 'x')
	h.waitFor("protected", "Purging soft-deleted Patients is disabled: prd is protected")
	h.quit()
}

// Without backupDir a purge keeps no copy of the Patients it removes, and its phrase says so.
func TestPurgeWithoutBackupDirSaysSo(t *testing.T) {
	t.Parallel()
	h := openList(t, "tst", func(app *ui.App) { app.Session.BackupRoot = "" })
	h.key(tcell.KeyRune, 'x')
	h.waitFor("deleted patients", "p-del-1", "Type 'purge without backup' and press enter")
	h.selectRow("p-del-1")
	h.key(tcell.KeyRune, ' ')
	h.waitFor("one selected", "1 of 2 selected for hard delete (cannot be undone, no backup is kept)")

	h.key(tcell.KeyEnter, 0)
	h.typeText("purge")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("mismatch", "Nothing purged", "did not match 'purge without backup'")
	h.key(tcell.KeyEnter, 0)
	h.typeText("purge without backup")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("purged", "Purged 1 Patient(s).", "No backup was kept.")
	h.quit()
}

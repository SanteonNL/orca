package main

// These tests check the rules of CLAUDE.md that can be read from the source, so breaking one
// fails `go test ./...` with a message that says what to do instead. When a check is wrong
// for a new case, change the allow-list here with a reason, not the rule in silence.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// sourceFile is one parsed non-test Go file, with its path relative to the module root.
type sourceFile struct {
	path string
	fset *token.FileSet
	file *ast.File
}

func (f sourceFile) at(n ast.Node) string {
	return f.path + ":" + strconv.Itoa(f.fset.Position(n.Pos()).Line)
}

// sources parses every non-test Go file of the application (main.go and internal/), leaving
// out the test-only packages.
func sources(t *testing.T) []sourceFile {
	t.Helper()
	var files []sourceFile
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch path {
			case "doc", ".vscode", ".claude", "internal/fakefhir", "internal/config/configtest":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		files = append(files, sourceFile{filepath.ToSlash(path), fset, file})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 20 {
		t.Fatalf("found only %d source files: is the test running from the module root?", len(files))
	}
	return files
}

// calls returns the calls of a method or function with the given name, in any file.
func calls(files []sourceFile, name string, visit func(f sourceFile, call *ast.CallExpr)) {
	for _, f := range files {
		ast.Inspect(f.file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				switch fun := call.Fun.(type) {
				case *ast.SelectorExpr:
					if fun.Sel.Name == name {
						visit(f, call)
					}
				case *ast.Ident:
					if fun.Name == name {
						visit(f, call)
					}
				}
			}
			return true
		})
	}
}

// Key handlers of tables go through widgets.SetKeys: tview's Table spins forever (100% CPU,
// frozen app) on a navigation key when it has no selectable row, and SetKeys guards that.
func TestTablesGetTheirKeysThroughSetKeys(t *testing.T) {
	allowed := map[string]string{
		"internal/ui/widgets/widgets.go": "SetKeys itself",
		"internal/ui/app.go":             "the application-wide help key",
		"internal/ui/help.go":            "the help is a TextView",
		"internal/ui/pages/json.go":      "the JSON view is a TextView",
	}
	calls(sources(t), "SetInputCapture", func(f sourceFile, call *ast.CallExpr) {
		if _, ok := allowed[f.path]; !ok {
			t.Errorf("%s: SetInputCapture: give a table its keys with widgets.SetKeys; for a widget that is not a table, add the file to the allow-list in this test with the reason", f.at(call))
		}
	})
}

// The write gate is set in one place only: ui.Session decides, per environment, whether a
// client may write, and makes the platform client delete-free and CarePlan-update-only.
func TestOnlyTheSessionOpensTheWriteGate(t *testing.T) {
	guarded := map[string]bool{"AllowWrites": true, "ForbidDelete": true, "UpdateOnly": true}
	for _, f := range sources(t) {
		if f.path == "internal/ui/session.go" || strings.HasPrefix(f.path, "internal/fhir/") {
			continue
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					if sel, ok := lhs.(*ast.SelectorExpr); ok && guarded[sel.Sel.Name] {
						t.Errorf("%s: %s is set outside ui/session.go; every modifying feature goes through Session (WritesAllowedIn, Platform)", f.at(n), sel.Sel.Name)
					}
				}
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok && guarded[key.Name] {
					t.Errorf("%s: %s is set outside ui/session.go; every modifying feature goes through Session (WritesAllowedIn, Platform)", f.at(n), key.Name)
				}
			}
			return true
		})
	}
}

// Deleting and purging only ever touch the ORCA store: nothing in their code may get hold of
// the platform client.
func TestDeletesNeverUseThePlatformStore(t *testing.T) {
	deleting := map[string]bool{
		"internal/ui/pages/delete.go": true,
		"internal/ui/pages/purge.go":  true,
		"internal/orca/deleteplan.go": true,
		"internal/orca/taskdelete.go": true,
		"internal/orca/purge.go":      true,
	}
	for _, f := range sources(t) {
		if !deleting[f.path] {
			continue
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Platform" || sel.Sel.Name == "NewPlatformClient") {
				t.Errorf("%s: %s in delete code: deletes only use Session.Orca, never the platform store", f.at(n), sel.Sel.Name)
			}
			return true
		})
	}
}

// The status line carries state; keys are advertised in the header (KeyHinter) and the help.
// The one exception is the transient "<esc> to cancel" while a request is in flight.
func TestTheStatusLineNamesNoKeys(t *testing.T) {
	key := regexp.MustCompile(`<[a-z?/-]+>`)
	calls(sources(t), "SetStatus", func(f sourceFile, call *ast.CallExpr) {
		ast.Inspect(call, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, _ := strconv.Unquote(lit.Value)
			if found := key.FindString(strings.ReplaceAll(text, "<esc> to cancel", "")); found != "" {
				t.Errorf("%s: status text names the key %s: list keys in the page's Keys() (header and help) instead", f.at(lit), found)
			}
			return true
		})
	})
}

// No environment or tenant is built in: they all come from ~/.o3a/config.json. The names
// below are the ones the test fixture uses; outside tests they may only appear in the
// placeholder template that --init-config writes.
func TestNoEnvironmentOrTenantNamesInTheCode(t *testing.T) {
	names := map[string]bool{"dev": true, "tst": true, "act": true, "prd": true, "fxc": true, "mck": true, "dmo": true}
	for _, f := range sources(t) {
		ast.Inspect(f.file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, _ := strconv.Unquote(lit.Value)
			if f.path == "internal/config/config.go" && strings.Contains(text, `"environments"`) {
				return true // config.Template
			}
			text = strings.ReplaceAll(text, "allow-prd-writes", "") // the old name of --allow-protected-writes, kept working
			for _, word := range regexp.MustCompile(`[a-z]+`).FindAllString(text, -1) {
				if names[word] {
					t.Errorf("%s: %q names an environment or tenant; take it from the configuration (Session.Env, Session.Tenant) instead", f.at(lit), word)
				}
			}
			return true
		})
	}
}

// Dependencies point one way: ui → platform → orca → fhir. ORCA is the main target and knows
// nothing about the platform; the platform builds on ORCA (its CarePlans point at ORCA Tasks).
func TestDependenciesPointOneWay(t *testing.T) {
	forbidden := map[string][]string{ // package directory -> packages it must not import
		"internal/fhir":     {"o3a/internal/orca", "o3a/internal/platform", "o3a/internal/ui"},
		"internal/orca":     {"o3a/internal/platform", "o3a/internal/ui"},
		"internal/platform": {"o3a/internal/ui"},
		"internal/config":   {"o3a/internal/orca", "o3a/internal/platform", "o3a/internal/ui"},
	}
	for _, f := range sources(t) {
		banned := forbidden[filepath.ToSlash(filepath.Dir(f.path))]
		for _, imp := range f.file.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			for _, b := range banned {
				if path == b || strings.HasPrefix(path, b+"/") {
					t.Errorf("%s: imports %s; dependencies point one way: ui → platform → orca → fhir", f.at(imp), path)
				}
			}
		}
	}
}

// Patient data is never written locally, except the backup of a hard delete or purge into the
// configured backupDir: local files can end up in synced or replicated profiles. Updates and
// soft deletes rely on the store's own history. Writing files is therefore only allowed here.
func TestPatientDataIsNotWrittenLocally(t *testing.T) {
	allowed := map[string]string{
		"internal/config/config.go":   "--init-config writes the configuration template",
		"internal/config/last.go":     "last.json: the last environment and tenant, no patient data",
		"internal/orca/write.go":      "WriteJSON, used only by the backups below",
		"internal/orca/deleteplan.go": "WriteBackup: hard delete into backupDir",
		"internal/orca/purge.go":      "WritePurgeBackup: purge into backupDir",
		"internal/ui/pages/delete.go": "calls WriteBackup, only for a hard delete with backupDir",
		"internal/ui/pages/purge.go":  "calls WritePurgeBackup, only with backupDir",
	}
	writers := []string{"WriteFile", "Create", "OpenFile", "Mkdir", "MkdirAll", "MkdirTemp", "CreateTemp",
		"WriteJSON", "WriteBackup", "WritePurgeBackup"}
	files := sources(t)
	for _, name := range writers {
		calls(files, name, func(f sourceFile, call *ast.CallExpr) {
			if _, ok := allowed[f.path]; !ok {
				t.Errorf("%s: %s writes to disk; o3a keeps no local copy of patient data except a hard delete's or purge's backup in backupDir (the store's history has the rest)", f.at(call), name)
			}
		})
	}
}

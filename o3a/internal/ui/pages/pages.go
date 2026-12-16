// Package pages contains the screens of o3a, one per file. Each page implements ui.Page,
// owns its own widgets and state, and reaches the rest of the application only through
// ui.App (navigation, status line, session).
//
// Pages do not know each other. Two small registries keep it that way:
//   - openers: which page opens for which resource type in the related-resources list;
//   - deleteAction / moveAction: modifying features plug themselves into the page they act on;
//   - listKeys: other top-level pages hang themselves under a key of the ServiceRequest list.
//
// Adding a page for another resource type is a new file with an init() that registers it.
package pages

import (
	"o3a/internal/orca"
	"o3a/internal/ui"
)

// Install plugs the pages into the shell and shows the root page (the ServiceRequest list).
func Install(app *ui.App) {
	app.Home = func(a *ui.App) ui.Page { return newListPage(a) }
	app.ShowHome()
}

// srContext is what a sub-resource page may know about the ServiceRequest page it was opened
// from: the ServiceRequest, its related resources as currently loaded, and how to reload them.
type srContext struct {
	SR     *orca.ServiceRequest
	Rows   func() []*orca.Resource
	Reload func()
	Page   ui.Page // the ServiceRequest page itself
}

// backAndReload returns to the ServiceRequest page, however many pages were opened on top of
// it, and reloads it. Pages that changed something in the store end with this, because what
// the pages in between show no longer matches the store.
func (sc srContext) backAndReload(app *ui.App) {
	if sc.Page != nil && app.PopTo(sc.Page) && sc.Reload != nil {
		sc.Reload()
	}
}

// opener opens the page for one resource of the related-resources list.
type opener func(app *ui.App, sc srContext, r *orca.Resource)

// openers maps a FHIR resource type to its page. Types without one show their JSON.
var openers = map[string]opener{}

func register(o opener, resourceTypes ...string) {
	for _, t := range resourceTypes {
		openers[t] = o
	}
}

// listKeys are extra keys on the ServiceRequest list that open another top-level page.
var listKeys = map[rune]func(app *ui.App){}

// Modifying features, set by the file that implements them (nil: not available).
var (
	deleteAction func(p *relatedPage)
	// taskDeleteAction deletes the Task selected on a ServiceRequest's page (nil when no row
	// is selected), together with the Tasks that are partOf it.
	taskDeleteAction func(p *relatedPage, selected *orca.Resource)
	moveAction       func(p *platformPage)
	// carePlanStatusAction changes the status of the platform CarePlan selected on a patient page.
	carePlanStatusAction func(p *platformPage)
	// retargetAction points one of the patient's platform CarePlans at the Task of a task page.
	retargetAction func(p *platformPage)
	// taskStatusAction changes the status of an ORCA Task; from is the page the key was pressed on.
	taskStatusAction func(app *ui.App, sc srContext, task *orca.Resource, from ui.Page)
)

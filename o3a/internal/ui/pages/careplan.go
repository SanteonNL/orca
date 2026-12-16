package pages

import (
	"o3a/internal/orca"
	"o3a/internal/platform"
	"o3a/internal/ui"

	"github.com/rivo/tview"
)

func init() { register(openCarePlan, "CarePlan") }

// openCarePlan shows an ORCA CarePlan from the related-resources list: its details and its
// activities, each marked with whether it belongs to the current ServiceRequest.
func openCarePlan(app *ui.App, sc srContext, cp *orca.Resource) {
	showCarePlan(app, sc, cp, cp.Key()+app.Session.OrcaLabel(), "", nil, "")
}

// openPlatformCarePlan shows a CarePlan of the platform store, from the patient or task page.
// The panel of that Patient or Task (from) stays visible above the CarePlan.
func openPlatformCarePlan(app *ui.App, sc srContext, cp *platform.CarePlan, from *panelSpec) {
	res, err := orca.ParseResource(cp.Raw)
	if err != nil {
		showJSON(app, "CarePlan/"+cp.ID+app.Session.PlatformLabel(), cp.Raw)
		return
	}
	showCarePlan(app, sc, res, "CarePlan/"+cp.ID+app.Session.PlatformLabel(), cp.Conditions, from, cp.ID)
}

// openInBackoffice opens a platform CarePlan's page in the Backoffice web application, in the
// user's browser, and says so (or why not) in the status line of the page it was asked from.
func openInBackoffice(app *ui.App, from ui.Page, carePlanID string) {
	link, err := app.Session.BackofficeCarePlanURL(carePlanID)
	if err != nil {
		app.SetStatus(from, "[red]"+tview.Escape(err.Error()))
		return
	}
	if err := app.Session.OpenURL(link); err != nil {
		app.SetStatus(from, "[red]Could not open the browser:[-] "+tview.Escape(err.Error())+" — the page is "+tview.Escape(link))
		return
	}
	app.SetStatus(from, "[green]Opened in the browser:[-] "+tview.Escape(link))
}

// showCarePlan shows a CarePlan's details and activities. backofficeID is the id of a platform
// CarePlan, which can be opened in the Backoffice; it is empty for an ORCA CarePlan.
func showCarePlan(app *ui.App, sc srContext, cp *orca.Resource, title, conditions string, above *panelSpec, backofficeID string) {
	known := map[string]*orca.Resource{}
	for _, r := range sc.Rows() {
		if r.Raw != nil {
			known[r.Key()] = r
		}
	}
	spec := detailTable{
		Title:   title,
		Details: carePlanDetails(cp, conditions, backofficeID != ""),
		What:    "Activities",
		Headers: orca.CarePlanActivityHeaders,
		Rows:    cp.CarePlanActivities(known),
		Raw:     cp.Raw,
		Above:   above,
	}
	spec.Ref = &resourceRef{Type: "CarePlan", ID: cp.ID, Platform: backofficeID != ""}
	if backofficeID != "" {
		spec.OpenHint = "open in Backoffice"
		spec.Open = func(from ui.Page) { openInBackoffice(app, from, backofficeID) }
	}
	openDetailTable(app, spec)
}

// carePlanDetails is the CarePlan panel: platform CarePlans also show the ORCA Tasks they are
// based on (their event-basedOn extensions).
func carePlanDetails(cp *orca.Resource, conditions string, onPlatform bool) [][2]string {
	if onPlatform {
		return platform.CarePlanDetails(cp, conditions)
	}
	return cp.CarePlanDetails(conditions)
}

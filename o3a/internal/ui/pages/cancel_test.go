package pages

import (
	"net/http"
	"net/http/httptest"
	"o3a/internal/fakefhir"
	"o3a/internal/fhir"
	"o3a/internal/ui"
	"sync"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestEscCancelsInFlightRequests(t *testing.T) {
	t.Parallel()
	var blockList, blockTasks, blockPlatform bool
	var mu sync.Mutex
	blocked := func(flag *bool) bool { mu.Lock(); defer mu.Unlock(); return *flag }
	set := func(flag *bool, v bool) { mu.Lock(); *flag = v; mu.Unlock() }

	var orcaAborted, platformAborted chan string
	h := startUI(t, func(app *ui.App) {
		orca, _ := fakefhir.StoreRecording(t)
		var orcaSrv, platformSrv *httptest.Server
		orcaSrv, orcaAborted = fakefhir.Blocking(t, orca, func(r *http.Request) bool {
			return (r.URL.Path == "/ServiceRequest" && r.URL.Query().Get("ct") != "" && blocked(&blockList)) ||
				(r.URL.Path == "/Task" && blocked(&blockTasks))
		})
		platformSrv, platformAborted = fakefhir.Blocking(t, fakefhir.Platform(t), func(r *http.Request) bool { return blocked(&blockPlatform) })
		app.Session.NewClient = func(env, tenant string) (*fhir.Client, error) { return fakefhir.Client(orcaSrv), nil }
		app.Session.NewPlatformClient = func(env string) (*fhir.Client, error) { return fakefhir.Client(platformSrv), nil }
		set(&blockList, true) // the second page of the listing hangs
		app.Connect("act", "fxc")
	})

	// 1. Listing: esc stops the request, keeps the first page and stays on the list.
	h.waitFor("list loading", "Loading… 1 ServiceRequests so far", "<esc> to cancel", "sr-1")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("list cancelled", "Request cancelled", "(1 ServiceRequests loaded)", "ServiceRequests(act/fxc)[1]", "sr-1")
	fakefhir.ExpectAbort(t, orcaAborted, "/ServiceRequest")
	set(&blockList, false)
	h.key(tcell.KeyRune, 'r')
	h.waitFor("list reloaded", "2 ServiceRequests loaded", "sr-2")

	// 2. Related resources: first esc cancels and stays on the page, second esc goes back.
	set(&blockTasks, true)
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.waitFor("related loading", "ServiceRequest/sr-2 ", "Loading related resources", "<esc> to cancel")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("related cancelled", "ServiceRequest/sr-2 ", "Related resources[0]", "Request cancelled")
	fakefhir.ExpectAbort(t, orcaAborted, "/Task")
	h.key(tcell.KeyCtrlD, 0) // nothing loaded: deleting must not be offered
	h.waitFor("no delete", "Related resources are not loaded")
	set(&blockTasks, false)
	h.key(tcell.KeyRune, 'r')
	h.waitFor("related reloaded", "9 related resources")

	// 3. Patient page (platform store): same two-step esc.
	set(&blockPlatform, true)
	h.key(tcell.KeyDown, 0) // -> Patient
	h.key(tcell.KeyEnter, 0)
	h.waitFor("patient loading", "Patient/p2 (ORCA act/fxc)", "Looking up platform Patient", "<esc> to cancel")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("patient cancelled", "Patient/p2 (ORCA act/fxc)", "Request cancelled")
	fakefhir.ExpectAbort(t, platformAborted, "/Patient/_search")
	set(&blockPlatform, false)
	h.key(tcell.KeyRune, 'r')
	h.waitFor("patient reloaded", "2 platform CarePlans for 1 platform Patient(s)")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("back on related", "9 related resources")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("back on list", "2 ServiceRequests loaded")
	h.quit()
}

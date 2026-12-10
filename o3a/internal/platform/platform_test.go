package platform

import (
	"context"
	"o3a/internal/fakefhir"
	"o3a/internal/fhir"
	"strings"
	"testing"
)

func TestMovePreconditionsChangeNothing(t *testing.T) {
	orcaSrv, orcaLog := fakefhir.StoreRecording(t)
	platformSrv, puts := fakefhir.PlatformRecording(t)
	orcaClient, platformClient := fakefhir.Client(orcaSrv), fakefhir.Client(platformSrv)
	orcaClient.AllowWrites, platformClient.AllowWrites = true, true
	ctx := context.Background()

	for name, c := range map[string]struct{ task, from, to, wantErr string }{
		"other patient's CarePlan":   {"t-main", "pf-cp-1", "pf-cp-other", "do not belong to the same platform Patient"},
		"source lacks the extension": {"t-main", "pf-cp-2", "pf-cp-1", "no longer has an event-basedOn extension"},
		"same CarePlan":              {"t-main", "pf-cp-1", "pf-cp-1", "are the same"},
		"unknown Task":               {"t-nope", "pf-cp-1", "pf-cp-2", "reading Task/t-nope"},
	} {
		out, err := MoveEventBasedOn(ctx, orcaClient, platformClient, c.task, c.from, c.to)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.wantErr)
		}
		if out.Applied != 0 {
			t.Errorf("%s: %d resources updated", name, out.Applied)
		}
	}
	if puts.List() != "" || orcaLog.List() != "" {
		t.Errorf("failed preconditions still wrote: platform %q orca %q", puts.List(), orcaLog.List())
	}
}

func retargetStores(t *testing.T) (orcaClient, platformClient *fhir.Client, orcaLog, puts *fakefhir.Log) {
	t.Helper()
	orcaSrv, orcaLog := fakefhir.StoreRecording(t)
	platformSrv, puts := fakefhir.PlatformRecording(t)
	orcaClient, platformClient = fakefhir.Client(orcaSrv), fakefhir.Client(platformSrv)
	orcaClient.AllowWrites, platformClient.AllowWrites = true, true
	return orcaClient, platformClient, orcaLog, puts
}

// The CarePlan references a Task that is not in this ORCA store: there is nothing to cancel.
// The address is copied whole from a CarePlan that already references the selected Task.
func TestRetargetWhenTheOldTaskDoesNotExist(t *testing.T) {
	orcaClient, platformClient, orcaLog, puts := retargetStores(t)
	ctx := context.Background()
	// pf-cp-2 gets a single reference, to a Task that does not exist here.
	if _, err := platformClient.Update(ctx, "CarePlan", "pf-cp-2", []byte(`{"resourceType":"CarePlan","id":"pf-cp-2","meta":{"versionId":"2"},
	  "status":"draft","subject":{"reference":"Patient/pf-p1"},
	  "extension":[{"url":"http://hl7.org/fhir/StructureDefinition/event-basedOn","valueReference":{"reference":"https://elsewhere.example/orca/cps/other/Task/t-gone"}}]}`), "2"); err != nil {
		t.Fatal(err)
	}

	out, err := RetargetCarePlan(ctx, orcaClient, platformClient, "fxc", "t-main", "pf-cp-2", []string{"pf-p1"})
	if err != nil {
		t.Fatalf("retarget: %v (steps %v)", err, out.Steps)
	}
	steps := strings.Join(out.Steps, " | ")
	for _, want := range []string{
		"1/3 done: CarePlan/pf-cp-2: event-basedOn Task/t-gone → Task/t-main",
		"address taken from CarePlan/pf-cp-1, which references this Task",
		"2/3 done: set ORCA Task/t-main status accepted → in-progress",
		"3/3 skipped: old Task/t-gone does not exist in this ORCA store",
	} {
		if !strings.Contains(steps, want) {
			t.Errorf("steps lack %q: %s", want, steps)
		}
	}
	if got := orcaLog.List(); got != "PUT Task/t-main status=in-progress" {
		t.Errorf("ORCA writes = %q", got)
	}
	if got := puts.List(); got != "CarePlan/pf-cp-2 CarePlan/pf-cp-2" { // the setup above, then the retarget
		t.Errorf("platform PUTs = %q", got)
	}
	raw, _ := platformClient.Read(ctx, "CarePlan", "pf-cp-2")
	if cp := string(raw); !strings.Contains(cp, `"reference":"https://orca.example/orca/cps/fxc/Task/t-main"`) || !strings.Contains(cp, `"display":"Task t-main"`) || strings.Contains(cp, "t-gone") {
		t.Errorf("CarePlan after retargeting: %s", cp)
	}
}

func TestRetargetPreconditionsChangeNothing(t *testing.T) {
	orcaClient, platformClient, orcaLog, puts := retargetStores(t)
	ctx := context.Background()
	for name, c := range map[string]struct{ tenant, task, carePlan, wantErr string }{
		"another patient's CarePlan":  {"fxc", "t-sub2", "pf-cp-other", "does not belong to the platform Patient"},
		"already references the Task": {"fxc", "t-main", "pf-cp-1", "already references Task/t-main"},
		"several references":          {"fxc", "t-main", "pf-cp-2", "more than one event-basedOn extension"},
		"unknown Task":                {"fxc", "t-nope", "pf-cp-1", "reading Task/t-nope"},
		"unknown CarePlan":            {"fxc", "t-sub2", "pf-cp-nope", "reading CarePlan/pf-cp-nope"},
		// No reference of this tenant anywhere to take the address from.
		"address unknown": {"some-other-tenant", "t-sub2", "pf-cp-1", "the address for Task/t-sub2 is unknown"},
	} {
		out, err := RetargetCarePlan(ctx, orcaClient, platformClient, c.tenant, c.task, c.carePlan, []string{"pf-p1"})
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.wantErr)
		}
		if out.Applied != 0 || out.Unknown {
			t.Errorf("%s: applied %d, unknown %v", name, out.Applied, out.Unknown)
		}
	}
	if puts.List() != "" || orcaLog.List() != "" {
		t.Errorf("failed preconditions still wrote: platform %q orca %q", puts.List(), orcaLog.List())
	}
}

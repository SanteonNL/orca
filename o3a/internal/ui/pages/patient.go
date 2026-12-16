package pages

import (
	"o3a/internal/orca"
	"o3a/internal/ui"
)

func init() { register(openPatient, "Patient") }

// openPatient opens the patient page: patient details plus all of that patient's CarePlans in
// the platform store.
func openPatient(app *ui.App, sc srContext, patient *orca.Resource) {
	openPlatformPage(app, sc, patient, patient.PatientDetails(), patient.BSN(), "")
}

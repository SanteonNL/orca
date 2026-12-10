package pages

import (
	"o3a/internal/orca"
	"o3a/internal/ui"
)

func init() { register(openForm, "Questionnaire", "QuestionnaireResponse") }

// openForm shows a Questionnaire (its questions) or a QuestionnaireResponse (questions and
// answers) as a readable table under a details panel.
func openForm(app *ui.App, sc srContext, r *orca.Resource) {
	spec := detailTable{
		Title:       r.Key() + app.Session.OrcaLabel(),
		Details:     r.QuestionnaireDetails(),
		What:        "Questions",
		Headers:     orca.QuestionnaireHeaders,
		Rows:        r.QuestionnaireRows(),
		Raw:         r.Raw,
		Ref:         &resourceRef{Type: r.Type, ID: r.ID},
		NarrowFirst: true, // link ids are short: don't let that column eat space the text needs
	}
	if r.Type == "QuestionnaireResponse" {
		// Responses often carry only linkIds: take the question text from the related Questionnaire(s).
		texts := map[string]string{}
		for _, q := range sc.Rows() {
			if q.Type == "Questionnaire" && q.Raw != nil {
				for id, text := range q.QuestionTexts() {
					texts[id] = text
				}
			}
		}
		spec.Details, spec.What = r.ResponseDetails(), "Answers"
		spec.Headers, spec.Rows = orca.ResponseHeaders, r.ResponseRows(texts)
	}
	openDetailTable(app, spec)
}

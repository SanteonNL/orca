package orca

import (
	"encoding/json"
	"fmt"
	"o3a/internal/fhir"
	"slices"
	"sort"
	"strings"
)

// details returns the label/value pairs shown in the panel above the related-resources list.
// Empty values are left out.
func (s *ServiceRequest) Details() [][2]string {
	var doc map[string]any
	_ = json.Unmarshal(s.Raw, &doc)

	code := s.Code
	if c := fhir.DigStr(doc, "code", "coding", "code"); c != "" && c != code {
		code = strings.TrimSpace(code + " (" + c + ")")
	}
	var identifiers []string
	ids, _ := doc["identifier"].([]any)
	for _, id := range ids {
		if v := fhir.DigStr(id, "value"); v != "" {
			identifiers = append(identifiers, strings.TrimPrefix(fhir.DigStr(id, "system")+"|"+v, "|"))
		}
	}

	all := [][2]string{
		{"ID", s.ID},
		{"Status", s.Status},
		{"Intent", s.Intent},
		{"Code", code},
		{"Subject", s.Subject},
		{"Requester", s.Requester},
		{"Performer", s.Performer},
		{"Reason", s.Reason},
		{"Encounter", s.Encounter},
		{"Workflow ID", s.WorkflowID},
		{"Identifier", strings.Join(identifiers, ", ")},
		{"Authored", fmtTime(fhir.DigStr(doc, "authoredOn"))},
		{"Updated", s.Updated},
		{"Version", fhir.DigStr(doc, "meta", "versionId")},
	}
	if s.MissingLink() {
		all = append(all, [2]string{"Warning", MissingLinkText})
	}
	return compact(all)
}

// patientDetails returns the label/value pairs for the patient panel. Empty values are left out.
func (r *Resource) PatientDetails() [][2]string {
	doc := r.Doc
	given, _ := fhir.Dig(doc, "name", "given").([]any)
	var names []string
	for _, g := range given {
		if s, ok := g.(string); ok {
			names = append(names, s)
		}
	}
	names = append(names, fhir.DigStr(doc, "name", "family"))
	name := fhir.FirstNonEmpty(fhir.DigStr(doc, "name", "text"), strings.TrimSpace(strings.Join(names, " ")))

	telecom := func(system string) string {
		var vals []string
		list, _ := doc["telecom"].([]any)
		for _, t := range list {
			if v := fhir.DigStr(t, "value"); fhir.DigStr(t, "system") == system && v != "" {
				vals = append(vals, v)
			}
		}
		return strings.Join(vals, ", ")
	}
	var otherIDs []string
	ids, _ := doc["identifier"].([]any)
	for _, id := range ids {
		if v := fhir.DigStr(id, "value"); v != "" && fhir.DigStr(id, "system") != BSNSystem {
			otherIDs = append(otherIDs, strings.TrimPrefix(fhir.DigStr(id, "system")+"|"+v, "|"))
		}
	}
	lines, _ := fhir.Dig(doc, "address", "line").([]any)
	var addr []string
	for _, l := range lines {
		if s, ok := l.(string); ok {
			addr = append(addr, s)
		}
	}
	addr = append(addr, fhir.DigStr(doc, "address", "postalCode"), fhir.DigStr(doc, "address", "city"))
	address := strings.Join(strings.Fields(strings.Join(addr, " ")), " ")

	all := [][2]string{
		{"ID", r.ID},
		{"BSN", r.BSN()},
		{"Name", name},
		{"Birth date", fhir.DigStr(doc, "birthDate")},
		{"Gender", fhir.DigStr(doc, "gender")},
		{"Phone", telecom("phone")},
		{"Email", telecom("email")},
		{"Address", address},
		{"Identifier", strings.Join(otherIDs, ", ")},
		{"Updated", r.Updated},
		{"Version", fhir.DigStr(doc, "meta", "versionId")},
	}
	var out [][2]string
	for _, kv := range all {
		if kv[1] != "" {
			out = append(out, kv)
		}
	}
	return out
}

// taskBSN returns the BSN on Task.for when it is given as a logical (identifier) reference.
func (r *Resource) TaskBSN() string {
	if fhir.DigStr(r.Doc, "for", "identifier", "system") == BSNSystem {
		return fhir.DigStr(r.Doc, "for", "identifier", "value")
	}
	return ""
}

// taskDetails returns the label/value pairs for the task panel. Empty values are left out.
func (r *Resource) TaskDetails() [][2]string {
	doc := r.Doc
	io := func(field string) string {
		var out []string
		list, _ := doc[field].([]any)
		for _, e := range list {
			if l := refLabel(fhir.Dig(e, "valueReference")); l != "" && !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
		return strings.Join(out, ", ")
	}
	all := [][2]string{
		{"ID", r.ID},
		{"Status", r.Status},
		{"Status reason", conceptLabel(doc["statusReason"])},
		{"Intent", fhir.DigStr(doc, "intent")},
		{"Code", conceptLabel(doc["code"])},
		{"Description", fhir.DigStr(doc, "description")},
		{"Focus", refLabel(doc["focus"])},
		{"For", refLabel(doc["for"])},
		{"Part of", refLabels(doc["partOf"])},
		{"Based on", refLabels(doc["basedOn"])},
		{"Requester", fhir.FirstNonEmpty(fhir.DigStr(doc, "requester", "display"), refLabel(doc["requester"]))},
		{"Owner", fhir.FirstNonEmpty(fhir.DigStr(doc, "owner", "display"), refLabel(doc["owner"]))},
		{"Input", io("input")},
		{"Output", io("output")},
		{"Authored", fmtTime(fhir.DigStr(doc, "authoredOn"))},
		{"Modified", fmtTime(fhir.DigStr(doc, "lastModified"))},
		{"Updated", r.Updated},
		{"Version", fhir.DigStr(doc, "meta", "versionId")},
	}
	var out [][2]string
	for _, kv := range all {
		if kv[1] != "" {
			out = append(out, kv)
		}
	}
	return out
}

// formatValue renders a FHIR value[x] (answer, option, initial value) as readable text.
func formatValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "yes"
		}
		return "no"
	case float64:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%f", t), "0"), ".")
	case map[string]any:
		switch {
		case t["display"] != nil || t["code"] != nil: // Coding
			return fhir.FirstNonEmpty(fhir.DigStr(t, "display"), fhir.DigStr(t, "code"))
		case t["value"] != nil: // Quantity
			return strings.TrimSpace(formatValue(t["value"]) + " " + fhir.FirstNonEmpty(fhir.DigStr(t, "unit"), fhir.DigStr(t, "code")))
		case t["reference"] != nil || t["identifier"] != nil: // Reference
			return refLabel(t)
		case t["title"] != nil || t["url"] != nil: // Attachment
			return fhir.FirstNonEmpty(fhir.DigStr(t, "title"), fhir.DigStr(t, "url"))
		}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// valueOf returns the formatted value[x] of an element such as an answer or answerOption.
func valueOf(elem any) string {
	m, _ := elem.(map[string]any)
	keys := make([]string, 0, len(m))
	for k := range m {
		if strings.HasPrefix(k, "value") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if s := formatValue(m[k]); s != "" {
			return s
		}
	}
	return ""
}

var QuestionnaireHeaders = []string{"LINK ID", "QUESTION", "TYPE", "REQUIRED", "ANSWER OPTIONS"}

func (r *Resource) QuestionnaireDetails() [][2]string {
	doc := r.Doc
	return compact([][2]string{
		{"ID", r.ID},
		{"Title", fhir.DigStr(doc, "title")},
		{"Name", fhir.DigStr(doc, "name")},
		{"Status", r.Status},
		{"Version", fhir.DigStr(doc, "version")},
		{"URL", fhir.DigStr(doc, "url")},
		{"Publisher", fhir.DigStr(doc, "publisher")},
		{"Description", fhir.DigStr(doc, "description")},
		{"Date", fmtTime(fhir.DigStr(doc, "date"))},
		{"Updated", r.Updated},
	})
}

// questionnaireRows flattens Questionnaire.item (nested items indented) into table rows.
func (r *Resource) QuestionnaireRows() [][]string {
	var rows [][]string
	var walk func(items any, depth int)
	walk = func(items any, depth int) {
		list, _ := items.([]any)
		for _, it := range list {
			var options []string
			opts, _ := fhir.Dig(it, "answerOption").([]any)
			for _, o := range opts {
				if v := valueOf(o); v != "" {
					options = append(options, v)
				}
			}
			if vs := fhir.DigStr(it, "answerValueSet"); vs != "" {
				options = append(options, "ValueSet "+vs)
			}
			required := ""
			if b, _ := fhir.Dig(it, "required").(bool); b {
				required = "yes"
			}
			typ := fhir.DigStr(it, "type")
			if b, _ := fhir.Dig(it, "repeats").(bool); b {
				typ += " (repeats)"
			}
			rows = append(rows, []string{
				fhir.DigStr(it, "linkId"),
				strings.Repeat("  ", depth) + fhir.FirstNonEmpty(fhir.DigStr(it, "text"), fhir.DigStr(it, "prefix")),
				typ, required, strings.Join(options, " | "),
			})
			walk(fhir.Dig(it, "item"), depth+1)
		}
	}
	walk(r.Doc["item"], 0)
	return rows
}

// questionTexts maps linkId -> question text, to label responses that carry no text themselves.
func (r *Resource) QuestionTexts() map[string]string {
	out := map[string]string{}
	var walk func(items any)
	walk = func(items any) {
		list, _ := items.([]any)
		for _, it := range list {
			if id, text := fhir.DigStr(it, "linkId"), fhir.DigStr(it, "text"); id != "" && text != "" {
				out[id] = text
			}
			walk(fhir.Dig(it, "item"))
		}
	}
	walk(r.Doc["item"])
	return out
}

var ResponseHeaders = []string{"LINK ID", "QUESTION", "ANSWER"}

func (r *Resource) ResponseDetails() [][2]string {
	doc := r.Doc
	return compact([][2]string{
		{"ID", r.ID},
		{"Status", r.Status},
		{"Questionnaire", fhir.DigStr(doc, "questionnaire")},
		{"Subject", refLabel(doc["subject"])},
		{"Author", fhir.FirstNonEmpty(fhir.DigStr(doc, "author", "display"), refLabel(doc["author"]))},
		{"Source", fhir.FirstNonEmpty(fhir.DigStr(doc, "source", "display"), refLabel(doc["source"]))},
		{"Based on", refLabels(doc["basedOn"])},
		{"Authored", fmtTime(fhir.DigStr(doc, "authored"))},
		{"Updated", r.Updated},
	})
}

// responseRows flattens QuestionnaireResponse.item into rows; texts supplies question text by
// linkId (from the Questionnaire) for items that have none.
func (r *Resource) ResponseRows(texts map[string]string) [][]string {
	var rows [][]string
	var walk func(items any, depth int)
	walk = func(items any, depth int) {
		list, _ := items.([]any)
		for _, it := range list {
			var answers []string
			ans, _ := fhir.Dig(it, "answer").([]any)
			for _, a := range ans {
				if v := valueOf(a); v != "" {
					answers = append(answers, v)
				}
			}
			linkID := fhir.DigStr(it, "linkId")
			rows = append(rows, []string{
				linkID,
				strings.Repeat("  ", depth) + fhir.FirstNonEmpty(fhir.DigStr(it, "text"), texts[linkID]),
				strings.Join(answers, " | "),
			})
			for _, a := range ans { // follow-up questions nested under an answer
				walk(fhir.Dig(a, "item"), depth+1)
			}
			walk(fhir.Dig(it, "item"), depth+1)
		}
	}
	walk(r.Doc["item"], 0)
	return rows
}

var CarePlanActivityHeaders = []string{"ACTIVITY", "KIND", "STATUS", "NOTE"}

// CarePlanDetails returns the label/value pairs for the CarePlan panel. Empty values are left
// out. conditions, when given, replaces what could be resolved from the CarePlan alone (the
// platform page already has the display text of the Conditions the CarePlan addresses).
func (r *Resource) CarePlanDetails(conditions string) [][2]string {
	doc := r.Doc
	period := strings.TrimSpace(fmtTime(fhir.DigStr(doc, "period", "start")) + " – " + fmtTime(fhir.DigStr(doc, "period", "end")))
	if period == "–" {
		period = ""
	}
	categories, _ := doc["category"].([]any)
	var category []string
	for _, c := range categories {
		if l := conceptLabel(c); l != "" && !slices.Contains(category, l) {
			category = append(category, l)
		}
	}
	activities, _ := doc["activity"].([]any)
	count := ""
	if len(activities) > 0 {
		count = fmt.Sprintf("%d", len(activities))
	}
	return compact([][2]string{
		{"ID", r.ID},
		{"Status", r.Status},
		{"Intent", fhir.DigStr(doc, "intent")},
		{"Title", fhir.DigStr(doc, "title")},
		{"Description", fhir.DigStr(doc, "description")},
		{"Category", strings.Join(category, ", ")},
		{"Subject", refLabel(doc["subject"])},
		{"Addresses", fhir.FirstNonEmpty(conditions, strings.Join(CarePlanConditions(doc, nil), ", "))},
		{"Period", period},
		{"Author", fhir.FirstNonEmpty(fhir.DigStr(doc, "author", "display"), refLabel(doc["author"]))},
		{"Care team", refLabels(doc["careTeam"])},
		{"Goals", refLabels(doc["goal"])},
		{"Based on", refLabels(doc["basedOn"])},
		{"Activities", count},
		{"Created", fmtTime(fhir.DigStr(doc, "created"))},
		{"Updated", r.Updated},
		{"Version", fhir.DigStr(doc, "meta", "versionId")},
	})
}

// CarePlanActivities flattens CarePlan.activity into table rows. An activity is either a
// reference (in ORCA: to a Task) or an inline detail. known holds the resources already loaded
// for the current ServiceRequest, by "Type/id": for those the status and how they relate are
// filled in, any other reference is marked as not belonging to it.
func (r *Resource) CarePlanActivities(known map[string]*Resource) [][]string {
	var rows [][]string
	activities, _ := r.Doc["activity"].([]any)
	for _, a := range activities {
		if detail, ok := fhir.Dig(a, "detail").(map[string]any); ok {
			rows = append(rows, []string{
				fhir.FirstNonEmpty(conceptLabel(detail["code"]), fhir.DigStr(detail, "description"), "(inline activity)"),
				fhir.DigStr(detail, "kind"),
				fhir.DigStr(detail, "status"),
				fhir.DigStr(detail, "statusReason", "text"),
			})
			continue
		}
		ref := refLabel(fhir.Dig(a, "reference"))
		if ref == "" {
			continue
		}
		kind, status, note := "", "", ""
		if i := strings.LastIndex(ref, "/"); i > 0 {
			kind = ref[strings.LastIndex(ref[:i], "/")+1 : i]
		}
		switch res := known[ref]; {
		case known == nil:
		case res != nil:
			status, note = res.Status, res.Relation
		default:
			note = "not part of this ServiceRequest"
		}
		rows = append(rows, []string{ref, kind, status, note})
	}
	return rows
}

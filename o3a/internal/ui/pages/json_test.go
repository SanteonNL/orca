package pages

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/ui"
)

func TestJSONSyntaxColours(t *testing.T) {
	t.Parallel()
	text := `{
  "name": "Jan [red] \"x\"",
  "age": -12.5e3,
  "active": true,
  "partOf": null,
  "tags": ["a", false]
}`
	got := map[string]string{}
	for _, s := range jsonSpans(text) {
		got[text[s.from:s.to]] = s.style
	}
	for token, want := range map[string]string{
		`"name"`:            styleKey,
		`"Jan [red] \"x\""`: styleString, // escaped quotes stay inside the string
		`"age"`:             styleKey,
		`-12.5e3`:           styleNumber,
		`true`:              styleLiteral,
		`null`:              styleLiteral,
		`"a"`:               styleString, // a string inside an array is a value, not a key
		`false`:             styleLiteral,
	} {
		if got[token] != want {
			t.Errorf("token %s: style %q, want %q", token, got[token], want)
		}
	}

	// Painted text must show exactly the original characters: content that looks like a style
	// tag is not swallowed, also when a search match splits it.
	for _, matches := range [][]span{nil, {{strings.Index(text, "red"), strings.Index(text, "red") + 3, "[black:yellow:-]"}}} {
		view := tview.NewTextView().SetDynamicColors(true)
		view.SetText(paint(text, jsonSpans(text), matches))
		if shown := view.GetText(true); shown != text {
			t.Errorf("painted text differs from the JSON:\n got %q\nwant %q", shown, text)
		}
	}
}

func TestJSONViewFind(t *testing.T) {
	t.Parallel()
	h := startUI(t, func(app *ui.App) { app.Connect("act", "fxc") })
	h.waitFor("list", "2 ServiceRequests loaded")
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyRune, 'd')
	h.waitFor("json", "ServiceRequest/sr-2 (ORCA act/fxc) — </> find, <esc> back", `"resourceType": "ServiceRequest"`)

	// The key and the string value are drawn in different colours.
	if key, value := h.colourOf(`"status"`), h.colourOf(`"completed"`); key == value || key == tcell.ColorDefault {
		t.Errorf("no syntax highlighting: key colour %v, value colour %v", key, value)
	}

	// "re" occurs in resourceType, ServiceRequest (case-insensitive) and twice in reference.
	h.key(tcell.KeyRune, '/')
	h.typeText("RE")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("first match", "/RE/ 1 of 4", "<n>/<N> next/previous")
	h.key(tcell.KeyRune, 'n')
	h.waitFor("next", "/RE/ 2 of 4")
	h.key(tcell.KeyRune, 'N')
	h.key(tcell.KeyRune, 'N')
	h.waitFor("wraps backwards", "/RE/ 4 of 4")

	h.key(tcell.KeyRune, '/')
	for range "RE" {
		h.key(tcell.KeyBackspace2, 0)
	}
	h.typeText("nothing-like-this")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("no matches", "/nothing-like-this/ no matches")

	h.key(tcell.KeyEscape, 0) // first esc clears the search and stays
	h.waitFor("cleared", "— </> find, <esc> back", `"resourceType": "ServiceRequest"`)
	h.key(tcell.KeyEscape, 0) // second esc goes back
	h.waitFor("back on list", "2 ServiceRequests loaded")
	h.quit()
}

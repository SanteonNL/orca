package pages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"o3a/internal/ui"
)

// jsonPage shows one resource as indented, syntax-highlighted JSON, using the whole screen.
// "/" searches (case-insensitive), n / N step through the matches.
type jsonPage struct {
	app   *ui.App
	title string
	text  string // the indented JSON, plain
	spans []span // syntax colours over text

	box   *tview.Flex
	view  *tview.TextView
	input *tview.InputField

	needle  string
	matches []int // byte offsets of the matches in text
	current int   // index into matches
}

func showJSON(app *ui.App, title string, raw json.RawMessage) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		buf.Reset()
		buf.Write(raw)
	}
	p := &jsonPage{app: app, title: title, text: buf.String()}
	p.spans = jsonSpans(p.text)

	p.view = tview.NewTextView().SetWrap(false).SetDynamicColors(true)
	p.view.SetBorder(true).SetBorderColor(tcell.ColorLightSkyBlue).SetTitleColor(tcell.ColorAqua)
	p.view.SetInputCapture(p.keys)

	p.input = tview.NewInputField().SetLabel("/ ").SetFieldBackgroundColor(tcell.ColorDefault)
	p.input.SetBorder(true).SetBorderColor(tcell.ColorAqua)
	p.input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			p.find(p.input.GetText())
		}
		p.box.ResizeItem(p.input, 0, 0)
		app.TV.SetFocus(p.view)
	})

	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.view, 0, 1, true).
		AddItem(p.input, 0, 0, false)
	p.render()
	p.view.ScrollToBeginning()
	app.Push(p)
}

func (p *jsonPage) View() tview.Primitive        { return p.box }
func (p *jsonPage) FocusTarget() tview.Primitive { return p.view }
func (p *jsonPage) Activate()                    {}
func (p *jsonPage) FullScreen() bool             { return true }

// Keys are shown by the help ("?"); this page covers the header.
func (p *jsonPage) Keys() []ui.Key {
	keys := []ui.Key{{"</>", "Find text (case-insensitive)"}}
	if p.needle != "" {
		keys = append(keys, ui.Key{"<n> / <N>", "Next / previous match"}, ui.Key{"<esc>", "Clear the search"})
	}
	return append(keys, ui.Key{"<q>", "Back"})
}

func (p *jsonPage) keys(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case ev.Rune() == '/':
		p.input.SetText(p.needle)
		p.box.ResizeItem(p.input, 3, 0)
		p.app.TV.SetFocus(p.input)
	case ev.Rune() == 'n':
		p.step(1)
	case ev.Rune() == 'N':
		p.step(-1)
	case ev.Key() == tcell.KeyEscape && p.needle != "":
		p.find("") // first esc clears the search, the next one goes back
	case ev.Key() == tcell.KeyEscape || ev.Rune() == 'q':
		p.app.Pop()
	default:
		return ev
	}
	return nil
}

// find searches case-insensitively and jumps to the first match. An empty needle clears.
func (p *jsonPage) find(needle string) {
	p.needle, p.matches, p.current = needle, nil, 0
	if needle != "" {
		// ToLower can change byte lengths for a few non-ASCII letters; searching the original
		// text with a folded comparison keeps the offsets exact.
		hay, n := p.text, len(needle)
		for i := 0; i+n <= len(hay); {
			if strings.EqualFold(hay[i:i+n], needle) {
				p.matches = append(p.matches, i)
				i += n
				continue
			}
			_, size := utf8.DecodeRuneInString(hay[i:])
			i += size
		}
	}
	p.render()
	p.scrollToCurrent()
}

func (p *jsonPage) step(delta int) {
	if len(p.matches) == 0 {
		return
	}
	p.current = (p.current + delta + len(p.matches)) % len(p.matches)
	p.render()
	p.scrollToCurrent()
}

// scrollToCurrent brings the current match into view, with a few lines of context above it.
func (p *jsonPage) scrollToCurrent() {
	if len(p.matches) == 0 {
		return
	}
	before := p.text[:p.matches[p.current]]
	row := strings.Count(before, "\n")
	col := utf8.RuneCountInString(before[strings.LastIndex(before, "\n")+1:])
	_, _, width, _ := p.view.GetInnerRect()
	scrollCol := 0
	if width > 0 && col+utf8.RuneCountInString(p.needle) > width {
		scrollCol = col - width/2
	}
	p.view.ScrollTo(max(row-3, 0), scrollCol)
}

func (p *jsonPage) render() {
	var matches []span
	for i, at := range p.matches {
		style := "[black:yellow:-]"
		if i == p.current {
			style = "[black:orange:b]"
		}
		matches = append(matches, span{at, at + len(p.needle), style})
	}
	p.view.SetText(paint(p.text, p.spans, matches))

	hint := "</> find, <esc> back"
	switch {
	case p.needle != "" && len(p.matches) == 0:
		hint = fmt.Sprintf("/%s/ no matches — </> find, <esc> clear", p.needle)
	case p.needle != "":
		hint = fmt.Sprintf("/%s/ %d of %d — <n>/<N> next/previous, <esc> clear", p.needle, p.current+1, len(p.matches))
	}
	p.view.SetTitle(tview.Escape(fmt.Sprintf(" %s — %s ", p.title, hint)))
}

// span is a styled byte range [from, to) of the text.
type span struct {
	from, to int
	style    string // a complete tview style tag, e.g. "[green:-:-]"
}

const (
	styleDefault = "[-:-:-]"
	styleKey     = "[dodgerblue:-:-]"
	styleString  = "[green:-:-]"
	styleNumber  = "[orange:-:-]"
	styleLiteral = "[mediumpurple:-:-]" // true, false, null
)

// jsonSpans tokenises JSON text and returns the coloured ranges: object keys, string values,
// numbers and the literals true/false/null. Punctuation and whitespace keep the default.
func jsonSpans(text string) []span {
	var out []span
	for i := 0; i < len(text); {
		switch c := text[i]; {
		case c == '"':
			end := i + 1
			for end < len(text) && text[end] != '"' {
				if text[end] == '\\' {
					end++
				}
				end++
			}
			end = min(end+1, len(text))
			style := styleString
			if rest := strings.TrimLeft(text[end:], " \t\r\n"); strings.HasPrefix(rest, ":") {
				style = styleKey
			}
			out = append(out, span{i, end, style})
			i = end
		case c == '-' || (c >= '0' && c <= '9'):
			end := i + 1
			for end < len(text) && strings.ContainsRune("0123456789+-.eE", rune(text[end])) {
				end++
			}
			out = append(out, span{i, end, styleNumber})
			i = end
		case c == 't' || c == 'f' || c == 'n':
			end := i
			for end < len(text) && text[end] >= 'a' && text[end] <= 'z' {
				end++
			}
			out = append(out, span{i, end, styleLiteral})
			i = end
		default:
			i++
		}
	}
	return out
}

// paint renders text with tview style tags: syntax colours from spans, overridden by matches.
// Both lists must be sorted and non-overlapping within themselves. Every piece is escaped, so
// JSON content that looks like a style tag (e.g. the string "[red]") is shown literally.
func paint(text string, spans, matches []span) string {
	var b strings.Builder
	styleAt := func(pos int, list []span, idx *int) (string, int) {
		for *idx < len(list) && list[*idx].to <= pos {
			*idx++
		}
		if *idx < len(list) && list[*idx].from <= pos {
			return list[*idx].style, list[*idx].to
		}
		if *idx < len(list) {
			return "", list[*idx].from // unstyled up to the next span
		}
		return "", len(text)
	}
	si, mi := 0, 0
	for pos := 0; pos < len(text); {
		style, end := styleAt(pos, spans, &si)
		if mStyle, mEnd := styleAt(pos, matches, &mi); mStyle != "" {
			style, end = mStyle, min(end, mEnd)
		} else {
			end = min(end, mEnd)
		}
		if style == "" {
			style = styleDefault
		}
		b.WriteString(style)
		b.WriteString(tview.Escape(text[pos:end]))
		pos = end
	}
	b.WriteString(styleDefault)
	return b.String()
}

package ui

import (
	"context"

	"github.com/rivo/tview"
)

// cancelledMsg in Loader.Err marks a request the user stopped with esc (not a failure).
const cancelledMsg = "cancelled"

// Loader runs one background request for a page and keeps its state: loading, failed,
// cancelled. Starting again supersedes the previous run, whose late results are dropped.
// All fields are only touched on the UI goroutine.
type Loader struct {
	Loading bool
	Err     string // "" when fine; see Cancelled

	app    *App
	render func()
	gen    int
	cancel context.CancelFunc
}

// NewLoader returns a Loader that calls render (on the UI goroutine) whenever its state or the
// page's data changed.
func NewLoader(app *App, render func()) *Loader {
	return &Loader{app: app, render: render}
}

// Start cancels a running request and runs work in the background. work hands partial or
// final results to post, which applies them on the UI goroutine and redraws; an error it
// returns ends up in Err. Results of a superseded or cancelled run are discarded.
func (l *Loader) Start(work func(ctx context.Context, post func(apply func())) error) {
	l.stop()
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	gen := l.gen
	l.Loading, l.Err = true, ""
	l.render()

	queue := func(apply func()) {
		l.app.TV.QueueUpdateDraw(func() {
			if gen != l.gen {
				return // superseded, cancelled or the page was closed
			}
			apply()
			l.render()
		})
	}
	go func() {
		err := work(ctx, queue)
		queue(func() {
			l.Loading = false
			if err != nil {
				l.Err = err.Error()
			}
		})
	}()
}

// Fail records an error without running anything (a precondition that was not met).
func (l *Loader) Fail(msg string) {
	l.stop()
	l.Loading, l.Err = false, msg
	l.render()
}

// Cancel is the user pressing esc on an in-flight request: it is aborted and marked cancelled.
func (l *Loader) Cancel() {
	l.stop()
	l.Loading, l.Err = false, cancelledMsg
	l.render()
}

// Stop aborts silently, for a page that is being closed.
func (l *Loader) Stop() {
	l.stop()
	l.Loading = false
}

// OK reports that the last request completed without error or cancellation.
func (l *Loader) OK() bool { return !l.Loading && l.Err == "" }

func (l *Loader) stop() {
	if l.cancel != nil {
		l.cancel()
	}
	l.gen++ // whatever the aborted request still delivers is ignored
}

// ErrorStatus renders Err for the status line.
func (l *Loader) ErrorStatus() string {
	if l.Err == cancelledMsg {
		return "[orange]Request cancelled[-] — press r to load again"
	}
	return "[red]Error: " + tview.Escape(l.Err) + " [-](press r to retry)"
}

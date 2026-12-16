# Navigation

o3a is a stack of pages. `<enter>` opens what is selected on top of the current page, and `<esc>` goes back one page. On the ServiceRequest list, `<q>` quits. `ctrl-c` quits from anywhere.

## Keys that work everywhere

| Key | What it does |
|---|---|
| `↑` `↓` or `j` `k` | Move the selection |
| `PgUp` `PgDn` | Move a screen |
| `g` / `G` | First / last row |
| `<enter>` | Open the selected row |
| `<d>` | Show the JSON of the selected resource (on most pages) |
| `<r>` | Reload the page (on most pages) |
| `<esc>` | Back. If a request is running, the first `<esc>` cancels it and stays on the page. If a filter or search is set, it clears that first. |
| `<?>` | Help: every key of this page |
| `ctrl-c` | Quit |

## Help

The header has room for about ten keys. `<?>` shows every key of the current page, plus the keys that work everywhere. `<esc>`, `<q>`, `<?>` or `<enter>` closes it.

![The help](images/help.svg)

## The status line

The bottom line shows the state of the page: how many rows were loaded, progress, results and errors. It does not list keys. Errors are red.

## Waiting and cancelling

Pages load in the background. While a request is in flight the status line says so. `<esc>` cancels it and you stay on the page, so you can press `<r>` to try again. Press `<esc>` once more to go back.

## Filtering a list

On the ServiceRequest list and on the lists of the resource browser, `</>` opens a filter. Type to narrow the list: it keeps the rows that contain the text in any column, ignoring case. `<enter>` returns to the list with the filter kept. The list title shows it, for example `</sr-2>`. `<esc>` clears it.

## The JSON viewer

`<d>` shows a resource as JSON, with syntax colouring.

| Key | What it does |
|---|---|
| `</>` | Find text (ignores case) |
| `<n>` / `<N>` | Next / previous match. The search wraps around. |
| `<esc>` | Clear the search. Once cleared, go back. |
| `<q>` | Back |

The title shows the match you are on, for example `/status/ 1 of 3`.

![Finding text in the JSON viewer](images/json-find.svg)

## Panels above a page

Going deeper keeps the pages you came through visible as panels at the top. For example, the ServiceRequest panel stays above a Task or Patient page. Double-click one of those panels to go straight back to its page.

## Mouse

| Action | What it does |
|---|---|
| Click | Select a row |
| Double-click | Same as `<enter>` on that row (both clicks must be on the same row) |
| Double-click a panel at the top | Back to that panel's page |
| Wheel | Scroll |
| Side "back" button | Same as `<esc>`, where the terminal reports the button. Windows Terminal (also with WSL) and the VS Code terminal do not, so there it does nothing. |
| `shift` + drag | Select text to copy. o3a uses the mouse, so most terminals need `shift` held for a normal text selection. |

Next: [ServiceRequests and related resources](servicerequests.md).

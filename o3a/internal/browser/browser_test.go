package browser

import (
	"strings"
	"testing"
)

func TestCommandPerSystem(t *testing.T) {
	const url = "https://backoffice.example/careplans/abc"
	for name, c := range map[string]struct {
		goos string
		wsl  bool
		want string
	}{
		"windows": {"windows", false, "rundll32.exe url.dll,FileProtocolHandler " + url},
		"wsl":     {"linux", true, "rundll32.exe url.dll,FileProtocolHandler " + url},
		"mac":     {"darwin", false, "open " + url},
		"linux":   {"linux", false, "xdg-open " + url},
	} {
		prog, args := command(c.goos, c.wsl, url)
		if got := prog + " " + strings.Join(args, " "); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

package browsersession

import (
	"regexp"
	"testing"
)

func TestDefaultDir(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, goos, xdg, want string }{
		{"macOS ignores XDG_CACHE_HOME", "darwin", "/x", "/h/Library/Caches/ms-playwright/daemon"},
		{"linux", "linux", "", "/h/.cache/ms-playwright/daemon"},
		{"linux with XDG_CACHE_HOME", "linux", "/x", "/x/ms-playwright/daemon"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := DefaultDir(tc.goos, "/h", tc.xdg); got != tc.want {
				t.Errorf("DefaultDir = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestName(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{"", "/h/daemon", "/h/daemon/"} {
		if got := Name("/w/mine", dir, "/h/daemon"); got != "mine" {
			t.Errorf("Name with folder %q = %q, want mine", dir, got)
		}
	}
	hashed := regexp.MustCompile(`^mine-[0-9a-f]{6}$`)
	one := Name("/w/mine", "/codex/one", "/h/daemon")
	two := Name("/w/mine", "/codex/two", "/h/daemon")
	if !hashed.MatchString(one) || !hashed.MatchString(two) || one == two {
		t.Errorf("names = %q and %q, want two different hashed names", one, two)
	}
	if again := Name("/w/mine", "/codex/one/", "/h/daemon"); again != one {
		t.Errorf("name with a trailing slash = %q, want %q", again, one)
	}
}

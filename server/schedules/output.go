package schedules

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const outputPrefix = "/v1/schedules/output/"

// outputRoute is the web-only read that serves a shell run's saved output.
const outputRoute = "GET " + outputPrefix

// runIDPattern is the only id shape served: no path part can pass it.
var runIDPattern = regexp.MustCompile(`^run-[0-9]+$`)

// outputLink turns the output file path a run stored into the route URL that
// serves it. The file's base name is the run id. An empty or foreign path gives "".
func outputLink(path string) string {
	id := strings.TrimSuffix(filepath.Base(path), ".log")
	if path == "" || !runIDPattern.MatchString(id) {
		return ""
	}
	return outputPrefix + id
}

func (s *Schedules) outputRead(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.EscapedPath(), outputPrefix)
	if !runIDPattern.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(s.State.OutputPath(id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

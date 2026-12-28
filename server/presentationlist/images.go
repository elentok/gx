package presentationlist

import (
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server/imagestore"
)

// imagePrefix is followed by the address and the file name.
const imagePrefix = "/v1/presentations/images/"

// imageRoute serves one image of a presentation. It splits the escaped path, so
// an encoded slash stays inside its part, where the name rules refuse it.
func imageRoute(docs Docs) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, ok := readImage(docs, strings.TrimPrefix(r.URL.EscapedPath(), imagePrefix))
		if !ok {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", imagestore.DetectType(data))
		h.Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(data)
	}
}

func readImage(docs Docs, rest string) ([]byte, bool) {
	rawAddress, rawName, _ := strings.Cut(rest, "/")
	address, err := url.PathUnescape(rawAddress)
	if err != nil {
		return nil, false
	}
	name, err := url.PathUnescape(rawName)
	if err != nil {
		return nil, false
	}
	store, dataDir, err := docs.dirs()
	if err != nil {
		return nil, false
	}
	_, _, path, err := locate(store, dataDir, address)
	if err != nil {
		return nil, false
	}
	file, ok := presentations.ImageFile(path, name)
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(file)
	// A file under an image's name that holds anything else is not served.
	if err != nil {
		return nil, false
	}
	_, refusal := imagestore.Check(data)
	return data, !refusal.Refused
}

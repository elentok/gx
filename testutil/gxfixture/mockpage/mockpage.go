// Package mockpage serves the fixture's loopback addresses for mock checks.
package mockpage

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

// ServeDir serves dir (`file://` is blocked in the browser) and returns its
// base URL and a stop func.
func ServeDir(dir string) (stop func(), base string, err error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, "", fmt.Errorf("--mock-dir %q: not a directory", dir)
	}
	return serve(http.FileServer(http.Dir(dir)))
}

// ServeStates points each page of files at an address that writes that page's
// files under root and then redirects to where the page pointed. A mock check
// can only open a page, and each state has its own fixture, so opening is when
// a state that needs files gets them.
func ServeStates(pages map[string]string, root string, files map[string]map[string]string) (stop func(), err error) {
	routes := map[string]string{}
	stop, base, err := serve(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		page := req.URL.Query().Get("page")
		route, ok := routes[page]
		if !ok {
			http.NotFound(w, req)
			return
		}
		for name, content := range files[page] {
			if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		http.Redirect(w, req, route, http.StatusFound)
	}))
	if err != nil {
		return nil, err
	}
	// No request can arrive before the address is handed out below.
	for page := range files {
		routes[page] = pages[page]
		pages[page] = base + "?page=" + url.QueryEscape(page)
	}
	return stop, nil
}

func serve(h http.Handler) (stop func(), base string, err error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	srv := &http.Server{Handler: h}
	go func() { _ = srv.Serve(ln) }()
	return func() { _ = srv.Close() }, "http://" + ln.Addr().String() + "/", nil
}

package ops

// FolderEntry is one folder in a completion answer.
type FolderEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// FolderCompletion answers the folders under a typed path. Home is the server
// user's home folder; Entries is empty when nothing may be listed.
type FolderCompletion struct {
	Home    string        `json:"home"`
	Entries []FolderEntry `json:"entries"`
}

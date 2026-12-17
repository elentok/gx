// Package diffwire holds the wire types of the diff views. They sit in a package
// of their own because server/wire is at its size limit.
package diffwire

// Blob kinds of a DiffBlob.
const (
	DiffBlobAbsent   = "absent"
	DiffBlobText     = "text"
	DiffBlobImage    = "image"
	DiffBlobBinary   = "binary"
	DiffBlobTooLarge = "too_large"
)

// ViewDiff is the View diff link of an epic or ticket response.
type ViewDiff struct {
	// ShowsViewDiff says whether the page shows the View diff link.
	ShowsViewDiff bool `json:"shows_view_diff,omitempty"`
	// DiffBase and DiffTip are the two refs the link opens; set with ShowsViewDiff.
	DiffBase string `json:"diff_base,omitempty"`
	DiffTip  string `json:"diff_tip,omitempty"`
}

// DiffRange is what every Diff response says about the range: the resolved
// SHAs (the Diff page sends them back and never sends typed refs again).
// CommitsUnavailable means a SHA or ref names a commit that is not in this
// clone; every other field is then empty.
type DiffRange struct {
	FirstSHA           string `json:"first_sha"`
	SecondSHA          string `json:"second_sha"`
	MergeBase          string `json:"merge_base"`
	NoCommonHistory    bool   `json:"no_common_history,omitempty"`
	CommitsUnavailable bool   `json:"commits_unavailable,omitempty"`
}

// DiffFile is one changed file. It is the entry shared by the list and patch calls.
type DiffFile struct {
	Path      string `json:"path"`
	OldPath   string `json:"old_path,omitempty"`
	Status    string `json:"status"`
	Added     int    `json:"added"`
	Deleted   int    `json:"deleted"`
	Large     bool   `json:"large,omitempty"`
	Binary    bool   `json:"binary,omitempty"`
	Generated bool   `json:"generated,omitempty"`
}

// DiffFiles answers GET /v1/diff/files.
type DiffFiles struct {
	DiffRange
	Files     []DiffFile `json:"files"`
	Truncated bool       `json:"truncated,omitempty"`
}

// DiffCommitPatch is one selected commit's patch of a file.
type DiffCommitPatch struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
	Patch   string `json:"patch"`
}

// DiffPatch answers GET /v1/diff/patch. Patch holds the whole-range patch;
// CommitPatches holds one patch per selected commit when the request narrowed
// by commits.
type DiffPatch struct {
	DiffRange
	File          DiffFile          `json:"file"`
	Patch         string            `json:"patch,omitempty"`
	CommitPatches []DiffCommitPatch `json:"commit_patches,omitempty"`
}

// DiffCommit is one commit of the range; Ticket and SquashedTickets are as in rangediff.Commit.
type DiffCommit struct {
	SHA             string   `json:"sha"`
	Subject         string   `json:"subject"`
	Time            string   `json:"time"`
	Ticket          string   `json:"ticket,omitempty"`
	SquashedTickets []string `json:"squashed_tickets,omitempty"`
	Merge           bool     `json:"merge,omitempty"`
	Files           []string `json:"files"`
}

// DiffCommits answers GET /v1/diff/commits.
type DiffCommits struct {
	DiffRange
	Commits   []DiffCommit `json:"commits"`
	Truncated bool         `json:"truncated,omitempty"`
}

// DiffBlob is one side of a file. ImageBase64 is set for Kind image only.
type DiffBlob struct {
	Kind        string `json:"kind"`
	Size        int64  `json:"size,omitempty"`
	Text        string `json:"text,omitempty"`
	ImageBase64 string `json:"image_base64,omitempty"`
}

// DiffBlobs answers GET /v1/diff/blob. The call is made by SHA: MergeBase and
// Tip are the values the file list returned.
type DiffBlobs struct {
	MergeBase          string   `json:"merge_base"`
	Tip                string   `json:"tip"`
	CommitsUnavailable bool     `json:"commits_unavailable,omitempty"`
	Old                DiffBlob `json:"old"`
	New                DiffBlob `json:"new"`
}

// Reasons a Worktree diff target has nothing to show.
const (
	// DiffNoWorktree: the target has no worktree of the project's repo.
	DiffNoWorktree = "no_worktree"
	// DiffNoDiff: the target's entity has no Worktree diff (a Design, Triage or
	// builder session, or a target kind the server does not resolve yet).
	DiffNoDiff = "no_diff"
)

// DiffWorktree answers GET /v1/diff/worktree. The page calls files, patch and
// blob with BaseSHA and SnapshotSHA. Reason is set, and every other field
// empty except TargetLabel, when the target has nothing to show.
type DiffWorktree struct {
	Reason string `json:"reason,omitempty"`
	// TargetLabel names the target for the page: the chat name, the Design's
	// map name or the ticket address. It falls back to the target id.
	TargetLabel string `json:"target_label,omitempty"`
	// Branch is the branch checked out in the worktree. It is empty on a
	// detached HEAD and on an answer with a Reason.
	Branch string `json:"branch,omitempty"`
	// BaseSHA is the merge-base of HEAD with trunk; BaseLabel is "<trunk>@<short sha>".
	BaseSHA   string `json:"base_sha,omitempty"`
	BaseLabel string `json:"base_label,omitempty"`
	HeadSHA   string `json:"head_sha,omitempty"`
	// SnapshotSHA is the commit of the worktree's tracked and untracked changes.
	SnapshotSHA string `json:"snapshot_sha,omitempty"`
	// Uncommitted says whether the worktree differs from HEAD.
	Uncommitted bool `json:"uncommitted,omitempty"`
	// LeftOut counts the untracked files the snapshot does not hold.
	LeftOut int `json:"left_out,omitempty"`
}

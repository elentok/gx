package ops

// EventCleanupJobChanged is emitted when the clean job moves on or ends; a page
// then reads the cleanup list again.
const EventCleanupJobChanged = "cleanup-job-changed"

// CleanupCleanRequest starts the clean job. It names exactly the parts the page
// showed, each with the state token it showed; nothing else is removed.
type CleanupCleanRequest struct {
	Rows []CleanupCleanRow `json:"rows"`
}

// CleanupCleanRow is one row of a CleanupCleanRequest.
type CleanupCleanRow struct {
	ID      string             `json:"id"`
	Project string             `json:"project"`
	Token   string             `json:"token"`
	Parts   []CleanupCleanPart `json:"parts"`
}

// CleanupCleanPart is one part to remove.
type CleanupCleanPart struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Token string `json:"token"`
}

// CleanupJob is the clean job's progress, and its end result once Running is
// false. Total, Done and Removed count rows.
type CleanupJob struct {
	Running bool          `json:"running"`
	Total   int           `json:"total"`
	Done    int           `json:"done"`
	Removed int           `json:"removed"`
	Stayed  []CleanupStay `json:"stayed"`
}

// CleanupStay is a row the job did not remove, and why.
type CleanupStay struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

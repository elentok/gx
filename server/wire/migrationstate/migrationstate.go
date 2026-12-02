// Package migrationstate holds the wire types of the migration state in the
// live snapshot.
package migrationstate

// EventProgress is emitted when the snapshot's migration progress changes.
const EventProgress = "migration-progress"

// MigrationFailure is a saved failed migration as the live state reports it.
type MigrationFailure struct {
	Project string `json:"project"`
	Error   string `json:"error"`
	// RetryCommand is the shell command that migrates the project again.
	RetryCommand string `json:"retry_command"`
}

// MigrationProgress is where the start-up migration run is.
type MigrationProgress struct {
	Project string `json:"project"`
	// Place is the project's position (from 1) among the Projects of the run.
	Place    int `json:"place"`
	Projects int `json:"projects"`
	// Step is the running step's number (from 1) among the Steps pending for the project.
	Step  int `json:"step"`
	Steps int `json:"steps"`
}

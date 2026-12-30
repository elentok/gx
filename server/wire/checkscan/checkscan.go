// Package checkscan holds the check scan chat's wire types.
package checkscan

// CheckScanSessionPrefix begins the name of a project's check scan chat; the
// project name follows.
const CheckScanSessionPrefix = "check-scan-"

// StartCheckScanRequest asks for a project's check scan chat.
type StartCheckScanRequest struct {
	Project string `json:"project"`
}

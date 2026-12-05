package chatdrafts

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Test hook names: a file of this name in the hook dir arms the hook.
const (
	HookSaveFail  = "save-fail"
	HookStartFail = "start-fail"
	// HookStatsHold makes the design stats writer wait before its first write.
	HookStatsHold = "stats-hold"
	// HookPromoteHoldRemoved makes a promote wait between removing the Design
	// and creating the Initiative.
	HookPromoteHoldRemoved = "promote-hold-removed"
	// HookPromoteHoldStart makes a promote wait between creating the Initiative
	// and starting its session.
	HookPromoteHoldStart = "promote-hold-start"
	// HookPromoteCreateFail makes the create of an Initiative from a promote's
	// saved copy fail.
	HookPromoteCreateFail = "promote-create-fail"
	// HookPromoteHalt stops a promote right after it removed the Design, as a
	// crash would.
	HookPromoteHalt = "promote-halt"
)

// HookHold waits while the hook is armed.
func HookHold(dir, name string) {
	for HookArmed(dir, name) {
		time.Sleep(5 * time.Millisecond)
	}
}

// ErrHookSaveFail is the error a draft create or save answers while save-fail
// is armed. Start ignores the hook: a failing save no longer blocks a start.
var ErrHookSaveFail = errors.New("test hook: draft save forced to fail")

// ErrHookStartFail is the error a Start answers while start-fail is armed. It
// only fires for worktree-folder drafts: Start checks it after the worktree
// step, so source and trunk drafts start normally.
var ErrHookStartFail = errors.New("test hook: start forced to fail")

// HookArmed reports whether the file name exists in dir. An empty dir is never
// armed, so the hooks stay off unless GX_FORK_HOOK_DIR is set.
func HookArmed(dir, name string) bool {
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

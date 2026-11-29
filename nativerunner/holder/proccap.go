package holder

import (
	"log/slog"
	"strconv"

	"golang.org/x/sys/unix"
)

// applyProcCap returns the environment entry proc-cap uses when it cannot run
// ps. Always replace any inherited marker and verify the limit in the script.
func applyProcCap(limit int, log *slog.Logger) string {
	const env = "GX_INHERITED_PROC_CAP="
	if err := ApplyProcCap(limit); err != nil {
		log.Warn("launching uncapped: cannot set process limit", "cap", limit, "err", err)
		return env
	}
	if limit <= 0 {
		return env
	}
	return env + strconv.Itoa(limit)
}

// ApplyProcCap lowers this process's RLIMIT_NPROC to limit; its children,
// the agent and everything it runs, inherit it. Zero or less leaves the limit
// alone.
func ApplyProcCap(limit int) error {
	if limit <= 0 {
		return nil
	}
	l := unix.Rlimit{Cur: uint64(limit), Max: uint64(limit)}
	return unix.Setrlimit(unix.RLIMIT_NPROC, &l)
}

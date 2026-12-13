package output

// EnvVarsOutput is what an env-vars flow reads: the log every fake agent
// launch appends to, the installed fakes (for a test's wrapper scripts), the
// host PATH without claude and codex, and an empty folder for GOCACHE.
type EnvVarsOutput struct {
	LaunchLog        string `json:"launch_log"`
	ClaudeBin        string `json:"claude_bin"`
	CodexBin         string `json:"codex_bin"`
	PathWithoutAgent string `json:"path_without_agents"`
	GocacheDir       string `json:"gocache_dir"`
}

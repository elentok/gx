package spec

// DevBuildShapes are the --shape values of the dev-build scenario, the first
// being the default: Build is allowed (ready), the install target differs from
// the restart binary (mismatch), or gx has no Dev checkout (no-checkout). The
// scenario is Scenario.DevBuild and its setup is package devbuildseed.
var DevBuildShapes = []string{"ready", "mismatch", "no-checkout"}

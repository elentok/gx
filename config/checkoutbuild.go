package config

// checkoutBuild is "1" in a gx that `gx brief` or `gx check` built from a
// checkout (package selfbuild sets it by name with -X, so renaming it breaks
// that). Such a build never changes the person's files on load: its branch may
// hold a migration whose result the installed gx can't read.
var checkoutBuild string

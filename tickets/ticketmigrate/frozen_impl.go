package ticketmigrate

import (
	"path/filepath"
	"strings"
)

// frozenImplSuffix is the `<design>-impl` rule as stores without a `slices:`
// list knew it. The old steps run on those stores, so they keep this copy and
// never follow the slices module.
const frozenImplSuffix = "-impl"

// frozenImplName is the impl epic name of a Design.
func frozenImplName(design string) string { return design + frozenImplSuffix }

// frozenImplPath is where a Design's impl epic lives.
func frozenImplPath(root, design string) string {
	return filepath.Join(root, frozenImplName(design))
}

// frozenImplDesign is the Design name an impl epic name is built from.
func frozenImplDesign(epic string) (string, bool) {
	return strings.CutSuffix(epic, frozenImplSuffix)
}

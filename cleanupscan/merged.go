package cleanupscan

import (
	"slices"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
)

// Branch deletion modes for `git branch`. DeleteNone means the branch is not
// proven merged and must not be deleted from here.
const (
	DeleteSafe  = "-d"
	DeleteForce = "-D"
	DeleteNone  = ""
)

// MergeCheck is one branch's outcome of CheckMerged.
type MergeCheck struct {
	Merged bool `json:"merged"`
	// DeleteMode is DeleteSafe only when ancestry shows the branch merged into
	// trunk; every other proven merge needs DeleteForce, because git's own
	// check only looks at ancestry.
	DeleteMode string `json:"delete_mode,omitempty"`
}

// MergeQuery names a branch to check, and its epic ("" for none).
type MergeQuery struct {
	Branch, Epic string
}

// unmerged is a branch that trunk does not reach, pinned to commit ids.
type unmerged struct {
	branch, tip string
	// baselines is the epic's branch, when it exists, then trunk.
	baselines []string
}

// CheckMerged reports, per branch, whether it is merged and which `git branch`
// flag deletes it. A branch that does not exist gets no entry. Merged means
// ancestry, or one of two patch-id checks against a baseline: per-commit (a
// cherry-pick) or whole-branch (a squash merge). The per-commit check does not
// count when a merge commit of the branch holds a change of its own. The
// baseline is the epic's branch when it exists, then trunk. Verdicts are worked out on every call, so
// a write route can use it to re-prove a merge before deleting.
func CheckMerged(repo git.Repo, queries []MergeQuery) (map[string]MergeCheck, error) {
	result := map[string]MergeCheck{}
	tips, err := history.BranchTips(repo.Root)
	if err != nil {
		return nil, err
	}
	queries = slices.DeleteFunc(slices.Clone(queries), func(q MergeQuery) bool { return tips[q.Branch] == "" })
	if len(queries) == 0 {
		return result, nil
	}
	trunk, err := git.RevParse(repo.Root, repo.Trunk+"^{commit}")
	if err != nil {
		return nil, err
	}

	ids := []string{}
	for _, q := range queries {
		ids = append(ids, tips[q.Branch])
	}
	offTrunk, err := history.CommitGraph(repo.Root, ids, trunk)
	if err != nil {
		return nil, err
	}
	notOnTrunk := map[string]bool{}
	for _, c := range offTrunk {
		notOnTrunk[c.ID] = true
	}

	pending := []unmerged{}
	for _, q := range queries {
		tip := tips[q.Branch]
		if !notOnTrunk[tip] {
			result[q.Branch] = MergeCheck{Merged: true, DeleteMode: DeleteSafe}
			continue
		}
		u := unmerged{branch: q.Branch, tip: tip}
		if epic := tips[q.Epic]; epic != "" {
			u.baselines = append(u.baselines, epic)
		}
		u.baselines = append(u.baselines, trunk)
		pending = append(pending, u)
	}
	if len(pending) == 0 {
		return result, nil
	}

	proven, err := proveByPatches(repo.Root, factsFor(repo.Root), pending)
	if err != nil {
		return nil, err
	}
	for _, u := range pending {
		check := MergeCheck{}
		if proven[u.branch] {
			check = MergeCheck{Merged: true, DeleteMode: DeleteForce}
		}
		result[u.branch] = check
	}
	return result, nil
}

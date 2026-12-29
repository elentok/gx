package mockapprovals

import "github.com/elentok/gx/tickets/mockmisses"

func Fork(projectDir, worktree, origAddr, origPath, childAddr, childPath string, read ReadSource) error {
	s, err := Read(projectDir, worktree, origAddr, origPath, read)
	if err != nil {
		return err
	}
	return s.Fork().Move(childAddr, childPath)
}

func ForkOpenDifferences(projectDir, worktree, origAddr, origPath, childAddr, childPath string, read ReadSource) error {
	s, err := Read(projectDir, worktree, origAddr, origPath, read)
	if err != nil {
		return err
	}
	p, err := s.ForkOpenDifferences()
	if err != nil {
		return err
	}
	return p.Move(childAddr, childPath)
}

func HandOver(projectDir, worktree, origAddr, origPath, toAddr, toPath, file, state string, read ReadSource) error {
	s, err := Read(projectDir, worktree, origAddr, origPath, read)
	if err != nil {
		return err
	}
	return s.HandOver(file, state).Move(toAddr, toPath)
}

// keyStrings is keys in their stored form.
func keyStrings(keys []mockmisses.StateKey) []string {
	var out []string
	for _, k := range keys {
		out = append(out, k.String())
	}
	return out
}

func UnsettledKeys(projectDir, worktree, addr, path string, read ReadSource) ([]mockmisses.StateKey, error) {
	s, err := Read(projectDir, worktree, addr, path, read)
	if err != nil {
		return nil, err
	}
	return s.Unsettled(), nil
}

func OpenDifferenceKeys(projectDir, worktree, addr, path string, read ReadSource) ([]string, error) {
	s, err := Read(projectDir, worktree, addr, path, read)
	if err != nil {
		return nil, err
	}
	p, err := s.ForkOpenDifferences()
	return keyStrings(p.Keys()), err
}

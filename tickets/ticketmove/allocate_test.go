package ticketmove

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/tickettest"
)

func TestLoadLockedEpic_WaitsForProjectMigration(t *testing.T) {
	tickettest.RequireWaitsForProjectMigration(t, func(t *testing.T, root string) (string, func() error) {
		project, epicDir := tickettest.StoreProjectWithEpic(t, root, "status: open\n")
		return project, func() error {
			_, unlock, err := LoadLockedEpic(epicDir)
			if err == nil {
				unlock()
			}
			return err
		}
	})
}

func TestNextTicketID_FlatSibling(t *testing.T) {
	dir := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "01-first.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\n---\n")
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "02-second.md"),
		"---\nid: \"02\"\nstatus: done\ntype: implement\n---\n")
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "03-third.md"),
		"---\nid: \"03\"\nstatus: done\ntype: implement\n---\n")

	epics, err := tickets.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	id, err := NextTicketID(epics[0], "")
	if err != nil {
		t.Fatalf("NextTicketID: %v", err)
	}
	if id != "04" {
		t.Errorf("NextTicketID(no parent) = %q, want %q", id, "04")
	}
}

func TestNextTicketID_EmptyEpicStartsAt01(t *testing.T) {
	id, err := NextTicketID(tickets.Epic{}, "")
	if err != nil {
		t.Fatalf("NextTicketID: %v", err)
	}
	if id != "01" {
		t.Errorf("NextTicketID(empty epic) = %q, want %q", id, "01")
	}
}

func TestNextTicketID_LetteredChildOfBareParent(t *testing.T) {
	dir := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "12-parent.md"),
		"---\nid: \"12\"\nstatus: done\ntype: implement\n---\n")
	epics, err := tickets.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	id, err := NextTicketID(epics[0], "12")
	if err != nil {
		t.Fatalf("NextTicketID: %v", err)
	}
	if id != "12a" {
		t.Errorf("NextTicketID(parent=12) = %q, want %q", id, "12a")
	}
}

func TestNextTicketID_LetteredChildSkipsExisting(t *testing.T) {
	dir := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "12-parent.md"),
		"---\nid: \"12\"\nstatus: done\ntype: implement\n---\n")
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "12a-child.md"),
		"---\nid: \"12a\"\nstatus: done\ntype: implement\n---\n")
	epics, err := tickets.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	id, err := NextTicketID(epics[0], "12")
	if err != nil {
		t.Fatalf("NextTicketID: %v", err)
	}
	if id != "12b" {
		t.Errorf("NextTicketID(parent=12, 12a exists) = %q, want %q", id, "12b")
	}
}

func TestNextTicketID_NumericLevelPastLetteredParent(t *testing.T) {
	dir := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "12b-child.md"),
		"---\nid: \"12b\"\nstatus: done\ntype: implement\n---\n")
	epics, err := tickets.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	id, err := NextTicketID(epics[0], "12b")
	if err != nil {
		t.Fatalf("NextTicketID: %v", err)
	}
	if id != "12b1" {
		t.Errorf("NextTicketID(parent=12b) = %q, want %q", id, "12b1")
	}

	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "12b1-grandchild.md"),
		"---\nid: \"12b1\"\nstatus: done\ntype: implement\n---\n")
	epics, err = tickets.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	id, err = NextTicketID(epics[0], "12b")
	if err != nil {
		t.Fatalf("NextTicketID: %v", err)
	}
	if id != "12b2" {
		t.Errorf("NextTicketID(parent=12b, 12b1 exists) = %q, want %q", id, "12b2")
	}
}

func TestNextTicketID_LetteredNumericParentAllocatesNextSibling(t *testing.T) {
	dir := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "02e-parent.md"),
		"---\nid: \"02e\"\nstatus: done\ntype: implement\n---\n")
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "02e1-child.md"),
		"---\nid: \"02e1\"\nstatus: done\ntype: implement\n---\n")
	tickettest.WriteFile(t, filepath.Join(dir, "my-epic", "issues", "02e2-child.md"),
		"---\nid: \"02e2\"\nstatus: done\ntype: implement\n---\n")
	epics, err := tickets.Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	id, err := NextTicketID(epics[0], "02e2")
	if err != nil {
		t.Fatalf("NextTicketID(parent=02e2): %v", err)
	}
	if id != "02e3" {
		t.Errorf("NextTicketID(parent=02e2) = %q, want %q", id, "02e3")
	}

	id, err = NextTicketID(epics[0], "02e")
	if err != nil {
		t.Fatalf("NextTicketID(parent=02e): %v", err)
	}
	if id != "02e3" {
		t.Errorf("NextTicketID(parent=02e) = %q, want %q", id, "02e3")
	}
}

func TestLoadLockedEpic_ValidPath(t *testing.T) {
	dir := t.TempDir()
	epicPath := filepath.Join(dir, "my-epic")
	tickettest.WriteFile(t, filepath.Join(epicPath, "issues", "01-first.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\n---\n")

	epic, unlock, err := LoadLockedEpic(epicPath)
	if err != nil {
		t.Fatalf("LoadLockedEpic: %v", err)
	}
	defer unlock()

	if epic.Name != "my-epic" {
		t.Errorf("epic.Name = %q, want %q", epic.Name, "my-epic")
	}
	if _, err := os.Stat(filepath.Join(epicPath, allocLockFileName)); err != nil {
		t.Errorf("expected lock file to exist while held: %v", err)
	}
}

func TestLoadLockedEpic_MissingPathReturnsErrorAndDoesNotLeaveLock(t *testing.T) {
	dir := t.TempDir()
	epicPath := filepath.Join(dir, "does-not-exist")

	epic, unlock, err := LoadLockedEpic(epicPath)
	if err == nil {
		t.Fatal("expected error for missing epic path, got nil")
	}
	if epic != nil {
		t.Errorf("expected nil epic on error, got %+v", epic)
	}
	if unlock != nil {
		t.Error("expected nil unlock on error")
	}
	if _, statErr := os.Stat(filepath.Join(epicPath, allocLockFileName)); !os.IsNotExist(statErr) {
		t.Errorf("expected no lock file left behind, stat err = %v", statErr)
	}
}

func TestLoadLockedEpic_EmptyEpic(t *testing.T) {
	dir := t.TempDir()
	epicPath := filepath.Join(dir, "my-epic")
	testutil.Mkdir(t, filepath.Join(epicPath, "issues"))
	testutil.EnsureEpicTicketMD(t, epicPath)

	epic, unlock, err := LoadLockedEpic(epicPath)
	if err != nil {
		t.Fatalf("LoadLockedEpic: %v", err)
	}
	defer unlock()
	if epic.Name != "my-epic" {
		t.Errorf("epic.Name = %q, want %q", epic.Name, "my-epic")
	}
}

func TestLockEpicFile_LeftoverFileWithNoHolderIsFree(t *testing.T) {
	epicPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(epicPath, allocLockFileName), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	unlock, err := lockEpicFile(epicPath)
	if err != nil {
		t.Fatalf("lockEpicFile: %v", err)
	}
	unlock()
	if d := time.Since(start); d > time.Second {
		t.Errorf("leftover lock file cost %v, want immediate", d)
	}
}

func TestLockEpicFile_LiveHoldersExclude(t *testing.T) {
	epicPath := t.TempDir()
	unlock1, err := lockEpicFile(epicPath)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan func(), 1)
	go func() {
		unlock2, err := lockEpicFile(epicPath)
		if err != nil {
			t.Error(err)
			got <- func() {}
			return
		}
		got <- unlock2
	}()
	select {
	case <-got:
		t.Fatal("second holder acquired while the first still held the lock")
	case <-time.After(100 * time.Millisecond):
	}
	unlock1()
	select {
	case unlock2 := <-got:
		unlock2()
	case <-time.After(5 * time.Second):
		t.Fatal("second holder never acquired after the first unlocked")
	}
}

// A holder that dies never calls unlock; the kernel closes its descriptor,
// which closing a held descriptor here reproduces.
func TestLockEpicFile_DeadHolderIsReleased(t *testing.T) {
	epicPath := t.TempDir()
	f, err := os.OpenFile(filepath.Join(epicPath, allocLockFileName), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	f.Close()

	start := time.Now()
	unlock, err := lockEpicFile(epicPath)
	if err != nil {
		t.Fatalf("lockEpicFile: %v", err)
	}
	unlock()
	if d := time.Since(start); d > time.Second {
		t.Errorf("dead holder's lock cost %v, want immediate", d)
	}
}

func TestLockEpic_SerializesConcurrentAllocation(t *testing.T) {
	dir := t.TempDir()
	epicPath := filepath.Join(dir, "my-epic")
	testutil.Mkdir(t, filepath.Join(epicPath, "issues"))
	testutil.EnsureEpicTicketMD(t, epicPath)

	const n = 20
	ids := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			unlock, err := LockEpic(epicPath)
			if err != nil {
				errs[i] = err
				return
			}
			defer unlock()

			epics, err := tickets.Load(dir)
			if err != nil {
				errs[i] = err
				return
			}
			var epic tickets.Epic
			for _, e := range epics {
				if e.Name == "my-epic" {
					epic = e
					break
				}
			}
			id, err := NextTicketID(epic, "")
			if err != nil {
				errs[i] = err
				return
			}
			ids[i] = id
			path := filepath.Join(epicPath, "issues", id+"-stub.md")
			content := "---\nid: \"" + id + "\"\nstatus: open\ntype: implement\n---\n"
			errs[i] = os.WriteFile(path, []byte(content), 0644)
		}(i)
	}
	wg.Wait()

	seen := map[string]bool{}
	for i, err := range errs {
		if err != nil {
			t.Fatalf("goroutine %d: %v", i, err)
		}
		if seen[ids[i]] {
			t.Fatalf("duplicate allocated ID %q", ids[i])
		}
		seen[ids[i]] = true
	}
	if len(seen) != n {
		t.Fatalf("expected %d unique IDs, got %d", n, len(seen))
	}
}

// A one-off id the project has spent is never handed out again, whether it is a
// number or a child of one.
func TestNextTicketID_OneOffsSkipsSpentIDs(t *testing.T) {
	type tc struct {
		frontmatter, body, want          string
		live, agedSource, agedID, agedFM string
		movedFM, movedBody, parent       string
		dotArchiveFM, dotArchiveBody     string
		// dotArchiveOwn is an archived epic that holds ticket 90.
		dotArchiveOwn string
	}
	for name, c := range map[string]tc{
		"archived id":           {want: "08"},
		"original field":        {frontmatter: "original_address: p:one-offs/53\n", want: "54"},
		"original list":         {frontmatter: "original_address: [p:follow-ups/90, p:one-offs/54]\n", want: "55"},
		"resolution line":       {frontmatter: "original_address: p:follow-ups/90\n", body: "## Resolution\n\n- original: p:one-offs/60\n", want: "61"},
		"fork address":          {frontmatter: "original_address: p:one-offs/53a\n", want: "54"},
		"other epic only":       {frontmatter: "original_address: p:follow-ups/90\n", want: "08"},
		"live address":          {live: "original_address: p:one-offs/30\n", want: "31"},
		"aged-out id":           {agedSource: tickets.OneOffsEpic, agedID: "40", want: "41"},
		"aged-out archived id":  {agedSource: tickets.ArchivedOneOffsEpic, agedID: "42", want: "43"},
		"aged-out address":      {agedSource: tickets.ArchivedOneOffsEpic, agedID: "01", agedFM: "original_address: p:one-offs/50\n", want: "51"},
		"moved to other epic":   {movedFM: "original_address: p:one-offs/65\n", want: "66"},
		"other epic resolution": {movedBody: "## Resolution\n\n- original: p:one-offs/66\n", want: "67"},
		"aged-out child":        {agedSource: tickets.OneOffsEpic, agedID: "02a", parent: "02", want: "02b"},
		"moved child":           {movedFM: "original_address: p:one-offs/02b\n", parent: "02", want: "02c"},
		"aged-out grandchild":   {agedSource: tickets.OneOffsEpic, agedID: "02a1", parent: "02a", want: "02a2"},
		"dot-archive address":   {dotArchiveFM: "original_address: p:one-offs/68\n", want: "69"},
		"dot-archive resolution": {
			dotArchiveBody: "## Resolution\n\n- original: p:one-offs/69\n", want: "70",
		},
		"dot-archive id":                   {dotArchiveOwn: tickets.OneOffsEpic, want: "91"},
		"dot-archive clash id":             {dotArchiveOwn: tickets.OneOffsEpic + "-2", want: "91"},
		"dot-archive archived id":          {dotArchiveOwn: tickets.ArchivedOneOffsEpic, want: "91"},
		"dot-archive archived clash id":    {dotArchiveOwn: tickets.ArchivedOneOffsEpic + "-13", want: "91"},
		"dot-archive look-alike epic id":   {dotArchiveOwn: tickets.OneOffsEpic + "-cleanup", want: "08"},
		"dot-archive child of a clash dir": {dotArchiveOwn: tickets.OneOffsEpic + "-2", parent: "90", want: "90a"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			tickettest.WriteFile(t, filepath.Join(root, tickets.OneOffsEpic, "issues", "02-live.md"), "---\nid: \"02\"\nstatus: open\ntype: prompt\n"+c.live+"---\n")
			tickettest.WriteFile(t, filepath.Join(root, tickets.ArchivedOneOffsEpic, "issues", "07-old.md"),
				"---\nid: \"07\"\nstatus: done\ntype: prompt\n"+c.frontmatter+"---\n\n"+c.body)
			if c.agedID != "" {
				writeAgedOut(t, root, "2026-03", c.agedSource, c.agedID, c.agedFM)
			}
			tickettest.WriteFile(t, filepath.Join(root, "other", "issues", "01-moved.md"),
				"---\nid: \"01\"\nstatus: done\ntype: implement\n"+c.movedFM+"---\n\n"+c.movedBody)
			tickettest.WriteFile(t, filepath.Join(tickets.ArchiveDir(root), "old", "issues", "01-moved.md"),
				"---\nid: \"01\"\nstatus: done\ntype: implement\n"+c.dotArchiveFM+"---\n\n"+c.dotArchiveBody)
			if c.dotArchiveOwn != "" {
				tickettest.WriteFile(t, filepath.Join(tickets.ArchiveDir(root), c.dotArchiveOwn, "issues", "90-old.md"),
					"---\nid: \"90\"\nstatus: done\ntype: prompt\n---\n")
			}
			assertNextTicketID(t, filepath.Join(root, tickets.OneOffsEpic), c.parent, c.want)
		})
	}
}

// A follow-up number stays spent after its ticket left the live epic.
// follow-ups-archived numbers its own tickets, so only the addresses its
// tickets name count.
func TestNextTicketID_FollowUpsSkipsSpentIDs(t *testing.T) {
	dotArchive := tickets.ArchiveDir("")
	type tc struct {
		epic, id, frontmatter, body, parent, want string
	}
	for name, c := range map[string]tc{
		"archived original field":  {epic: tickets.ArchivedFollowUpsEpic, id: "07", frontmatter: "original_address: p:follow-ups/53\n", want: "54"},
		"archived resolution line": {epic: tickets.ArchivedFollowUpsEpic, id: "07", body: "## Resolution\n\n- original: p:follow-ups/60\n", want: "61"},
		"archived own id":          {epic: tickets.ArchivedFollowUpsEpic, id: "07", want: "08"},
		"moved to other epic":      {epic: "other", id: "01", frontmatter: "original_address: p:follow-ups/65\n", want: "66"},
		"dot-archive address":      {epic: filepath.Join(dotArchive, "old"), id: "01", frontmatter: "original_address: p:follow-ups/70\n", want: "71"},
		"dot-archive resolution":   {epic: filepath.Join(dotArchive, "old"), id: "01", body: "## Resolution\n\n- original: p:follow-ups/72\n", want: "73"},
		"dot-archive follow-up":    {epic: filepath.Join(dotArchive, tickets.FollowUpsEpic), id: "80", want: "81"},
		"dot-archive archived id":  {epic: filepath.Join(dotArchive, tickets.ArchivedFollowUpsEpic), id: "90", want: "03"},
		"one-off address":          {epic: "other", id: "01", frontmatter: "original_address: p:one-offs/50\n", want: "03"},
		"archived child":           {epic: tickets.ArchivedFollowUpsEpic, id: "07", frontmatter: "original_address: p:follow-ups/02a\n", parent: "02", want: "02b"},
		"dot-archive child":        {epic: filepath.Join(dotArchive, tickets.FollowUpsEpic), id: "02a", parent: "02", want: "02b"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			tickettest.WriteFile(t, filepath.Join(root, tickets.FollowUpsEpic, "issues", "02-live.md"), "---\nid: \"02\"\nstatus: draft\ntype: research\n---\n")
			tickettest.WriteFile(t, filepath.Join(root, c.epic, "issues", c.id+"-old.md"),
				"---\nid: \""+c.id+"\"\nstatus: done\ntype: research\n"+c.frontmatter+"---\n\n"+c.body)
			assertNextTicketID(t, filepath.Join(root, tickets.FollowUpsEpic), c.parent, c.want)
		})
	}
}

// follow-ups-archived shares follow-ups' number space: a ticket moved into it
// numbers above every live follow-up.
func TestNextTicketID_ArchivedFollowUpsCountsLiveFollowUps(t *testing.T) {
	root := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(root, tickets.FollowUpsEpic, "issues", "09-live.md"), "---\nid: \"09\"\nstatus: draft\ntype: research\n---\n")
	tickettest.WriteFile(t, filepath.Join(root, tickets.ArchivedFollowUpsEpic, "issues", "02-old.md"), "---\nid: \"02\"\nstatus: done\ntype: research\n---\n")
	assertNextTicketID(t, filepath.Join(root, tickets.ArchivedFollowUpsEpic), "", "10")
}

func assertNextTicketID(t *testing.T, epicPath, parent, want string) {
	t.Helper()
	epic, unlock, err := LoadLockedEpic(epicPath)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if got, err := NextTicketID(*epic, parent); err != nil || got != want {
		t.Fatalf("NextTicketID = %q, %v; want %q", got, err, want)
	}
}

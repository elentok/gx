package ticketmove

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/tickettest"
)

func writeArchived(t *testing.T, dir, id, resolution string) {
	t.Helper()
	tickettest.WriteFile(t, filepath.Join(dir, tickets.ArchivedOneOffsEpic, "issues", id+"-one-off.md"),
		"---\nid: \""+id+"\"\nstatus: done\ntype: implement\n---\n\n## Resolution\n\n"+resolution)
}

// writeAgedOut writes a done ticket into the aged-out folder of month ("2026-03").
func writeAgedOut(t *testing.T, dir, month, source, id, frontmatter string) {
	t.Helper()
	created, err := time.Parse("2006-01", month)
	if err != nil {
		t.Fatal(err)
	}
	tickettest.WriteFile(t, tickets.AgedOutPath(dir, created, source, id+"-one-off.md"),
		"---\nid: \""+id+"\"\nstatus: done\ntype: implement\n"+frontmatter+"---\n")
}

func agedOutKeys(found []tickets.AgedOutTicket) []string {
	keys := make([]string, len(found))
	for i, a := range found {
		keys[i] = a.Month + " " + a.Source + "/" + a.Ticket.Identifier
		if a.Ticket.Parent != nil {
			keys[i] += " parent " + *a.Ticket.Parent
		}
	}
	return keys
}

func TestAgedOutPath(t *testing.T) {
	created := time.Date(2026, 3, 31, 23, 0, 0, 0, time.FixedZone("west", -2*60*60))
	got := tickets.AgedOutPath("p", created, tickets.OneOffsEpic, "01-job.md")
	if want := filepath.Join("p", ".aged-out", "2026-04", "one-offs", "issues", "01-job.md"); got != want {
		t.Fatalf("AgedOutPath = %q, want %q (month of creation in UTC)", got, want)
	}
}

func TestIsAgedOutPath(t *testing.T) {
	file := tickets.AgedOutPath("p", time.Now(), tickets.OneOffsEpic, "01-job.md")
	for path, want := range map[string]bool{
		file:                             true,
		filepath.Dir(filepath.Dir(file)): true,
		filepath.Join("p", "one-offs", "issues", "01-job.md"): false,
		filepath.Join("p", "x.aged-out", "01-job.md"):         false,
	} {
		if got := tickets.IsAgedOutPath(path); got != want {
			t.Errorf("IsAgedOutPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestAgedOutReader(t *testing.T) {
	dir := t.TempDir()
	writeAgedOut(t, dir, "2026-03", tickets.OneOffsEpic, "01", "")
	writeAgedOut(t, dir, "2026-04", tickets.ArchivedOneOffsEpic, "01", "original_address: p:one-offs/05\n")
	writeAgedOut(t, dir, "2026-05", tickets.ArchivedOneOffsEpic, "01a", "parent: \"01\"\noriginal_address: p:one-offs/06\n")
	writeAgedOut(t, dir, "2026-05", tickets.ArchivedOneOffsEpic, "02", "original_address: p:one-offs/05\n")

	check := func(t *testing.T, found []tickets.AgedOutTicket, err error, want ...string) {
		t.Helper()
		if err != nil || !slices.Equal(agedOutKeys(found), want) {
			t.Fatalf("got %q, %v; want %q", agedOutKeys(found), err, want)
		}
	}
	t.Run("list keeps parents across months", func(t *testing.T) {
		found, err := tickets.ListAgedOut(dir)
		check(t, found, err, "2026-03 one-offs/01", "2026-04 one-offs-archived/01",
			"2026-05 one-offs-archived/01a parent 01", "2026-05 one-offs-archived/02")
		if found[2].Ticket.GraphErr != "" || found[2].Ticket.BlockedByErr != "" {
			t.Errorf("per-folder graph checks ran: %+v", found[2].Ticket)
		}
	})
	t.Run("Load skips them", func(t *testing.T) {
		if epics, err := tickets.Load(dir); err != nil || len(epics) != 0 {
			t.Fatalf("Load = %v, %v; want no epics", epics, err)
		}
	})
	locate := func(epic, id string) (tickets.Location, error) {
		return tickets.Locate("p", dir, nil, tickets.Address{Project: "p", Epic: epic, ID: id})
	}
	opens := func(t *testing.T, epic, id, wantAddr, wantMonth string) {
		t.Helper()
		at, err := locate(epic, id)
		if err != nil || !at.AgedOut || at.Addr.String() != wantAddr || !strings.Contains(at.Ticket.Path, wantMonth) {
			t.Errorf("Locate(%s/%s) = %v, aged out %v, path %q, %v; want %s of %s",
				epic, id, at.Addr, at.AgedOut, at.Ticket.Path, err, wantAddr, wantMonth)
		}
	}
	t.Run("current address tells the sources apart", func(t *testing.T) {
		opens(t, tickets.OneOffsEpic, "01", "p:one-offs/01", "2026-03")
		opens(t, tickets.ArchivedOneOffsEpic, "01", "p:one-offs-archived/01", "2026-04")
	})
	t.Run("old address", func(t *testing.T) {
		opens(t, tickets.OneOffsEpic, "06", "p:one-offs-archived/01a", "2026-05")
	})
	t.Run("several matches are ambiguous", func(t *testing.T) {
		_, err := locate(tickets.OneOffsEpic, "05")
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != tickets.CodeAmbiguousOriginal {
			t.Errorf("err = %v, want %s", err, tickets.CodeAmbiguousOriginal)
		}
	})
	t.Run("missing folder is empty", func(t *testing.T) {
		found, err := tickets.ListAgedOut(t.TempDir())
		check(t, found, err)
	})
}

func TestAddressOfPath_AgedOutNamesTheSourceEpic(t *testing.T) {
	path := tickets.AgedOutPath(filepath.Join(t.TempDir(), "p"), time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), tickets.OneOffsEpic, "01-job.md")
	got, ok := tickets.AddressOfPath(path, "01")
	if !ok || got.String() != "p:one-offs/01" {
		t.Fatalf("AddressOfPath = %v, %v; want p:one-offs/01", got, ok)
	}
}

func TestFindOriginal_AgedOut(t *testing.T) {
	dir := t.TempDir()
	writeAgedOut(t, dir, "2026-03", tickets.OneOffsEpic, "01", "")
	writeAgedOut(t, dir, "2026-04", tickets.ArchivedOneOffsEpic, "01", "original_address: p:one-offs/05\n")
	writeArchived(t, dir, "02", "- original: p:one-offs/05\n")
	find := func(id string) (tickets.Address, error) {
		got, _, err := tickets.FindOriginal("p", dir, tickets.Address{Project: "p", Epic: tickets.OneOffsEpic, ID: id})
		return got, err
	}

	if got, err := find("01"); err != nil || got.String() != "p:one-offs/01" {
		t.Errorf("current address: got %v, %v", got, err)
	}
	var ae *tickets.AddressError
	if _, err := find("05"); !errors.As(err, &ae) || ae.Code != tickets.CodeAmbiguousOriginal {
		t.Errorf("old address in both places: err = %v, want %s", err, tickets.CodeAmbiguousOriginal)
	}
}

func TestOriginalLine_RoundTrip(t *testing.T) {
	addr := tickets.Address{Project: "gx", Epic: tickets.OneOffsEpic, ID: "03"}
	body := "## Resolution\n\n- reason: done\n" + tickets.OriginalLine(addr) + "\n"
	if !tickets.NamesOriginal(body, addr) {
		t.Fatalf("NamesOriginal did not match its own line in %q", body)
	}
	if tickets.NamesOriginal(body, tickets.Address{Project: "gx", Epic: tickets.OneOffsEpic, ID: "04"}) {
		t.Fatal("NamesOriginal matched another address")
	}
}

func TestFindOriginal_ReadsFrontmatterField(t *testing.T) {
	dir := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(dir, tickets.ArchivedOneOffsEpic, "issues", "01-one-off.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\noriginal_address: p:one-offs/03\n---\n\n# 01\n")
	writeArchived(t, dir, "02", "- original: p:one-offs/04\n")

	for _, c := range []struct{ id, want string }{{"03", "01"}, {"04", "02"}} {
		got, _, err := tickets.FindOriginal("p", dir, tickets.Address{Project: "p", Epic: "one-offs", ID: c.id})
		if err != nil || got.ID != c.want {
			t.Fatalf("one-offs/%s: got %v, %v; want archived %s", c.id, got, err, c.want)
		}
	}
}

func TestPlanMove_KeepsOriginalAddress(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, tickets.OneOffsEpic, "issues", "03-job.md")
	tickettest.WriteFile(t, src, "---\nid: \"03\"\nstatus: done\ntype: implement\noriginal_address: p:one-offs/03\n---\n\n# 03\n")
	tickettest.WriteFile(t, filepath.Join(root, tickets.ArchivedOneOffsEpic, "issues", "01-other.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\n---\n\n# 01\n")
	epics, err := tickets.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var tk tickets.Ticket
	for _, e := range epics {
		if e.Name == tickets.OneOffsEpic {
			tk = e.Tickets[0]
		}
	}
	addr := tickets.Address{Project: "p", Epic: tickets.OneOffsEpic, ID: "03"}
	plan, err := PlanMove(root, addr, tk, tickets.ArchivedOneOffsEpic, "", MoveOpts{Archive: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyMove(plan); err != nil {
		t.Fatal(err)
	}
	got, _, err := tickets.FindOriginal("p", root, addr)
	if err != nil || got.ID != "02" {
		t.Fatalf("got %v, %v; want archived 02 found with no Resolution line", got, err)
	}
}

// follow-ups-archived shares follow-ups' number space, so an empty archive
// still numbers a moved follow-up above the live ones.
func TestPlanMove_ArchivedFollowUpTakesANumberAboveLiveFollowUps(t *testing.T) {
	root := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(root, tickets.FollowUpsEpic, "issues", "05-job.md"),
		"---\nid: \"05\"\nstatus: done\ntype: research\n---\n\n# 05\n")
	if err := os.MkdirAll(filepath.Join(root, tickets.ArchivedFollowUpsEpic, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	epics, err := tickets.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	addr := tickets.Address{Project: "p", Epic: tickets.FollowUpsEpic, ID: "05"}
	plan, err := PlanMove(root, addr, epics[0].Tickets[0], tickets.ArchivedFollowUpsEpic, "", MoveOpts{Archive: true})
	if err != nil {
		t.Fatal(err)
	}
	if plan.To.ID != "06" {
		t.Fatalf("archived id = %q, want 06", plan.To.ID)
	}
}

func TestFindOriginal_FollowedAddresses(t *testing.T) {
	dir := t.TempDir()
	write := func(folder, epic, id, frontmatter string) {
		tickettest.WriteFile(t, filepath.Join(dir, folder, epic, "issues", id+"-job.md"),
			"---\nid: \""+id+"\"\nstatus: done\ntype: implement\n"+frontmatter+"---\n")
	}
	write("", tickets.ArchivedFollowUpsEpic, "01", "original_address: p:follow-ups/943\n")
	write(".archive", "old-2026-01-01", "02", "blocked_by: [work]\n")
	write("", "work", "01", "original_address: p:follow-ups/07\n")
	write(".archive", "old-2026-01-01", "03", "original_address: p:follow-ups/07\n")
	write("", tickets.ArchivedFollowUpsEpic, "02", "original_address: p:follow-ups/08\n")
	write(".archive", "old-2026-01-01", "04", "original_address: p:follow-ups/08\n")
	write("", tickets.FollowUpsEpic, "09", "")
	write(".archive", "old-2026-01-01", "05", "original_address: p:follow-ups/09\n")
	write(".archive", tickets.FollowUpsEpic, "09", "")

	for _, c := range []struct {
		name, epic, id, want string
		archived             bool
		others               []string
	}{
		{name: "closed follow-up", epic: "follow-ups", id: "943", want: "p:follow-ups-archived/01"},
		{name: "ticket in .archive", epic: "old-2026-01-01", id: "02", want: "p:old-2026-01-01/02", archived: true},
		{name: "live holder wins", epic: "follow-ups", id: "07", want: "p:work/01",
			others: []string{"p:old-2026-01-01/03 (in .archive)"}},
		{name: "current address notes the others", epic: "follow-ups", id: "09", want: "p:follow-ups/09",
			others: []string{"p:follow-ups/09 (in .archive)", "p:old-2026-01-01/05 (in .archive)"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			addr := tickets.Address{Project: "p", Epic: c.epic, ID: c.id}
			epics, err := tickets.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			at, err := tickets.Locate("p", dir, epics, addr)
			if err != nil || at.Addr.String() != c.want || at.Archived != c.archived || !slices.Equal(at.Others, c.others) {
				t.Errorf("got %v, archived %v, others %q, %v; want %s, %v, %q",
					at.Addr, at.Archived, at.Others, err, c.want, c.archived, c.others)
			}
			if at.Ticket.BlockedByErr != "" {
				t.Errorf("whole-epic blocker reads as error: %s", at.Ticket.BlockedByErr)
			}
		})
	}
	t.Run("a write that followed an old address is refused", func(t *testing.T) {
		for _, c := range []struct {
			asked   string
			refused bool
		}{
			{"p:follow-ups/943", true},
			{"p:old-2026-01-01/02", true},
			{"p:follow-ups/09", false},
		} {
			asked, err := tickets.ParseAddress(c.asked, tickets.AddressContext{})
			if err != nil {
				t.Fatal(err)
			}
			epics, err := tickets.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			at, err := tickets.Locate("p", dir, epics, asked)
			if err != nil {
				t.Fatal(err)
			}
			got := at.FollowedRefusal(asked)
			if (got != nil) != c.refused || got != nil && (got.Code != tickets.CodeOldAddress || !strings.Contains(got.Msg, at.Addr.String())) {
				t.Errorf("FollowedRefusal(%s) = %v, want refused %v naming %s", asked, got, c.refused, at.Addr)
			}
		}
		if got := tickets.ArchivedEpicRefusal("old-2026-01-01"); got.Code != tickets.CodeOldAddress {
			t.Errorf("ArchivedEpicRefusal code = %s", got.Code)
		}
	})
	t.Run("several archived holders list every candidate", func(t *testing.T) {
		_, _, err := tickets.FindOriginal("p", dir, tickets.Address{Project: "p", Epic: "follow-ups", ID: "08"})
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != tickets.CodeAmbiguousOriginal {
			t.Fatalf("err = %v, want %s", err, tickets.CodeAmbiguousOriginal)
		}
		for _, want := range []string{"p:follow-ups-archived/02", "p:old-2026-01-01/04 (in .archive)"} {
			if !strings.Contains(ae.Msg, want) {
				t.Errorf("message %q does not list %s", ae.Msg, want)
			}
		}
	})
}

func TestFindOriginal(t *testing.T) {
	dir := t.TempDir()
	writeArchived(t, dir, "01", "- original: p:one-offs/03\n")
	writeArchived(t, dir, "02", "- original: p:one-offs/04\n")
	writeArchived(t, dir, "03", "- original: p:one-offs/05\n")
	writeArchived(t, dir, "04", "- original: p:one-offs/05\n")

	t.Run("found", func(t *testing.T) {
		got, tk, err := tickets.FindOriginal("p", dir, tickets.Address{Project: "p", Epic: "one-offs", ID: "03"})
		if err != nil || got.String() != "p:one-offs-archived/01" || tk.Identifier != "01" {
			t.Fatalf("got %v, %q, %v", got, tk.Identifier, err)
		}
	})
	t.Run("not found", func(t *testing.T) {
		_, _, err := tickets.FindOriginal("p", dir, tickets.Address{Project: "p", Epic: "one-offs", ID: "09"})
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != tickets.CodeUnknownTicket {
			t.Fatalf("err = %v, want %s", err, tickets.CodeUnknownTicket)
		}
	})
	t.Run("ambiguous", func(t *testing.T) {
		_, _, err := tickets.FindOriginal("p", dir, tickets.Address{Project: "p", Epic: "one-offs", ID: "05"})
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != tickets.CodeAmbiguousOriginal {
			t.Fatalf("err = %v, want %s", err, tickets.CodeAmbiguousOriginal)
		}
	})
}

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/closedchat"
)

func TestClosedChats(t *testing.T) {
	t.Parallel()
	const workspace = "closed chats"
	r := start(t, "closed-chats")
	client := apiclient.New(r.Socket)
	root := filepath.Dir(filepath.Dir(r.StateDir))

	type row struct {
		Title, Project, Harness string
		State                   closedchat.ChatState
		FolderGone, Cookie      bool
		// Files counts the conversations that have a file: a Codex chat also
		// lists the id gx gave it before Codex reported its own.
		Files int
	}
	want := []row{
		{"Fix the login redirect loop", "demo", "claude", closedchat.ChatStateRemoved, true, true, 2},
		{"Why is the disk strip flickering?", "demo", "codex", closedchat.ChatStateStopped, false, true, 1},
		{"Plan the newsletter archive page", "website", "claude", closedchat.ChatStateRemoved, false, false, 1},
		{"gx-1", "dotfiles", "claude", closedchat.ChatStateRemoved, false, false, 0},
		{"Rename the theme tokens", "old-site", "claude", closedchat.ChatStateRemoved, true, false, 1},
		{"Try the new fish prompt", "dotfiles", "codex", closedchat.ChatStateStopped, true, false, 1},
	}

	files := map[string]string{}
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".jsonl") {
			files[path] = d.Name()
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	list, err := client.Sessions.Closed(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	var got []row
	for _, c := range list {
		g := row{Title: c.Title, Project: c.Project, Harness: c.Harness, State: c.State}
		for _, id := range c.Conversations {
			rec, err := conversations.Read(filepath.Join(root, "data", "gx", "conversations"), id)
			if err != nil {
				t.Fatal(err)
			}
			_, err = os.Stat(rec.Dir)
			g.FolderGone = os.IsNotExist(err)
			for path, name := range files {
				if !strings.HasSuffix(name, id+".jsonl") {
					continue
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				g.Files++
				g.Cookie = g.Cookie || strings.Contains(string(raw), "cookie")
				if strings.Contains(string(raw), "zebra") {
					t.Errorf("%s holds zebra", path)
				}
			}
		}
		if noFile := c.Reason == closedchat.NoConversationReason; noFile == (g.Files > 0) {
			t.Errorf("%q: reason = %q with %d conversation files", c.Title, c.Reason, g.Files)
		}
		got = append(got, g)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("closed chats = %+v\nwant %+v", got, want)
	}

	projects, err := client.Reads.Projects(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(projects, func(p wire.ProjectInfo) bool { return p.Name == "old-site" }) {
		t.Errorf("old-site is a registered project: %+v", projects)
	}

	snap := r.Snapshot(t)
	inWorkspace := map[string]bool{}
	for _, p := range snap.Placements {
		if p.Workspace == workspace {
			inWorkspace[p.Session] = true
		}
	}
	var names []string
	for _, s := range snap.Sessions {
		if !inWorkspace[s.ID] {
			continue
		}
		names = append(names, s.Name)
		// The mock check reaches the Remove dialog through the Jump palette, which
		// lists another workspace's chat without typing only when it is actionable.
		if s.Name == "fix-login" && s.Actionable.Reason == "" {
			t.Errorf("fix-login raises no Actionable: %+v", s)
		}
	}
	slices.Sort(names)
	if wantNames := []string{want[5].Title, want[1].Title, "fix-login"}; !slices.Equal(names, wantNames) {
		t.Errorf("sessions in %q = %v, want %v", workspace, names, wantNames)
	}
	// The page opens on the default Workspace, the only one mixed has.
	if slices.ContainsFunc(snap.Workspaces, func(w wire.Workspace) bool { return w.Default && w.Name == workspace }) {
		t.Errorf("%q is the default workspace: %+v", workspace, snap.Workspaces)
	}
}

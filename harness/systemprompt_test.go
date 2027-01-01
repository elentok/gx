package harness_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
)

func TestWithGXSystemPrompt_AppendsOnce(t *testing.T) {
	got := harness.WithGXSystemPrompt(harness.WithGXSystemPrompt([]string{"--x"}))
	want := []string{"--x", "--append-system-prompt", harness.GXLoopPrompt}
	if !slices.Equal(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
}

func TestWithGXSystemPrompt_SkipsOnEitherFlag(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"--append-system-prompt", "--append-system-prompt-file"} {
		in := []string{flag, "v"}
		if got := harness.WithGXSystemPrompt(in); !slices.Equal(got, in) {
			t.Errorf("with %s: args = %q, want unchanged", flag, got)
		}
	}
}

func TestWithPromptFile_ReplacesEitherFlag(t *testing.T) {
	t.Parallel()
	for name, in := range map[string][]string{
		"file":   {"--x", "--append-system-prompt-file", "shared.md", "--y"},
		"inline": {"--x", "--append-system-prompt", "text", "--y"},
		"none":   {"--x", "--y"},
	} {
		got := harness.WithPromptFile(in, "mine.md")
		if n := strings.Count(strings.Join(got, " "), "--append-system-prompt"); n != 1 || slices.Contains(got, "--append-system-prompt") || !slices.Contains(got, "mine.md") || slices.Contains(got, "shared.md") || slices.Contains(got, "text") {
			t.Errorf("%s: args = %q, want one --append-system-prompt-file mine.md", name, got)
		}
	}
}

func TestGXLoopPromptWithNote_AddsOneLineNamingTheFile(t *testing.T) {
	t.Parallel()
	got := harness.GXLoopPromptWithNote("/s/note.md")
	if !strings.HasPrefix(got, harness.GXLoopPrompt) || strings.Contains(got, "\n") {
		t.Fatalf("prompt = %q", got)
	}
	if want := "read `/s/note.md` and treat it as part of your launch prompt."; !strings.HasSuffix(got, want) {
		t.Errorf("prompt lacks %q", want)
	}
}

func TestGXFilesSentence_IsTheSpecTextOnOneLine(t *testing.T) {
	t.Parallel()
	want := "To show the person a file you made (Markdown, HTML, a Mermaid diagram, a mock), never start your own HTTP server. Run `gx files url <path>` and send that link. gx hosts the file behind its web login. If the command refuses the path, save the file in the repo or a temp folder and run it again."
	if harness.GXFilesSentence != want {
		t.Errorf("GXFilesSentence = %q", harness.GXFilesSentence)
	}
	if strings.ContainsAny(harness.GXFilesSentence, "\r\n") {
		t.Error("GXFilesSentence contains a newline")
	}
}

func TestGXLoopPrompt_AskThenFilesOnOneLine(t *testing.T) {
	t.Parallel()
	if harness.GXLoopPrompt != harness.GXSystemPrompt+" "+harness.GXFilesSentence {
		t.Error("GXLoopPrompt is not the ask text then the files sentence")
	}
	if strings.ContainsAny(harness.GXLoopPrompt, "\r\n") {
		t.Error("GXLoopPrompt contains a newline")
	}
}

func TestGXLoopPrompt_TellsClaudeToWaitForTheNotice(t *testing.T) {
	t.Parallel()
	if harness.GXSystemPrompt != harness.GXAskText+" "+harness.GXWaitSentence+" "+harness.GXShellSentence {
		t.Error("GXSystemPrompt is not the ask text, the wait sentence, then the shell sentence")
	}
	if strings.ContainsAny(harness.GXWaitSentence, "\r\n") {
		t.Error("GXWaitSentence contains a newline")
	}
	for _, want := range []string{"completion notice", "Do not poll the task"} {
		if !strings.Contains(harness.GXLoopPrompt, want) {
			t.Errorf("GXLoopPrompt lacks %q", want)
		}
	}
	if strings.Contains(harness.GXLoopPrompt, "ListAgents") {
		t.Error("GXLoopPrompt contains ListAgents")
	}
	if strings.Contains(harness.GXWaitSentence, "ListAgents") {
		t.Error("GXWaitSentence contains ListAgents")
	}
}

func TestGXAskText_HandoffListsFindings(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"## Handoff", "findings", "call sites"} {
		if !strings.Contains(harness.GXAskText, want) {
			t.Errorf("GXAskText lacks %q", want)
		}
	}
}

// The harness adds no prompt by itself: its caller's args carry the flag, and
// launch and resume both pass them on.
func TestClaudeLaunchAndResume_PromptComesFromTheArgs(t *testing.T) {
	h, err := harness.Lookup(harness.Claude)
	if err != nil {
		t.Fatal(err)
	}
	launch := h.Launch(harness.LaunchOptions{SessionID: "s"})
	resume, _ := h.Resume("s", harness.LaunchOptions{})
	for name, cmd := range map[string]harness.Command{"launch": launch, "resume": resume} {
		if slices.Contains(cmd.Args, "--append-system-prompt") || slices.Contains(cmd.Args, "--append-system-prompt-file") {
			t.Errorf("%s args %q carry a prompt flag by themselves", name, cmd.Args)
		}
	}
	args := harness.WithGXChatPrompt([]string{"--x"}, "/p/files.md")
	opts := harness.LaunchOptions{SessionID: "s", Args: args}
	resume, _ = h.Resume("s", opts)
	for name, cmd := range map[string]harness.Command{"launch": h.Launch(opts), "resume": resume} {
		n := 0
		for _, a := range cmd.Args {
			if a == "--append-system-prompt-file" {
				n++
			}
		}
		if n != 1 || !slices.Contains(cmd.Args, "/p/files.md") {
			t.Errorf("%s args %q, want the files flag once", name, cmd.Args)
		}
	}
}

func TestGXChatPrompt_CardNoteReachesChatsOnly(t *testing.T) {
	t.Parallel()
	if harness.GXChatPrompt != harness.GXFilesSentence+" "+harness.GXCardNote {
		t.Error("GXChatPrompt is not the files sentence then the card note")
	}
	if strings.ContainsAny(harness.GXChatPrompt, "\r\n") {
		t.Error("GXChatPrompt contains a newline")
	}
	for _, kind := range []agentrunner.Kind{harness.Claude, harness.Codex} {
		if strings.Contains(harness.GXSystemPromptFor(kind), harness.GXCardNote) {
			t.Errorf("%s loop prompt carries the card note", kind)
		}
	}
}

func TestWithGXChatPrompt(t *testing.T) {
	t.Parallel()
	if got, want := harness.WithGXChatPrompt([]string{"--x"}, ""), []string{"--x", "--append-system-prompt", harness.GXChatPrompt}; !slices.Equal(got, want) {
		t.Errorf("inline = %q, want %q", got, want)
	}
	for _, flag := range []string{"--append-system-prompt", "--append-system-prompt-file"} {
		in := []string{flag, "v"}
		if got := harness.WithGXChatPrompt(in, "/p/files.md"); !slices.Equal(got, in) {
			t.Errorf("with %s: args = %q, want unchanged", flag, got)
		}
	}
}

func TestGXChatPromptFile_HoldsTheChatPrompt(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	path := harness.GXChatPromptFile()
	if path == "" || path == harness.GXSystemPromptFile() {
		t.Fatalf("path = %q, want its own file", path)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != harness.GXChatPrompt {
		t.Errorf("file = %q, want the chat prompt", got)
	}
}

func TestGXShellSentence_ReachesLoopPromptsOnly(t *testing.T) {
	t.Parallel()
	if strings.ContainsAny(harness.GXShellSentence, "\r\n") {
		t.Error("GXShellSentence contains a newline")
	}
	for _, want := range []string{"gx brief", "gx check", "sed -i", `"${VAR:?}"`} {
		if !strings.Contains(harness.GXShellSentence, want) {
			t.Errorf("GXShellSentence lacks %q", want)
		}
	}
	for name, prompt := range map[string]string{
		"claude": harness.GXSystemPromptFor(harness.Claude),
		"codex":  harness.GXSystemPromptFor(harness.Codex),
	} {
		if !strings.Contains(prompt, harness.GXShellSentence) {
			t.Errorf("%s prompt lacks the shell sentence", name)
		}
		if route := "write the script to a file with the file write tool, then run that file"; !strings.Contains(prompt, route) {
			t.Errorf("%s prompt lacks %q", name, route)
		}
	}
	if strings.Contains(harness.GXFilesSentence, harness.GXShellSentence) {
		t.Error("files-only prompt carries the shell sentence")
	}
}

// herdr refuses a launch argument with a newline (invalid_agent_argument), so
// the prompt must stay on one line.
func TestGXSystemPrompt_IsOneLine(t *testing.T) {
	if strings.ContainsAny(harness.GXSystemPrompt, "\r\n") {
		t.Errorf("GXSystemPrompt contains a newline: %q", harness.GXSystemPrompt)
	}
}

func TestGXSystemPromptFor_Codex(t *testing.T) {
	t.Parallel()
	got := harness.GXSystemPromptFor(harness.Codex)
	if strings.Contains(got, "AskUserQuestion") || !strings.Contains(got, "request_user_input") {
		t.Errorf("codex prompt names the wrong question tool: %q", got)
	}
	if strings.ContainsAny(got, "\r\n") {
		t.Errorf("codex prompt contains a newline: %q", got)
	}
	if want := strings.Replace(harness.GXAskText, "AskUserQuestion", "request_user_input", 1) + " " + harness.GXShellSentence + " " + harness.GXFilesSentence; got != want {
		t.Errorf("codex prompt is not the ask text with the tool renamed, the shell sentence, then the files sentence")
	}
	if strings.Contains(got, harness.GXWaitSentence) {
		t.Error("codex prompt carries the wait sentence")
	}
	if harness.GXSystemPromptFor(harness.Claude) != harness.GXLoopPrompt {
		t.Error("claude prompt changed")
	}
}

func TestTOMLString(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		`plain`:        `"plain"`,
		`say "hi"`:     `"say \"hi\""`,
		`a\b`:          `"a\\b"`,
		"two\nlines\t": `"two\nlines\t"`,
		"bell\x07":     `"bell\u0007"`,
		"héllo → ok":   `"héllo → ok"`,
	} {
		if got := harness.TOMLString(in); got != want {
			t.Errorf("TOMLString(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestGXSystemPromptFile_HoldsThePrompt(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	path := harness.GXSystemPromptFile()
	if path == "" {
		t.Fatal("no file written")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != harness.GXLoopPrompt {
		t.Errorf("file = %q, want the prompt", got)
	}
	if again := harness.GXSystemPromptFile(); again != path {
		t.Errorf("second call = %q, want %q", again, path)
	}
}

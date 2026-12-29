package chat

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/transcript"
)

// fakeSource is a Source that serves one session and records what the chat
// asks it to publish and note.
type fakeSource struct {
	metaMu    sync.Mutex // guards meta, which a test may change while a poll reads it
	dir       string
	meta      Meta
	res       wire.SessionResult
	refusal   *wire.SessionResult
	final     bool
	readers   map[string]bool
	codexHome string
	stopped   chan struct{}
	noted     chan string
	published chan [2]string
}

func newFakeSource() *fakeSource {
	return &fakeSource{
		readers: map[string]bool{"claude": true, "codex": true}, stopped: make(chan struct{}),
		noted: make(chan string, 16), published: make(chan [2]string, 16),
	}
}

func (f *fakeSource) SessionDir(string) (string, Meta, wire.SessionResult, error) {
	return f.dir, f.meta, f.res, nil
}
func (f *fakeSource) ReadableSession(string) (string, Meta, wire.SessionResult, error) {
	return f.dir, f.meta, f.res, nil
}
func (f *fakeSource) ReadMeta(string) (Meta, error) {
	f.metaMu.Lock()
	defer f.metaMu.Unlock()
	return f.meta, nil
}

func (f *fakeSource) setConversation(id string) {
	f.metaMu.Lock()
	defer f.metaMu.Unlock()
	f.meta.ConversationID = id
}
func (f *fakeSource) CheckProjectDir(string, string) (*wire.SessionResult, error) {
	return f.refusal, nil
}
func (f *fakeSource) HeldAsks(string) []ops.AskHookRequest { return nil }
func (f *fakeSource) AskReleased(string, string) bool      { return false }
func (f *fakeSource) StepFinal(FlowRef) bool               { return f.final }
func (f *fakeSource) NoteFailure(id string)                { f.noted <- id }
func (f *fakeSource) NoteCards(string)                     {}
func (f *fakeSource) Stopped() <-chan struct{}             { return f.stopped }
func (f *fakeSource) HasChatReader(h string) bool          { return f.readers[h] }
func (f *fakeSource) CodexHome(string) (string, error)     { return f.codexHome, nil }
func (f *fakeSource) Publish(event, id string)             { f.published <- [2]string{event, id} }
func (f *fakeSource) TicketAsk(string) (ticketlog.Question, string, bool) {
	return ticketlog.Question{}, "", false
}
func (f *fakeSource) ClaudeLogin(string) (claudeauth.State, bool) {
	return claudeauth.StateNotApplicable, false
}

func TestFailure_AQueueAgentGetsNoLoginFailure(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	cwd := "/work/proj"
	path := filepath.Join(config, "projects", transcript.Slugify(cwd), "conv.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"assistant","uuid":"e1","isApiErrorMessage":true,"error":"authentication_failed","timestamp":"2026-01-01T10:00:00Z"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	c := claudeChat(newFakeSource(), config)
	m := Meta{Harness: "claude", Dir: cwd, ConversationID: "conv", Status: wire.SessionStatus{State: wire.SessionIdle}}
	if f := c.Failure(m); f == nil || f.Kind != wire.FailureKindAuth {
		t.Fatalf("Failure = %+v, want auth for a plain chat", f)
	}
	m.RunTicket = "gx:e/01"
	if f := c.Failure(m); f != nil {
		t.Fatalf("Failure = %+v, want none for a Queue agent", f)
	}
}

func claudeChat(src Source, config string) *Chat {
	return claudeChatLogging(src, config, slog.DiscardHandler)
}

func claudeChatLogging(src Source, config string, h slog.Handler) *Chat {
	return New(Deps{
		Config: Config{Env: []string{"CLAUDE_CONFIG_DIR=" + config}},
		Source: src, Log: slog.New(h),
	})
}

func writeTranscript(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeTranscript_ADeletedTranscriptReadsAsNoneAndLogsNothing(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	cwd := "/work/proj"
	path := filepath.Join(config, "projects", transcript.Slugify(cwd), "conv.jsonl")
	writeTranscript(t, path, `{"type":"assistant","uuid":"e1","timestamp":"2026-01-01T10:00:00Z","message":{"model":"claude-replied","usage":{"input_tokens":7}}}`+"\n")
	var logs bytes.Buffer
	c := claudeChatLogging(newFakeSource(), config, slog.NewTextHandler(&logs, nil))
	c.cfg.TranscriptMissTTL = time.Nanosecond
	m := Meta{Harness: "claude", Dir: cwd, ConversationID: "conv", Model: "saved", Status: wire.SessionStatus{State: wire.SessionIdle}}
	if model, tokens := c.ReportedModelAndContext(m); model != "claude-replied" || tokens != 7 {
		t.Fatalf("ReportedModelAndContext = %q, %d, want claude-replied, 7", model, tokens)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if model, tokens := c.ReportedModelAndContext(m); model != "saved" || tokens != 0 {
			t.Errorf("ReportedModelAndContext = %q, %d, want saved, 0", model, tokens)
		}
	}
	if got, ok := c.ClaudeTranscript("s1", m); ok {
		t.Errorf("ClaudeTranscript = %q, want none", got)
	}
	if strings.Contains(logs.String(), "read reported model") {
		t.Errorf("logs = %s, want no read reported model", logs.String())
	}
}

func TestClaudeTranscript_FindsATranscriptMovedToAnotherProjectDir(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	cwd := "/work/proj"
	old := filepath.Join(config, "projects", transcript.Slugify(cwd), "conv.jsonl")
	writeTranscript(t, old, "{}\n")
	c := claudeChat(newFakeSource(), config)
	m := Meta{Dir: cwd, ConversationID: "conv"}
	if got, ok := c.ClaudeTranscript("s1", m); !ok || got != old {
		t.Fatalf("ClaudeTranscript = %q, %v, want %q", got, ok, old)
	}
	moved := filepath.Join(config, "projects", "-elsewhere", "conv.jsonl")
	writeTranscript(t, moved, "{}\n")
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	if got, ok := c.ClaudeTranscript("s1", m); !ok || got != moved {
		t.Fatalf("after the move: ClaudeTranscript = %q, %v, want %q", got, ok, moved)
	}
}

// A copy of the transcript under another project dir makes a glob ambiguous
// and so a miss: finding the expected one proves the glob was never run.
func TestClaudeTranscript_StatsTheExpectedSlugDirBeforeGlobbing(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	cwd := "/work/proj"
	want := filepath.Join(config, "projects", transcript.Slugify(cwd), "conv.jsonl")
	other := filepath.Join(config, "projects", "-elsewhere", "conv.jsonl")
	for _, p := range []string{want, other} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := claudeChat(newFakeSource(), config)
	got, ok := c.ClaudeTranscript("s1", Meta{Dir: cwd, ConversationID: "conv"})
	if !ok || got != want {
		t.Fatalf("ClaudeTranscript = %q, %v, want %q", got, ok, want)
	}
}

func TestClaudeTranscript_ReadsTheConfigDirFromTheServerEnv(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	cwd := "/work/proj"
	want := filepath.Join(config, "projects", transcript.Slugify(cwd), "conv.jsonl")
	if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := claudeChat(newFakeSource(), config)
	got, ok := c.ClaudeTranscript("s1", Meta{Dir: cwd, ConversationID: "conv"})
	if !ok || got != want {
		t.Fatalf("ClaudeTranscript = %q, %v, want %q", got, ok, want)
	}
}

func TestClaudeTranscript_KeepsAnExitedSessionsMissPastTheBaseTTL(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	c := claudeChat(newFakeSource(), config)
	c.cfg.TranscriptMissTTL = time.Nanosecond
	m := Meta{Dir: "/work/proj", ConversationID: "conv", Status: wire.SessionStatus{State: wire.SessionExited}}
	if got, ok := c.ClaudeTranscript("s1", m); ok {
		t.Fatalf("ClaudeTranscript = %q before the transcript exists", got)
	}
	other := filepath.Join(config, "projects", "-elsewhere", "conv.jsonl")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := c.ClaudeTranscript("s1", m); ok {
		t.Fatalf("ClaudeTranscript = %q, want the remembered miss", got)
	}
	c.ForgetMiss("conv")
	if got, ok := c.ClaudeTranscript("s1", m); !ok || got != other {
		t.Fatalf("after ForgetMiss: ClaudeTranscript = %q, %v, want %q", got, ok, other)
	}
}

func TestFailure_StatusDecidesBeforeTheTranscript(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	c := claudeChat(src, t.TempDir())
	m := Meta{Harness: "claude", Status: wire.SessionStatus{State: wire.SessionRateLimited, Message: "later"}}
	f := c.Failure(m)
	if f == nil || f.Kind != wire.FailureKindRateLimit || f.Text != "later" {
		t.Fatalf("Failure = %+v, want a rate-limit failure with the status message", f)
	}
	if c.Failure(Meta{Harness: "claude", Status: wire.SessionStatus{State: wire.SessionIdle}}) != nil {
		t.Fatal("an idle session without a transcript has no failure")
	}
}

func TestPoll_PublishesOnTranscriptGrowth(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	cwd := "/work/proj"
	path := filepath.Join(config, "projects", transcript.Slugify(cwd), "conv.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := newFakeSource()
	src.meta = Meta{ID: "s1", Harness: "claude", Dir: cwd, ConversationID: "conv"}
	c := claudeChat(src, config)
	c.cfg.ChatPollInterval = 5 * 1e6
	p := c.NewPoll("dir", "s1")
	defer p.Close()
	p.SetActive(true)
	<-src.noted
	<-src.noted // the first tick has finished
	if err := os.WriteFile(path, []byte("{}\n{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := <-src.published
	if got != [2]string{wire.EventSessionChatChanged, "s1"} {
		t.Fatalf("published %v, want a chat-changed event for s1", got)
	}
}

func TestWatchOutput_EndsAfterItsWindowOrAtServerStop(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		window time.Duration
		stop   bool
	}{
		"window":      {window: 20 * time.Millisecond},
		"server stop": {window: time.Hour, stop: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newClaudeFixture(t)
			c := claudeChat(f.src, f.config)
			c.cfg.ChatPollInterval = 5 * time.Millisecond
			done := make(chan struct{})
			watch := c.WatchOutput("dir", "s1", tc.window)
			go func() { watch(); close(done) }()
			if tc.stop {
				close(f.src.stopped)
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the watch did not end")
			}
		})
	}
}

// The page loads the chat when the turn starts, so a write between that load and
// the first tick must still publish, also the one that creates the transcript.
func TestPoll_PublishesAWriteBeforeTheFirstTick(t *testing.T) {
	t.Parallel()
	for name, before := range map[string][]string{"growth": {"{}"}, "new file": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newClaudeFixture(t)
			if before != nil {
				writeLines(t, f.path, before...)
			}
			c := claudeChat(f.src, f.config)
			// Long enough that the write below lands before the first tick.
			c.cfg.ChatPollInterval = 200 * time.Millisecond
			p := c.NewPoll("dir", "s1")
			defer p.Close()
			p.SetActive(true)
			writeLines(t, f.path, "{}", "{}")
			<-f.src.noted
			<-f.src.noted // the first tick has finished
			select {
			case got := <-f.src.published:
				if got != [2]string{wire.EventSessionChatChanged, "s1"} {
					t.Fatalf("published %v, want a chat-changed event for s1", got)
				}
			default:
				t.Fatal("the first tick published nothing for the write before it")
			}
		})
	}
}

// /clear moves the session to a new conversation and so a new transcript. The
// page's last-message id belongs to the old file, so the poll must publish for
// the move, or the page's next send is refused as stale.
func TestPoll_PublishesWhenTheConversationMoves(t *testing.T) {
	t.Parallel()
	config := t.TempDir()
	cwd := "/work/proj"
	for _, conv := range []string{"old", "new"} {
		path := filepath.Join(config, "projects", transcript.Slugify(cwd), conv+".jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := newFakeSource()
	src.meta = Meta{ID: "s1", Harness: "claude", Dir: cwd, ConversationID: "old"}
	c := claudeChat(src, config)
	c.cfg.ChatPollInterval = 5 * 1e6
	p := c.NewPoll("dir", "s1")
	defer p.Close()
	p.SetActive(true)
	<-src.noted
	<-src.noted // the old transcript is the baseline
	select {
	case got := <-src.published:
		t.Fatalf("published %v before the conversation moved", got)
	default:
	}
	src.setConversation("new")
	got := <-src.published
	if got != [2]string{wire.EventSessionChatChanged, "s1"} {
		t.Fatalf("published %v, want a chat-changed event for s1", got)
	}
}

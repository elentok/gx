package coreseed

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/storeseed"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// WorkerConfig is the fake worker's config for sc. gx, env and hold are the
// fixture's gx binary, the worker's env and its hold file; the usage resets are
// relative to now.
func WorkerConfig(sc spec.Scenario, root, gx string, env []string, hold string, now time.Time) agentfake.WorkerConfig {
	holdTimeout := "30s"
	if sc.Hold {
		holdTimeout = "1h"
	}
	wcfg := agentfake.WorkerConfig{Gx: gx, Env: env, Hold: hold, HoldTimeout: holdTimeout, Behaviour: sc.Behaviour, Design: sc.Design, DesignHold: sc.DesignHold, DesignByMap: sc.DesignByMap, DesignTextByMap: sc.DesignTextByMap, Chat: sc.Chat, Judge: JudgeConfig(root, sc.Judge), Transcript: sc.Transcripts, ExitAfterAsk: sc.AgentExitsAfterAsk, RateLimitReset: sc.RateLimitReset}
	if sc.Usage {
		resets := now.Add(72 * time.Hour).Unix()
		wcfg.Usage = &agentfake.UsageConfig{
			FiveHour: agentfake.UsageWindow{UsedPercentage: 10, ResetsAt: resets},
			SevenDay: agentfake.UsageWindow{UsedPercentage: 99, ResetsAt: resets},
		}
	}
	if sc.RateLimitFromUsage {
		// The window stays open until the flow creates the release file; the fake sets the
		// window's reset when it hits the limit.
		wcfg.RateLimitFromUsage = true
		wcfg.RateLimitReset = "1h"
		wcfg.Usage = &agentfake.UsageConfig{FiveHour: agentfake.UsageWindow{UsedPercentage: 100}}
	}
	if sc.CodexUsage {
		wcfg.CodexUsage = &agentfake.UsageWindow{UsedPercentage: 99, ResetsAt: now.Add(72 * time.Hour).Unix()}
	}
	return wcfg
}

// EpicTickets writes the tickets of epic e (at address addr) and their logs
// and pause rounds.
func EpicTickets(store string, sc spec.Scenario, addr string, e spec.Epic) error {
	for _, tk := range e.Tickets {
		if err := servertest.WriteTicketFile(store, e.Project, e.Name, tk.ID, tk.Slug, tk.Opts); err != nil {
			return err
		}
		ticketPath := filepath.Join(store, e.Project, e.Name, "issues", tk.ID+"-"+tk.Slug+".md")
		if err := storeseed.SeedTicketLog(ticketPath, sc.TicketLogs[addr+"/"+tk.ID]); err != nil {
			return err
		}
		if tk.Opts.PauseReason != "" {
			var err error
			if q, ok := sc.Questions[addr+"/"+tk.ID]; ok {
				err = questionseed.Seed(ticketPath, q)
			} else {
				err = PauseRound(ticketPath, tk.Opts.PauseReason, sc.Recommend[addr+"/"+tk.ID])
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// Archived writes each archived epic under its project's .archive folder.
func Archived(store, root string, archived []spec.ArchivedEpic) error {
	for _, a := range archived {
		dir := filepath.Join(store, a.Project, ".archive", a.Name)
		if err := os.MkdirAll(filepath.Join(dir, "issues"), 0o755); err != nil {
			return err
		}
		if err := WriteEpicMD(root, filepath.Join(dir, "ticket.md"), a.Meta, a.Body); err != nil {
			return err
		}
		if err := imageseed.EpicImages(filepath.Join(dir, "images"), a.Images); err != nil {
			return err
		}
		for _, tk := range a.Tickets {
			// Not WriteTicketFile: it would write a project.json into .archive.
			if a.Full {
				body := servertest.TicketFrontMatter(tk.ID, tk.Opts) + "# " + tk.Slug + "\n"
				if err := os.WriteFile(filepath.Join(dir, "issues", tk.ID+"-"+tk.Slug+".md"), []byte(body), 0o644); err != nil {
					return err
				}
				continue
			}
			extra := ""
			if tk.Opts.Unique != "" {
				extra += "unique: " + tk.Opts.Unique + "\n"
			}
			if tk.Opts.OriginalAddress != "" {
				extra += "original_address: " + tk.Opts.OriginalAddress + "\n"
			}
			body := "---\nid: \"" + tk.ID + "\"\nstatus: " + cmp.Or(tk.Opts.Status, "open") + "\ntype: implement\n" + extra + "---\n# " + tk.Slug + "\n"
			if err := os.WriteFile(filepath.Join(dir, "issues", tk.ID+"-"+tk.Slug+".md"), []byte(body), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// WriteEpicMD writes an epic's ticket.md. meta is the frontmatter lines, and
// root replaces spec.RootToken in body.
func WriteEpicMD(root, path, meta, body string) error {
	body = strings.ReplaceAll(body, spec.RootToken, root)
	return os.WriteFile(path, []byte("---\n"+meta+"---\n"+body), 0o644)
}

// PauseRound opens the round a real pause of reason opens: a question only
// where the reply goes to the agent, else a repair round. A recommendation is
// stored on it as an investigate agent would.
func PauseRound(ticketPath, reason string, rec spec.Recommendation) error {
	summary := "Seeded pause: " + reason
	ev := ticketlog.LogEvent{Type: ticketlog.EventPauseRepair, By: "gx", PauseKind: reason, Reason: summary}
	if schema.PauseReason(reason).AsksQuestion() {
		ev = ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "gx", Summary: summary}
	}
	if _, err := ticketlog.AppendLog(ticketPath, ev); err != nil {
		return err
	}
	if rec.Verb == "" {
		return nil
	}
	_, err := ticketlog.RecommendOpenRound(ticketPath, rec.Verb, rec.Diagnosis)
	return err
}

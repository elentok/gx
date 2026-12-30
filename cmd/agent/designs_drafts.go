package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/spf13/cobra"
)

// newDesignsDraftsCmd is `gx designs drafts`: the New Design drafts the web
// form keeps on the server. It calls the routes the form calls.
func newDesignsDraftsCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "drafts", Short: "New Design drafts kept by the server", Args: cobra.NoArgs}
	cmd.AddCommand(newDraftsListCmd(d), newDraftsShowCmd(d), newDraftsSaveCmd(d), newDraftsCreateCmd(d), newDraftsSetCmd(d), newDraftsDeleteCmd(d), newDraftsRemoveIfEmptyCmd(d), newDraftsLeaseCmd(d), newDraftsLastProjectCmd(d), newDraftsSlugTakenCmd(d), newDraftsImageCmd(d))
	return cmd
}

// newDraftsImageCmd is `gx designs drafts image`: the images of a draft.
func newDraftsImageCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "image", Short: "images of a draft", Args: cobra.NoArgs}
	cmd.AddCommand(newDraftsImageAddCmd(d), newDraftsImageGetCmd(d), newDraftsImageRmCmd(d))
	return cmd
}

func newDraftsImageGetCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var out string
	cmd := &cobra.Command{
		Use:   "get <draft> <id>",
		Short: "print a draft image's bytes, or save them with -o",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			return runImageGet(c, d, jsonOut, out, args[1], func(ctx context.Context, cl *apiclient.Client) ([]byte, string, error) {
				return cl.Sessions.DesignDraftImage(ctx, args[0], args[1])
			})
		},
	}
	addImageGetFlags(cmd, &out, &jsonOut)
	return cmd
}

// newDesignsImagesCmd is `gx designs images`: the images/ folder of a map.
func newDesignsImagesCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "images", Short: "images/ folder of a map epic", Args: cobra.NoArgs}
	cmd.AddCommand(newDesignsImagesListCmd(d), newDesignsImagesGetCmd(d))
	return cmd
}

func newDesignsImagesListCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "list <project:epic>",
		Short: "list a map epic's images in order",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			items, err := cl.Sessions.DesignImages(c.Context(), args[0])
			if err != nil {
				return err
			}
			if jsonOut {
				return writeJSON(c.OutOrStdout(), items)
			}
			for _, it := range items {
				fmt.Fprintf(c.OutOrStdout(), "%s\t%s\n", it.ID, it.Name)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the list as JSON")
	return cmd
}

func newDesignsImagesGetCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var out string
	cmd := &cobra.Command{
		Use:   "get <project:epic> <id>",
		Short: "print a map image's bytes, or save them with -o",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			return runImageGet(c, d, jsonOut, out, args[1], func(ctx context.Context, cl *apiclient.Client) ([]byte, string, error) {
				return cl.Sessions.DesignImage(ctx, args[0], args[1])
			})
		},
	}
	addImageGetFlags(cmd, &out, &jsonOut)
	return cmd
}

func newDraftsImageAddCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "add <draft> <file>",
		Short: "attach an image or other file to a draft",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDraftsImageAdd(c.Context(), cl, c.OutOrStdout(), jsonOut, args[0], args[1])
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func newDraftsImageRmCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "rm <draft> <id>",
		Short: "remove an image from a draft",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDraftsImageRm(c.Context(), cl, c.OutOrStdout(), jsonOut, args[0], args[1])
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runDraftsImageAdd uploads the file's bytes; the server decides image or file
// from the bytes, and keeps the base name for a file.
func runDraftsImageAdd(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, draft, file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	res, err := cl.Sessions.AddDesignDraftImage(ctx, draft, filepath.Base(file), data)
	return printDraftImageResult(w, jsonOut, res, err)
}

func runDraftsImageRm(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, draft, image string) error {
	res, err := cl.Sessions.RemoveDesignDraftImage(ctx, draft, image)
	return printDraftImageResult(w, jsonOut, res, err)
}

func printDraftImageResult(w io.Writer, jsonOut bool, res wire.SessionImageResult, err error) error {
	if apiclient.IsNotRunning(err) {
		res, err = wire.SessionImageResult{Refused: true, Reason: wire.ReasonServerNotRunning, Message: "no server is running; start it with `gx server start`"}, nil
	}
	if err != nil {
		return fmt.Errorf("server write failed: %w", err)
	}
	return printImageResult(w, jsonOut, res)
}

// draftNotRunning is the refusal every drafts verb prints when no server
// answers: the verbs never start the server.
func draftNotRunning[R draftResult[R]](err error) (R, bool) {
	var zero R
	if apiclient.IsNotRunning(err) {
		return zero.WithRefusal(wire.ReasonServerNotRunning), true
	}
	return zero, false
}

// draftResult is what the Design and chat drafts routes share: a result that
// can be refused, and can be built as a refusal.
type draftResult[R any] interface {
	Refusal() (refused bool, reason, message string)
	WithRefusal(reason string) R
}

// refusalError is the text form of a refusal; a refusal with no message
// (the CLI's own server-not-running one) prints the reason alone.
func refusalError(reason, message string) error {
	if message == "" {
		return fmt.Errorf("refused (%s)", reason)
	}
	return fmt.Errorf("refused (%s): %s", reason, message)
}

func writeDraftJSON(w io.Writer, v any) error {
	stamped, err := cmdbase.StampProvenance(v, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(stamped)
}

// printDraftResult prints a read, save or delete result: the JSON form, or a
// refusal as an error, or text via ok.
func printDraftResult[R draftResult[R]](w io.Writer, jsonOut bool, res R, err error, ok func(R) error) error {
	if r, down := draftNotRunning[R](err); down {
		res, err = r, nil
	}
	if err != nil {
		return fmt.Errorf("server call failed: %w", err)
	}
	refused, reason, message := res.Refusal()
	if jsonOut {
		if err := writeDraftJSON(w, res); err != nil {
			return err
		}
		return cmdbase.JSONRefusalExit(refused)
	}
	if refused {
		return refusalError(reason, message)
	}
	return ok(res)
}

func runDraftsList(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool) error {
	items, err := cl.Sessions.DesignDrafts(ctx)
	if apiclient.IsNotRunning(err) {
		return fmt.Errorf("refused (%s): no server is running; start it with `gx server start`", wire.ReasonServerNotRunning)
	}
	if err != nil {
		return fmt.Errorf("server call failed: %w", err)
	}
	if jsonOut {
		return writeDraftJSON(w, struct {
			Drafts []ops.DesignDraftItem `json:"drafts"`
		}{items})
	}
	for _, it := range items {
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%d images\n", it.ID, it.Project, it.Label, it.ImageCount); err != nil {
			return err
		}
	}
	return nil
}

func runDraftsShow(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, id string) error {
	res, err := cl.Sessions.DesignDraft(ctx, id)
	return printDraftResult(w, jsonOut, res, err, func(res ops.DesignDraftSaveResult) error {
		_, err := fmt.Fprintln(w, res.Draft.Idea)
		return err
	})
}

func runDraftsDelete(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, id string) error {
	res, err := cl.Sessions.DeleteDesignDraft(ctx, id)
	return printDraftResult(w, jsonOut, res, err, func(ops.DesignDraftSaveResult) error { return nil })
}

func runDraftsSave(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, req ops.DesignDraftSaveRequest) error {
	res, err := cl.Sessions.SaveDesignDraft(ctx, req)
	return printDraftResult(w, jsonOut, res, err, func(res ops.DesignDraftSaveResult) error {
		if res.Deleted {
			return nil
		}
		_, err := fmt.Fprintf(w, "%s\trevision %d\n", res.Draft.ID, res.Draft.Revision)
		return err
	})
}

func newDraftsListCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "list the drafts, most recently edited first",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDraftsList(c.Context(), cl, c.OutOrStdout(), jsonOut)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the list as JSON")
	return cmd
}

func newDraftsShowCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "show <id>",
		Short: "print a draft's idea",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDraftsShow(c.Context(), cl, c.OutOrStdout(), jsonOut, args[0])
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the whole draft (or refusal) as JSON")
	return cmd
}

func newDraftsDeleteCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "delete a draft and its images",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDraftsDelete(c.Context(), cl, c.OutOrStdout(), jsonOut, args[0])
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return cmd
}

// runDraftsRemoveIfEmpty prints nothing when the draft was deleted. Content
// that keeps the draft is a refusal (draft-not-empty), like a missing draft.
func runDraftsRemoveIfEmpty(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, id string) error {
	res, err := cl.Sessions.RemoveDesignDraftIfEmpty(ctx, id)
	return printDraftResult(w, jsonOut, res, err, func(ops.DesignDraftSaveResult) error { return nil })
}

func runDraftsLease(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, id string) error {
	res, err := cl.Sessions.LeaseDesignDraft(ctx, id)
	return printDraftResult(w, jsonOut, res, err, func(ops.DesignDraftSaveResult) error { return nil })
}

// newDraftsIDCmd builds a one-argument drafts verb around run.
func newDraftsIDCmd(d Deps, use, short string, run func(context.Context, *apiclient.Client, io.Writer, bool, string) error) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   use + " <id>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return run(c.Context(), cl, c.OutOrStdout(), jsonOut, args[0])
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return cmd
}

func newDraftsRemoveIfEmptyCmd(d Deps) *cobra.Command {
	return newDraftsIDCmd(d, "remove-if-empty", "delete a draft only while it is still empty", runDraftsRemoveIfEmpty)
}

func newDraftsLeaseCmd(d Deps) *cobra.Command {
	return newDraftsIDCmd(d, "lease", "ping a draft's page lease so the sweep skips it", runDraftsLease)
}

// runDraftsLastProject prints the shared last-used project, or sets it when
// project is non-empty and prints the new value.
func runDraftsLastProject(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, project string) error {
	var res ops.DesignLastProject
	var err error
	if project == "" {
		res, err = cl.Sessions.DesignLastProject(ctx)
	} else {
		res, err = cl.Sessions.SetDesignLastProject(ctx, project)
	}
	if apiclient.IsNotRunning(err) {
		return fmt.Errorf("refused (%s): no server is running; start it with `gx server start`", wire.ReasonServerNotRunning)
	}
	if err != nil {
		return fmt.Errorf("server call failed: %w", err)
	}
	if jsonOut {
		return writeDraftJSON(w, res)
	}
	_, err = fmt.Fprintln(w, res.Project)
	return err
}

func newDraftsLastProjectCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "last-project [project]",
		Short: "print the last project the New Design form used, or set it",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			project := ""
			if len(args) == 1 {
				project = args[0]
			}
			return runDraftsLastProject(c.Context(), cl, c.OutOrStdout(), jsonOut, project)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the result as JSON")
	return cmd
}

func newDraftsSlugTakenCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "slug-taken <project> <slug>",
		Short: "print whether a slug is already used by an epic of the project",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			res, err := cl.Sessions.DesignDraftSlugTaken(c.Context(), args[0], args[1])
			if apiclient.IsNotRunning(err) {
				return fmt.Errorf("refused (%s): no server is running; start it with `gx server start`", wire.ReasonServerNotRunning)
			}
			if err != nil {
				return fmt.Errorf("server call failed: %w", err)
			}
			if jsonOut {
				return writeDraftJSON(c.OutOrStdout(), res)
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), res.Taken)
			return err
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the result as JSON")
	return cmd
}

func newDraftsSaveCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var req ops.DesignDraftSaveRequest
	cmd := &cobra.Command{
		Use:   "save <id> --revision <n> [--idea text|-]",
		Short: "save a draft's prompt against the revision you last saw",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			idea, err := readIdea(req.Idea, c.InOrStdin())
			if err != nil {
				return err
			}
			req.ID, req.Idea = args[0], idea
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDraftsSave(c.Context(), cl, c.OutOrStdout(), jsonOut, req)
		},
	}
	cmd.Flags().IntVar(&req.Revision, "revision", 0, "the revision you last saw")
	cmd.Flags().StringVar(&req.Idea, "idea", "", "idea, or - to read it from stdin")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return cmd
}

// newDraftsCreateCmd is `gx designs drafts create`: a draft with its project,
// slug and idea in one call. It joins the workspace of GX_AGENT_SESSION.
func newDraftsCreateCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var req ops.DesignDraftCreateRequest
	cmd := &cobra.Command{
		Use:   "create --project <p> --slug <s> --idea text|-",
		Short: "save a New Design draft and print its id",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			idea, err := readIdea(req.Idea, c.InOrStdin())
			if err != nil {
				return err
			}
			req.Idea = idea
			req.FromSession = os.Getenv(holder.AgentSessionEnv)
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			res, err := cl.Sessions.CreateDesignDraft(c.Context(), req)
			return printDraftResult(c.OutOrStdout(), jsonOut, res, err, func(res ops.DesignDraftSaveResult) error {
				_, err := fmt.Fprintln(c.OutOrStdout(), res.Draft.ID)
				return err
			})
		},
	}
	cmd.Flags().StringVar(&req.Project, "project", "", "project of the Design")
	cmd.Flags().StringVar(&req.Slug, "slug", "", "slug of the Design")
	cmd.Flags().StringVar(&req.Idea, "idea", "", "idea, or - to read it from stdin")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("slug")
	return cmd
}

func runDraftsSet(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, req ops.DesignDraftTargetRequest) error {
	res, err := cl.Sessions.SetDesignDraftTarget(ctx, req)
	return printDraftResult(w, jsonOut, res, err, func(res ops.DesignDraftSaveResult) error {
		_, err := fmt.Fprintf(w, "%s\t%s\t%s\n", res.Draft.ID, res.Draft.Project, res.Draft.Slug)
		return err
	})
}

// newDraftsSetCmd is `gx designs drafts set`: the revision-free write of a
// draft's project and slug. Only the flags given are sent; --slug "" clears it.
func newDraftsSetCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var project, slug string
	cmd := &cobra.Command{
		Use:   "set <id> [--project p] [--slug s]",
		Short: "set a draft's project and slug (an empty slug clears it)",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			req := ops.DesignDraftTargetRequest{ID: args[0]}
			if c.Flags().Changed("project") {
				req.Project = &project
			}
			if c.Flags().Changed("slug") {
				req.Slug = &slug
			}
			return runDraftsSet(c.Context(), cl, c.OutOrStdout(), jsonOut, req)
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "project")
	cmd.Flags().StringVar(&slug, "slug", "", "slug (empty clears it)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return cmd
}

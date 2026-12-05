// Command mrman is a terminal code-review tool: a Go reimplementation of
// tuicr with multi-forge support (GitHub, GitLab, Azure DevOps, Forgejo).
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"fmt"
	"os"

	"github.com/infrashift/mrman/internal/agentsubmit"

	"github.com/infrashift/mrman/internal/cli"
	"github.com/infrashift/mrman/internal/persistence"
	"github.com/infrashift/mrman/internal/reviewcli"
	"github.com/infrashift/mrman/internal/ui"
)

func main() {
	args, err := cli.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	switch args.Command {
	case cli.CommandNone:
		return // help/version printed by the CLI layer
	case cli.CommandTui:
		if err := ui.Run(args.Tui); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	case cli.CommandPr:
		if args.Tui.JSON {
			if err := ui.RunPrHeadless(args.PrTarget, args.Tui, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			return
		}
		if err := ui.RunPr(args.PrTarget, args.Tui); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	case cli.CommandReviewList, cli.CommandReviewAdd, cli.CommandReviewComments,
		cli.CommandReviewWatch, cli.CommandReviewSubmit, cli.CommandReviewThreads, cli.CommandReviewResolve,
		cli.CommandReviewReply, cli.CommandReviewEdit, cli.CommandReviewFindings, cli.CommandReviewAdvise,
		cli.CommandReviewWaive:
		if err := runReview(args); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	}
}

func runReview(args *cli.Args) error {
	store, err := persistence.NewDefaultStore()
	if err != nil {
		return err
	}
	opts := reviewcli.Options{
		Repo:       args.Review.Repo,
		All:        args.Review.All,
		Session:    args.Review.Session,
		Input:      args.Review.Input,
		Type:       args.Review.Type,
		TargetFile: args.Review.TargetFile,
		Line:       args.Review.Line,
		EndLine:    args.Review.EndLine,
		Side:       args.Review.Side,
		Username:   args.Review.Username,
		Comment:    args.Review.Comment,
	}
	switch args.Command {
	case cli.CommandReviewList:
		return reviewcli.List(store, opts, os.Stdout)
	case cli.CommandReviewAdd:
		return reviewcli.Add(store, opts, os.Stdout)
	case cli.CommandReviewComments:
		return reviewcli.Comments(store, opts, os.Stdout)
	case cli.CommandReviewWatch:
		return runWatch(store, opts, args)
	case cli.CommandReviewSubmit:
		return runSubmit(store, opts, args)
	case cli.CommandReviewThreads:
		if args.Review.Findings {
			return agentsubmit.Findings(store, opts, os.Stdout)
		}
		return agentsubmit.Threads(store, opts, os.Stdout)
	case cli.CommandReviewResolve:
		return runResolve(store, opts, args)
	case cli.CommandReviewReply:
		return runReply(store, opts, args)
	case cli.CommandReviewEdit:
		return runEdit(store, opts, args)
	case cli.CommandReviewFindings:
		return agentsubmit.ForgeFindings(store, opts, os.Stdout)
	case cli.CommandReviewAdvise, cli.CommandReviewWaive:
		return runAdvisory(store, opts, args)
	}
	return nil
}

// runWatch streams until the session closes or the user interrupts. SIGINT
// ends the stream with a closed event rather than a broken pipe, so an agent
// sees a clean terminator either way.
func runWatch(store *persistence.Store, opts reviewcli.Options, args *cli.Args) error {
	done := make(chan struct{})
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		close(done)
	}()
	defer signal.Stop(signals)

	out := bufio.NewWriter(os.Stdout)
	defer out.Flush() //nolint:errcheck // the stream is already terminated
	return reviewcli.Watch(store, opts, reviewcli.WatchOptions{
		Interval: time.Duration(args.Review.IntervalMS) * time.Millisecond,
		Timeout:  time.Duration(args.Review.TimeoutSeconds) * time.Second,
		Since:    args.Review.Since,
		Done:     done,
	}, out)
}

// bodyArg is a reply's or edit's body: the argument, or --input: @file or
// - (stdin).
func bodyArg(args *cli.Args) (string, error) {
	switch in := args.Review.Input; {
	case in == "-":
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", err
		}
		return string(data), nil
	case strings.HasPrefix(in, "@"):
		data, err := os.ReadFile(strings.TrimPrefix(in, "@")) //nolint:gosec // G703: reading the user-named body file is the point
		if err != nil {
			return "", fmt.Errorf("--input: %w", err)
		}
		return string(data), nil
	case in != "":
		return "", fmt.Errorf("--input takes @file or -")
	}
	return args.Review.Comment, nil
}

// writeRefusal renders an interlock refusal as JSON on stdout and exits 1,
// like runSubmit does; any other error is returned.
func writeRefusal(err error) error {
	if denied, ok := errors.AsType[*agentsubmit.PolicyDenied](err); ok {
		if writeErr := json.NewEncoder(os.Stdout).Encode(denied); writeErr != nil {
			return writeErr
		}
		os.Exit(1)
	}
	if denied, ok := errors.AsType[*agentsubmit.SubmitDenied](err); ok {
		if writeErr := agentsubmit.WriteDenial(os.Stdout, denied); writeErr != nil {
			return writeErr
		}
		os.Exit(1)
	}
	return err
}

// runEdit edits a pull-request-level comment, rendering a refusal as JSON
// on stdout like runSubmit does.
func runEdit(store *persistence.Store, opts reviewcli.Options, args *cli.Args) error {
	body, err := bodyArg(args)
	if err != nil {
		return err
	}
	return writeRefusal(agentsubmit.Edit(store, agentsubmit.EditOptions{
		Options: agentsubmit.Options{
			Options:        opts,
			GrantPolicy:    args.Review.GrantPolicy,
			GrantNamespace: args.Review.GrantNamespace,
			Garmr:          args.Review.Garmr,
			RunID:          args.Review.RunID,
			Agent:          args.Review.Agent,
		},
		SummaryID: args.Review.SummaryID,
		Body:      body,
	}, os.Stdout))
}

// runReply answers in a thread, rendering a refusal as JSON on stdout like
// runSubmit does.
func runReply(store *persistence.Store, opts reviewcli.Options, args *cli.Args) error {
	body, err := bodyArg(args)
	if err != nil {
		return err
	}
	var thread string
	if len(args.Review.ThreadIDs) > 0 {
		thread = args.Review.ThreadIDs[len(args.Review.ThreadIDs)-1]
	}
	return writeRefusal(agentsubmit.Reply(store, agentsubmit.ReplyOptions{
		Options: agentsubmit.Options{
			Options:        opts,
			GrantPolicy:    args.Review.GrantPolicy,
			GrantNamespace: args.Review.GrantNamespace,
			Garmr:          args.Review.Garmr,
			RunID:          args.Review.RunID,
			Agent:          args.Review.Agent,
		},
		ThreadID: thread,
		ParentID: args.Review.ParentID,
		Body:     body,
	}, os.Stdout))
}

// runResolve resolves threads, rendering a refusal as JSON on stdout like
// runSubmit does.
func runResolve(store *persistence.Store, opts reviewcli.Options, args *cli.Args) error {
	err := agentsubmit.Resolve(store, agentsubmit.ResolveOptions{
		Options: agentsubmit.Options{
			Options:        opts,
			GrantPolicy:    args.Review.GrantPolicy,
			GrantNamespace: args.Review.GrantNamespace,
			Garmr:          args.Review.Garmr,
			RunID:          args.Review.RunID,
			Agent:          args.Review.Agent,
		},
		ThreadIDs: args.Review.ThreadIDs,
		Reply:     args.Review.Reply,
	}, os.Stdout)
	err = writeRefusal(err)
	if errors.Is(err, agentsubmit.ErrPartialResolve) {
		// The JSON on stdout already says which threads failed and why.
		os.Exit(1)
	}
	return err
}

// runSubmit posts a review, rendering an interlock refusal as JSON on stdout
// so an agent can parse the reason rather than scraping a message.
func runSubmit(store *persistence.Store, opts reviewcli.Options, args *cli.Args) error {
	err := agentsubmit.Submit(store, agentsubmit.Options{
		Options:        opts,
		Event:          args.Review.Event,
		GrantPolicy:    args.Review.GrantPolicy,
		GrantNamespace: args.Review.GrantNamespace,
		Garmr:          args.Review.Garmr,
		RunID:          args.Review.RunID,
		Agent:          args.Review.Agent,
	}, os.Stdout)
	if denied, ok := errors.AsType[*agentsubmit.PolicyDenied](err); ok {
		if writeErr := json.NewEncoder(os.Stdout).Encode(denied); writeErr != nil {
			return writeErr
		}
		os.Exit(1)
	}
	if denied, ok := errors.AsType[*agentsubmit.SubmitDenied](err); ok {
		if writeErr := agentsubmit.WriteDenial(os.Stdout, denied); writeErr != nil {
			return writeErr
		}
		os.Exit(1)
	}
	if errors.Is(err, agentsubmit.ErrPartialSubmit) {
		// The JSON on stdout already says what landed and what did not.
		os.Exit(1)
	}
	return err
}

// runAdvisory writes an advisory or a waiver, rendering an interlock refusal
// as JSON on stdout like runSubmit does.
func runAdvisory(store *persistence.Store, opts reviewcli.Options, args *cli.Args) error {
	gopts := agentsubmit.Options{
		Options:        opts,
		GrantPolicy:    args.Review.GrantPolicy,
		GrantNamespace: args.Review.GrantNamespace,
		Garmr:          args.Review.Garmr,
		RunID:          args.Review.RunID,
		Agent:          args.Review.Agent,
	}
	if args.Command == cli.CommandReviewWaive {
		return writeRefusal(agentsubmit.Waive(store, agentsubmit.WaiveOptions{Options: gopts,
			FP: args.Review.FP, Head: args.Review.Head, Reason: args.Review.Reason}, os.Stdout))
	}
	body, err := bodyArg(args)
	if err != nil {
		return err
	}
	return writeRefusal(agentsubmit.Advise(store, agentsubmit.AdviseOptions{Options: gopts, Advisory: []byte(body)}, os.Stdout))
}

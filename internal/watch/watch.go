// Package watch keeps the pipeline running by itself. It looks for issues that ask for the agent,
// hands each one to a Handler that drives a run to the end, remembers what it has done, and tells
// the issue how it went. It knows nothing about agents or run folders: those arrive through the
// Source and Handler it is given, which is also how the tests run it without GitHub or a model.
package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// Issue is a request for work.
type Issue struct {
	Number int
	Title  string
	URL    string
	Author string
	// UpdatedAt is when the issue last changed on GitHub; adding a label changes it.
	UpdatedAt time.Time
}

// Source finds requests and reports back on them. GitHub is the first one; Slack or another
// tracker would be another, with no change to the loop.
type Source interface {
	// List returns the open issues that carry the trigger label.
	List(ctx context.Context) ([]Issue, error)
	// Trusted says whether the person who asked for the agent may do so. The issue text goes
	// straight into an agent that writes code, so only people with write access count.
	Trusted(ctx context.Context, issue Issue) (ok bool, reason string, err error)
	// Comment writes on the issue.
	Comment(ctx context.Context, issue Issue, body string) error
	// LabeledAt says when the trigger label was last added to the issue (zero if never).
	LabeledAt(ctx context.Context, issue Issue) (time.Time, error)
	// PRState returns "OPEN", "MERGED" or "CLOSED" and the server time it merged or closed.
	PRState(ctx context.Context, prURL string) (state string, closedAt time.Time, err error)
}

// Outcome is what a Handler reports after driving a run.
type Outcome struct {
	Slug string
	// CheckpointErr means the run could not be recorded before launch. No attempt ran.
	CheckpointErr error
	// Status is the run status, or "error" when the run could not be driven at all.
	Status string
	PRURL  string
	// Note is one line for the issue comment: why the run stopped.
	Note string
	// Next is what the run needs next, when it stopped short of a PR.
	Next string
	// Canceled is true when the run was interrupted by a shutdown signal rather than failing.
	Canceled bool
	// Problems are things that went wrong during the attempt without necessarily stopping it,
	// such as tools the agent was refused. They are collected across attempts for the issue.
	Problems []string
}

// Done is true when the run ended in a draft PR.
func (o Outcome) Done() bool { return o.Status == StatusPROpened }

// Statuses the watcher keeps for an issue. pr_opened is also a run status: the agent's work is
// finished and the PR waits for a person. The other two are the watcher's own, set once that
// person has merged or closed the PR; after either the issue is left alone.
const (
	StatusPROpened = "pr_opened"
	StatusPRMerged = "pr_merged"
	StatusPRClosed = "pr_closed"
)

// Handler drives one issue to the end. prev is what the watcher already knows: a non-empty Slug
// means an earlier attempt exists and should be resumed, not started again. A handler that
// launches an agent must call Store.Begin before launch and return CheckpointErr on failure.
type Handler func(ctx context.Context, issue Issue, prev Entry) Outcome

// Watcher is the loop.
type Watcher struct {
	Source      Source
	Store       *Store
	Handle      Handler
	MaxAttempts int
	// OpenedPR returns a run's recorded PR URL, or "" if not opened yet.
	OpenedPR func(slug string) (string, error)
	// PausedPath names a file; while it exists the watcher does nothing. It is the kill switch.
	PausedPath string
	Interval   time.Duration
	Log        func(format string, args ...any)
	// Cleanup, when set, removes what a run left on this machine (its worktree and local branch)
	// once its PR is merged.
	Cleanup func(ctx context.Context, slug string) error
	// Label names the trigger label in the log. It does not change what Source lists.
	Label string

	// untrusted remembers, until a restart, why an issue's labeller was not trusted and when.
	untrusted map[int]untrustedIssue
	// labelChecked caches only negative checks. A new request stays pending until trust is known.
	labelChecked map[int]time.Time
}

type untrustedIssue struct {
	reason string
	at     time.Time
}

func (w *Watcher) logf(format string, args ...any) {
	if w.Log != nil {
		w.Log(format, args...)
	}
}

// Tick looks at the issue list once and drives every issue that needs it, one at a time. Running
// them one after another is what keeps a single checkout from being used by two agents at once.
func (w *Watcher) Tick(ctx context.Context) error {
	if w.PausedPath != "" {
		if _, err := os.Stat(w.PausedPath); err == nil {
			w.logf("paused (%s exists): doing nothing", w.PausedPath)
			return nil
		}
	}
	if err := w.followPRs(ctx); err != nil {
		return err
	}
	issues, err := w.Source.List(ctx)
	if err != nil {
		return fmt.Errorf("list issues: %w", err)
	}
	sort.Slice(issues, func(i, j int) bool { return issues[i].Number < issues[j].Number })
	w.logf("%s", w.foundLine(issues))
	started := 0
	for _, issue := range issues {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ran, err := w.consider(ctx, issue)
		if err != nil {
			return err
		}
		if ran {
			started++
		}
	}
	if started == 0 {
		w.logf("no new runs started this check")
	}
	return nil
}

// foundLine says how many open issues carry the label, and which.
func (w *Watcher) foundLine(issues []Issue) string {
	label := "the trigger label"
	if w.Label != "" {
		label = fmt.Sprintf("label %q", w.Label)
	}
	if len(issues) == 0 {
		return fmt.Sprintf("found no open issues with %s", label)
	}
	nums := make([]string, len(issues))
	for i, issue := range issues {
		nums[i] = fmt.Sprintf("#%d", issue.Number)
	}
	noun := "issues"
	if len(issues) == 1 {
		noun = "issue"
	}
	return fmt.Sprintf("found %d open %s with %s: %s", len(issues), noun, label, strings.Join(nums, ", "))
}

// skipReason says why an issue the watcher already knows needs nothing now, or "" when it does.
func (w *Watcher) skipReason(entry Entry) string {
	switch {
	case entry.Status == StatusPROpened:
		return "draft PR " + entry.PRURL + " is waiting for review"
	case entry.Status == StatusPRMerged:
		return "PR " + entry.PRURL + " was merged"
	case entry.Status == StatusPRClosed:
		return "PR " + entry.PRURL + " was closed without merging; will not try again"
	case entry.Attempts >= w.MaxAttempts:
		return fmt.Sprintf("gave up after %d attempts, stopped at %s", entry.Attempts, entry.Status)
	}
	return ""
}

// relabelled returns the trigger event asking for a fresh try, or zero if none was found.
func (w *Watcher) relabelled(ctx context.Context, issue Issue, since time.Time) time.Time {
	if w.labelChecked == nil {
		w.labelChecked = map[int]time.Time{}
	}
	if last, ok := w.labelChecked[issue.Number]; ok && !issue.UpdatedAt.IsZero() && issue.UpdatedAt.Equal(last) {
		return time.Time{}
	}
	at, err := w.Source.LabeledAt(ctx, issue)
	if err != nil {
		w.logf("#%d: could not check when the label was added, will try again: %v", issue.Number, err)
		return time.Time{}
	}
	if !at.After(since) {
		w.labelChecked[issue.Number] = issue.UpdatedAt
		return time.Time{}
	}
	return at
}

// consider drives one issue if it needs it, or logs why not. It reports whether an attempt ran.
func (w *Watcher) consider(ctx context.Context, issue Issue) (bool, error) {
	entry, _ := w.Store.Get(issue.Number)
	why := w.skipReason(entry)
	if entry.Status == StatusPROpened {
		w.logf("#%d: nothing to do: %s", issue.Number, why)
		return false, nil
	}
	since := entry.LabeledAt
	if entry.PRClosedAt.After(since) {
		since = entry.PRClosedAt
	}
	if since.IsZero() {
		since = entry.UpdatedAt // legacy entries without server timestamps
	}
	// A denied relabel supersedes any earlier finished run. Check the latest event only
	// once, even when both the old run and the denial are still known.
	if u, ok := w.untrusted[issue.Number]; ok {
		why, since = "ignored: "+u.reason, u.at
	}
	if why != "" {
		at := w.relabelled(ctx, issue, since)
		if at.IsZero() {
			w.logf("#%d: nothing to do: %s", issue.Number, why)
			return false, nil
		}
		entry = Entry{LabeledAt: at}
	}
	if entry.Slug == "" {
		// A failed source fetch left no run to resume. Check the current event and its
		// actor again before fetching fresh issue content, preserving the attempt count.
		if why == "" {
			at, err := w.Source.LabeledAt(ctx, issue)
			if err != nil {
				w.logf("#%d: could not check when the label was added, will try again: %v", issue.Number, err)
				return false, nil
			}
			if at.IsZero() {
				at = issue.UpdatedAt
			}
			entry.LabeledAt = at
		}
		ok, reason, err := w.Source.Trusted(ctx, issue)
		if err != nil {
			w.logf("#%d: could not check who asked, will try again: %v", issue.Number, err)
			return false, nil
		}
		if !ok {
			if w.untrusted == nil {
				w.untrusted = map[int]untrustedIssue{}
			}
			w.untrusted[issue.Number] = untrustedIssue{reason: reason, at: entry.LabeledAt}
			w.logf("#%d: ignored: %s", issue.Number, reason)
			return false, nil
		}
		delete(w.untrusted, issue.Number)
		if why != "" {
			w.logf("#%d: the label was added again; starting over with a fresh run", issue.Number)
		}
	}

	start := fmt.Sprintf("#%d: starting (attempt %d of %d): %s", issue.Number, entry.Attempts+1, w.MaxAttempts, issue.Title)
	if entry.Slug != "" {
		start += fmt.Sprintf(" (continuing run %s from %s)", entry.Slug, entry.Status)
	}
	w.logf("%s", start)
	began := time.Now()
	out := w.Handle(ctx, issue, entry)
	if out.CheckpointErr != nil {
		return false, fmt.Errorf("#%d: could not save run %s before agent launch: %w", issue.Number, out.Slug, out.CheckpointErr)
	}
	entry.InFlight = false
	// A shutdown signal (Ctrl+C / SIGTERM) is not an agent failure: do not burn an attempt or
	// post a failure comment. Remember the slug if one was created so restart continues it.
	if !out.Done() && (out.Canceled || errors.Is(ctx.Err(), context.Canceled)) {
		w.logf("#%d: interrupted; leaving attempt count unchanged", issue.Number)
		if out.Slug != "" {
			entry.Slug = out.Slug
			entry.Status = out.Status
			entry.UpdatedAt = time.Now().UTC()
			if err := w.Store.Put(issue.Number, entry); err != nil {
				return false, fmt.Errorf("#%d: could not save state: %w", issue.Number, err)
			}
		}
		return false, nil
	}
	entry.Attempts++
	if out.Slug != "" {
		entry.Slug = out.Slug
	}
	entry.Status = out.Status
	entry.PRURL = out.PRURL
	entry.UpdatedAt = time.Now().UTC()
	for _, p := range out.Problems {
		entry.Problems = append(entry.Problems, fmt.Sprintf("attempt %d: %s", entry.Attempts, p))
	}
	// The comment for this attempt already says why it stopped, so only later comments list it.
	comment := w.commentFor(out, entry)
	if !out.Done() {
		stop := fmt.Sprintf("attempt %d: stopped at %s", entry.Attempts, out.Status)
		if out.Note != "" {
			stop += ": " + out.Note
		}
		entry.Problems = append(entry.Problems, stop)
	}
	// Saved before commenting, so a crash between the two cannot start the issue over.
	if err := w.Store.Put(issue.Number, entry); err != nil {
		return false, fmt.Errorf("#%d: could not save state: %w", issue.Number, err)
	}

	if err := w.Source.Comment(ctx, issue, comment); err != nil {
		w.logf("#%d: could not comment: %v", issue.Number, err)
	}
	w.logf("%s", w.resultLine(issue, out, entry, time.Since(began)))
	return true, nil
}

// recoverPR catches a crash between opening the PR and recording the outcome. Even an
// exhausted run may have been finished by hand, in which case no extra attempt was used.
func (w *Watcher) recoverPR(ctx context.Context, number int, entry *Entry) error {
	url, err := w.OpenedPR(entry.Slug)
	if err != nil {
		w.logf("#%d: could not check run %s for a PR: %v", number, entry.Slug, err)
		return nil
	}
	if url == "" {
		return nil
	}
	if entry.InFlight {
		entry.Attempts++
		entry.InFlight = false
	}
	entry.Status, entry.PRURL = StatusPROpened, url
	entry.UpdatedAt = time.Now().UTC()
	if err := w.Store.Put(number, *entry); err != nil {
		return fmt.Errorf("#%d: could not save recovered PR: %w", number, err)
	}
	w.logf("#%d: recovered draft PR %s from run %s", number, url, entry.Slug)
	out := Outcome{Slug: entry.Slug, Status: entry.Status, PRURL: url}
	if err := w.Source.Comment(ctx, Issue{Number: number}, w.commentFor(out, *entry)); err != nil {
		w.logf("#%d: could not comment: %v", number, err)
	}
	return nil
}

// followPRs looks at the PR of every issue whose run opened one. It goes by the store, not the
// issue list, because merging a PR that says "Closes #N" closes the issue and drops it from the list.
func (w *Watcher) followPRs(ctx context.Context) error {
	for _, number := range w.Store.Numbers() {
		entry, _ := w.Store.Get(number)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.Status == StatusPRMerged || entry.Status == StatusPRClosed {
			continue
		}
		if entry.Status != StatusPROpened && entry.Slug != "" && w.OpenedPR != nil {
			if err := w.recoverPR(ctx, number, &entry); err != nil {
				return err
			}
		}
		if entry.Status != StatusPROpened || entry.PRURL == "" {
			continue
		}
		prState, closedAt, err := w.Source.PRState(ctx, entry.PRURL)
		if err != nil {
			w.logf("#%d: could not check PR %s, will try again: %v", number, entry.PRURL, err)
			continue
		}
		if prState != "MERGED" && prState != "CLOSED" {
			continue
		}
		// Compare server events, not the local poll time. A request made after closure
		// but before this poll must still count. If the source lacks a closure time,
		// consume the current label so one added during review cannot start another PR.
		if closedAt.IsZero() {
			closedAt, err = w.Source.LabeledAt(ctx, Issue{Number: number})
			if err != nil {
				w.logf("#%d: could not check the label at PR closure, will try again: %v", number, err)
				continue
			}
		}
		entry.PRClosedAt = closedAt
		var body string
		switch prState {
		case "MERGED":
			entry.Status = StatusPRMerged
			body = fmt.Sprintf("The draft PR %s was merged.", entry.PRURL)
			if w.Cleanup != nil {
				if err := w.Cleanup(ctx, entry.Slug); err != nil {
					w.logf("#%d: PR merged, but cleanup failed: %v", number, err)
					body += fmt.Sprintf(" The run's worktree and branch could not be removed and need removing by hand: %v", err)
				} else {
					body += " The run's worktree and local branch were removed."
				}
			}
			w.logf("#%d: PR %s merged; done with this issue", number, entry.PRURL)
		case "CLOSED":
			entry.Status = StatusPRClosed
			body = fmt.Sprintf("The draft PR %s was closed without merging. Simple Factory will not try this issue again on its own; the run `%s` and its worktree are kept for reference. %s", entry.PRURL, entry.Slug, w.retryHint())
			w.logf("#%d: PR %s closed without merging; will not try again", number, entry.PRURL)
		}
		entry.UpdatedAt = time.Now().UTC()
		// Saved before commenting, so a crash between the two cannot comment twice.
		if err := w.Store.Put(number, entry); err != nil {
			return fmt.Errorf("#%d: could not save state: %w", number, err)
		}
		if err := w.Source.Comment(ctx, Issue{Number: number}, body); err != nil {
			w.logf("#%d: could not comment: %v", number, err)
		}
	}
	return nil
}

// retryHint tells a person how to ask for a fresh try.
func (w *Watcher) retryHint() string {
	label := "the trigger label"
	if w.Label != "" {
		label = "the `" + w.Label + "` label"
	}
	return "To start over with a fresh run, remove " + label + " and add it again."
}

// resultLine is the log line for a finished attempt: where the run ended and what happens next.
func (w *Watcher) resultLine(issue Issue, out Outcome, entry Entry, took time.Duration) string {
	took = took.Round(time.Second)
	if out.Done() {
		return fmt.Sprintf("#%d: done after %s: draft PR %s", issue.Number, took, out.PRURL)
	}
	next := "will try again at the next check"
	if entry.Attempts >= w.MaxAttempts {
		next = "will not try again"
	}
	line := fmt.Sprintf("#%d: stopped at %s after %s (attempt %d of %d, %s)", issue.Number, out.Status, took, entry.Attempts, w.MaxAttempts, next)
	if out.Note != "" {
		line += ": " + out.Note
	}
	return line
}

func (w *Watcher) commentFor(out Outcome, entry Entry) string {
	if out.Done() {
		body := fmt.Sprintf("Simple Factory opened a draft PR: %s\n\nRun: `%s`. A person still has to review and merge it.", out.PRURL, out.Slug)
		return body + problemList(entry.Problems)
	}
	body := fmt.Sprintf("Simple Factory run `%s` stopped at `%s` (attempt %d of %d).", out.Slug, out.Status, entry.Attempts, w.MaxAttempts)
	if out.Note != "" {
		body += "\n\n" + out.Note
	}
	if out.Next != "" {
		body += "\n\nNext step for this run: " + out.Next
	}
	if entry.Attempts < w.MaxAttempts {
		body += "\n\nIt will be tried again and continue from where it stopped."
	} else {
		body += "\n\nIt will not be tried again on its own. " + w.retryHint() + " Or continue this run by hand with `simple-factory resume " + out.Slug + "`."
	}
	return body + problemList(entry.Problems)
}

// maxProblemsShown keeps a long list of refusals from burying the comment.
const maxProblemsShown = 20

// problemList is the comment section that lists what went wrong across all attempts so far.
func problemList(problems []string) string {
	if len(problems) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nProblems along the way (\"refused\" means the agent tried a tool it is not allowed, and went on without it):\n")
	for i, p := range problems {
		if i == maxProblemsShown {
			fmt.Fprintf(&b, "- …and %d more (see `agent.log` in the run folder)\n", len(problems)-maxProblemsShown)
			break
		}
		fmt.Fprintf(&b, "- %s\n", p)
	}
	return strings.TrimRight(b.String(), "\n")
}

// Run ticks until the context ends. A failed tick is logged and tried again at the next interval,
// because a network error should not stop a watcher that is meant to run for weeks.
func (w *Watcher) Run(ctx context.Context) error {
	for {
		if err := w.Tick(ctx); err != nil && ctx.Err() == nil {
			w.logf("tick failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(w.Interval):
		}
	}
}

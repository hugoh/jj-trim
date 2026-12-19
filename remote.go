package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hugoh/jj-trim/internal/classify"
	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/hugoh/jj-trim/internal/review"
)

// remoteBookmarks classifies bookmarks that only exist on a remote, including
// those whose local deletion was never pushed, into
// merged (ancestor of trunk, trunk's own commit included) and probably
// merged. There is no stale bucket: an old unmerged branch on a server may
// well be someone else's work.
func remoteBookmarks(
	ctx context.Context, r jj.Runner, trunk string, protectedGlobs []string,
) ([]classify.Candidate, []classify.Candidate, error) {
	local, err := jj.LocalBookmarkNames(ctx, r)
	if err != nil {
		return nil, nil, fmt.Errorf("listing local bookmarks: %w", err)
	}

	// A remote branch sharing a local bookmark's name (e.g. upstream's main)
	// is not a leftover; the usual trunk names are excluded even without one.
	excluded := slices.Concat(local, []string{"main", "master", "trunk"})
	protected := compileProtectedGlobs(protectedGlobs)

	merged, err := queryRemoteBookmarks(
		ctx,
		r,
		classify.MergedRemoteBookmarks(trunk),
		excluded,
		protected,
	)
	if err != nil {
		return nil, nil, err
	}

	unmerged, err := queryRemoteBookmarks(
		ctx,
		r,
		classify.UnmergedRemoteBookmarks(trunk),
		excluded,
		protected,
	)
	if err != nil {
		return nil, nil, err
	}

	probably, err := squashMerged(ctx, r, trunk, unmerged)

	return merged, probably, err
}

// squashMerged keeps the candidates whose message appears in a trunk commit
// made after them. Older matches don't count: a branch with a recurring title
// (e.g. a dependency bot's) would otherwise match its own previous merge
// while its pull request is still open.
func squashMerged(
	ctx context.Context, r jj.Runner, trunk string, candidates []classify.Candidate,
) ([]classify.Candidate, error) {
	var merged []classify.Candidate

	for _, c := range candidates {
		later := fmt.Sprintf("::(%s) & committer_date(after:%q)",
			trunk, c.CommitTimestamp.Format(time.RFC3339))

		history, err := jj.Log(ctx, r, later, `description ++ "\n---\n"`)
		if err != nil {
			return nil, fmt.Errorf("fetching trunk history: %w", err)
		}

		if c.ProbablyMerged(history) {
			merged = append(merged, c)
		}
	}

	return merged, nil
}

func queryRemoteBookmarks(
	ctx context.Context, r jj.Runner, revset string,
	excluded []string, protected []*regexp.Regexp,
) ([]classify.Candidate, error) {
	out, err := jj.Log(ctx, r, revset, classify.Template)
	if err != nil {
		return nil, fmt.Errorf("querying remote bookmarks: %w", err)
	}

	candidates, err := classify.ParseCandidates(out)
	if err != nil {
		return nil, fmt.Errorf("parsing remote bookmarks: %w", err)
	}

	var kept []classify.Candidate

	for _, c := range candidates {
		c.LocalBookmarks = nil
		c.RemoteBookmarks = slices.DeleteFunc(c.RemoteBookmarks, func(ref classify.RemoteRef) bool {
			return slices.Contains(excluded, ref.Name) ||
				anyBookmarkProtected([]string{ref.Name}, protected)
		})

		if len(c.RemoteBookmarks) > 0 {
			kept = append(kept, c)
		}
	}

	return kept, nil
}

func remoteLegend(candidates []classify.Candidate, reason classify.Reason) []classify.LegendEntry {
	entries := bookmarkLegend(candidates, reason)
	for i, c := range candidates {
		entries[i].Bookmarks = c.RemoteIDs()
	}

	return entries
}

// remoteItems has no CascadeIDs: commits held only by a remote bookmark are
// left to jj once the ref is gone.
func remoteItems(candidates []classify.Candidate, reason classify.Reason) []review.Item {
	items := make([]review.Item, 0, len(candidates))

	for _, c := range candidates {
		items = append(items, review.Item{
			IDs:       c.RemoteIDs(),
			Candidate: c,
			Legend:    remoteLegend([]classify.Candidate{c}, reason)[0],
		})
	}

	return items
}

func remoteRevsetUnion(candidates []classify.Candidate) string {
	var b strings.Builder

	for _, c := range candidates {
		fmt.Fprintf(&b, " | %s", c.CommitID)
	}

	return b.String()
}

func remoteContext(ctx context.Context, r jj.Runner, c classify.Candidate) (string, error) {
	show, err := jj.Show(ctx, r, c.CommitID)
	if err != nil {
		return "", fmt.Errorf("showing candidate %s: %w", c.CommitID, err)
	}

	return show + "\nRemote bookmark: deleting it pushes the deletion to the remote.\n", nil
}

// bookmarkDeleter deletes a mix of local bookmark names and the name@remote
// ids of remote's candidates. Remote deletions run first so that the last
// operation, the one offered for undo, is the local delete when there is one.
func bookmarkDeleter(
	remote []classify.Candidate,
) func(context.Context, jj.Runner, []string) error {
	refs := map[string]classify.RemoteRef{}

	for _, c := range remote {
		for _, ref := range c.RemoteBookmarks {
			refs[ref.String()] = ref
		}
	}

	apply := func(ctx context.Context, r jj.Runner, ids []string) error {
		var local []string

		untracked := map[string][]string{}
		pending := map[string][]string{}
		remotes := map[string]bool{}

		for _, id := range ids {
			if ref, ok := refs[id]; ok {
				remotes[ref.Remote] = true

				if ref.Tracked {
					pending[ref.Remote] = append(pending[ref.Remote], ref.Name)
				} else {
					untracked[ref.Remote] = append(untracked[ref.Remote], ref.Name)
				}
			} else {
				local = append(local, id)
			}
		}

		for _, name := range slices.Sorted(maps.Keys(remotes)) {
			if err := jj.RemoteBookmarksDelete(
				ctx,
				r,
				name,
				untracked[name],
				pending[name],
			); err != nil {
				return fmt.Errorf("deleting bookmarks on %s: %w", name, err)
			}
		}

		return jj.BookmarkDelete(ctx, r, local)
	}

	return func(ctx context.Context, r jj.Runner, ids []string) error {
		if err := apply(ctx, r, ids); err != nil {
			return partialDeletion(ctx, r, refs, ids, err)
		}

		return nil
	}
}

// partialDeletion adds to err which of the remote ids are gone despite it, as a
// push can delete some bookmarks and reject others.
func partialDeletion(
	ctx context.Context, r jj.Runner,
	refs map[string]classify.RemoteRef, ids []string, err error,
) error {
	left, listErr := jj.RemoteBookmarkIDs(context.WithoutCancel(ctx), r)
	if listErr != nil {
		return fmt.Errorf("%w (checking what was deleted also failed: %w)", err, listErr)
	}

	done := slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		_, isRemote := refs[id]

		return !isRemote || slices.Contains(left, id)
	})
	if len(done) == 0 {
		return err
	}

	return &review.PartialError{Done: done, Err: err}
}

// restoreCommands returns the jj arguments that re-push each remote bookmark
// among deleted, since `jj op revert` doesn't change the remote.
func restoreCommands(deleted []classify.Candidate) [][]string {
	var commands [][]string

	for _, c := range deleted {
		for _, ref := range c.RemoteBookmarks {
			commands = append(commands, []string{
				"git", "push", "--remote", ref.Remote, "--named", ref.Name + "=" + c.CommitID,
			})
		}
	}

	return commands
}

func printRestoreHints(out io.Writer, deleted []classify.Candidate) {
	for _, args := range restoreCommands(deleted) {
		fprintf(out, "Restore remote bookmark with: jj %s\n", strings.Join(args, " "))
	}
}

func summarizeRemote(out io.Writer, count int) {
	if count > 0 {
		fprintf(out,
			"%d remote-only bookmark(s) look merged — run `bookmarks review` to decide.\n",
			count)
	}
}

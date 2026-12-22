// Package classify builds the revsets and parses the jj output that
// determine which bookmarks and commits are cleanup candidates. It never
// shells out itself — internal/jj owns all subprocess execution.
package classify

import (
	"fmt"
	"strings"
)

// MergedBookmarks returns the revset for bookmarks that are ancestors of
// trunk, excluding trunk's own commit (used by the `bookmarks` command).
//
// The `~ trunk` exclusion is load-bearing: jj's `::x` revset syntax
// includes x itself, so without it a bookmark sitting exactly on trunk
// (e.g. main) would be misclassified as merged and deleted under --apply.
func MergedBookmarks(trunk string) string {
	return fmt.Sprintf("bookmarks() & ::(%s) ~ (%s)", trunk, trunk)
}

// UnmergedBookmarks returns the complement of MergedBookmarks: bookmarks
// that are NOT ancestors of trunk. This is the pool the `bookmarks`
// command's heuristic lenses (ProbablyMerged, Stale) examine, since a
// squash-merged or long-abandoned bookmark never becomes a graph-ancestor
// of trunk even though it's just as safe to clean up.
//
// `~ immutable()` excludes bookmarks whose own tip commit jj won't let
// cascade-abandon touch — typically a remote-tracked branch jj protects
// as published even though its content already landed in trunk under a
// different commit (a squash-merge whose remote branch was never
// cleaned up). Without this, jj-trim offers such a bookmark for cascade
// and jj then rejects the whole cascade batch outright, taking every
// other bookmark's cleanup down with it (cascade-abandon's private-chain
// revset always includes the candidate's own commit — see
// PrivateChainRevset).
func UnmergedBookmarks(trunk string) string {
	return fmt.Sprintf("bookmarks() ~ ::(%s) ~ immutable()", trunk)
}

// AnonymousForks returns the revset for the `commits` command's candidate
// set: mutable heads that aren't pointed to by any bookmark and aren't any
// workspace's working-copy commit. Excluding only `@` would offer another
// workspace's checkout, and abandoning that leaves the workspace stale.
func AnonymousForks() string {
	return "heads(mutable()) ~ bookmarks() ~ working_copies()"
}

// AnonymousForksNoDescription intersects AnonymousForks with commits that
// have no description at all, the highest-confidence cleanup target within
// the `commits` command.
func AnonymousForksNoDescription() string {
	return fmt.Sprintf(`(%s) & description("")`, AnonymousForks())
}

// KeptHistory returns the revset for the siblings of anonymous forks that
// are reachable from a working copy or are bookmarked — i.e. content that
// survives regardless of what happens to those forks. Only siblings can be
// duplicates, and each commit returned has its whole diff hashed, so the
// rest of the history is left out: with it, cost grows with the repo. Used to detect anonymous forks whose
// full diff duplicates a sibling already here (see GitCommitDuplicates) —
// almost always the artifact of running `git commit` directly in a
// colocated repo, which leaves jj's own working-copy commit behind as an
// orphaned sibling of the new commit git created.
func KeptHistory() string {
	return fmt.Sprintf(
		"((::working_copies() | bookmarks()) ~ root()) & children(parents(%s))",
		AnonymousForks(),
	)
}

// ChangeIDRevset wraps a literal change id in jj's change_id() revset
// function rather than interpolating it bare. A bare change-id symbol is
// ambiguous — and the whole containing revset fails outright — when that
// id happens to be divergent (two or more visible commits sharing it,
// e.g. left behind by an `jj op restore`); change_id() resolves to the
// union of every commit under the id instead, so a single divergent
// candidate can't break batch construction for every other candidate in
// the same session. Call sites holding a Candidate should use
// Candidate.Revset instead, which picks out the one divergent version.
func ChangeIDRevset(id string) string {
	return fmt.Sprintf("change_id(%s)", id)
}

// DescendantsRevset returns the revset for the mutable descendants of
// c, excluding c itself — used by the review stepper to show what would be
// rebased before abandoning a candidate.
func DescendantsRevset(c Candidate) string {
	id := c.Revset()

	return fmt.Sprintf("descendants(%s) & mutable() ~ %s", id, id)
}

// KeepRevset returns the set of commits a private-chain abandon must never
// touch: ancestors of trunk, of bookmarksExpr (the caller supplies this
// rather than a hardcoded `bookmarks()` since the bookmarks-review cascade
// call site needs its own candidate's name(s) excluded from that set, or a
// bookmark trivially self-protects its own chain and cascade always
// degrades to a no-op), of every workspace's working copy, and of any
// extraRoots (e.g.
// other fork candidates' heads, so two stacks sharing a private base don't
// clobber each other when only one is marked in the same review session).
func KeepRevset(trunk, bookmarksExpr string, extraRoots ...Candidate) string {
	var b strings.Builder

	fmt.Fprintf(&b, "::(%s) | ::(%s) | ::working_copies()", trunk, bookmarksExpr)

	for _, root := range extraRoots {
		fmt.Fprintf(&b, " | ::(%s)", root.Revset())
	}

	return b.String()
}

// PrivateChainRevset returns the revset for c plus every
// ancestor of it that isn't already covered by keep (see KeepRevset) — the
// commits safe to abandon alongside c. jj's `::x` syntax includes
// x itself, so when c is already an ancestor of trunk (the
// common case for a literally-merged bookmark) this evaluates to empty:
// cascade correctly degrades to a no-op abandon with no special-casing.
func PrivateChainRevset(c Candidate, keep string) string {
	return fmt.Sprintf("::(%s) ~ (%s)", c.Revset(), keep)
}

// MergedRemoteBookmarks returns remote bookmarks that are ancestors of trunk.
// Unlike MergedBookmarks it includes trunk's own commit: trunk's bookmark is
// excluded by name instead, as are the remote counterparts of local bookmarks.
func MergedRemoteBookmarks(trunk string) string {
	return fmt.Sprintf("remote_bookmarks() & ::(%s)", trunk)
}

// UnmergedRemoteBookmarks is the complement of MergedRemoteBookmarks. It
// keeps immutable commits, which untracked remote bookmarks are by default:
// deleting the ref rewrites nothing.
func UnmergedRemoteBookmarks(trunk string) string {
	return fmt.Sprintf("remote_bookmarks() ~ ::(%s)", trunk)
}

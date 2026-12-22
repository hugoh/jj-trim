package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hugoh/jj-trim/internal/classify"
	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/stretchr/testify/require"
)

// testRepo is a real repo whose trunk is "main", with a "first" commit and a
// "second" one that main points to.
type testRepo struct {
	t   *testing.T
	dir string
}

func newTestRepo(t *testing.T) testRepo {
	t.Helper()

	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj not found on PATH")
	}

	r := testRepo{t: t, dir: t.TempDir()}
	r.jj("git", "init")
	r.jj("config", "set", "--repo", "user.email", "test@example.com")
	r.jj("config", "set", "--repo", "user.name", "Test")
	r.jj("config", "set", "--repo", `revset-aliases."trunk()"`, branchMain)
	r.commit("root()", "first")
	r.commit(`description(substring:"first")`, "second")
	r.jj("bookmark", "create", branchMain, "-r", "@-")

	return r
}

func (r testRepo) jj(args ...string) string {
	r.t.Helper()

	return mustRun(r.t, r.dir, "jj", args...)
}

func (r testRepo) id(revset, template string) string {
	r.t.Helper()

	return r.jj("--quiet", "log", "--no-graph", "-r", revset, "-T", template)
}

// commit creates a commit adding a file named message on top of parent.
func (r testRepo) commit(parent, message string) {
	r.t.Helper()

	r.jj("new", parent)
	require.NoError(r.t, os.WriteFile(filepath.Join(r.dir, message), []byte(message), 0o600))
	r.jj("commit", "-m", message)
}

func (r testRepo) runner() jj.Runner { return jj.ExecRunner{Repository: r.dir} }

// trim runs jj-trim and returns what it printed after jj's own graph.
func (r testRepo) trim(args ...string) string {
	r.t.Helper()

	var stdout, stderr bytes.Buffer

	code := Run(testVersion, append([]string{"-R", r.dir}, args...), nil, &stdout, &stderr)
	require.Equal(r.t, exitOK, code, stderr.String())

	_, legend, _ := strings.Cut(stdout.String(), "Legend:")

	return legend
}

func (r testRepo) forks() []classify.Candidate {
	r.t.Helper()

	buckets, err := classifyForks(context.Background(), r.runner(), false)
	require.NoError(r.t, err)

	return combineForks(buckets)
}

func TestBookmarksApply_LeavesConflictedBookmark(t *testing.T) {
	r := newTestRepo(t)
	r.jj("bookmark", "create", "feat", "done", "-r", `description(substring:"first")`)
	r.commit(`description(substring:"first")`, "unmerged")

	// Two concurrent moves: one side ends up in trunk, the other doesn't.
	op := r.jj("op", "log", "--no-graph", "--limit", "1", "-T", "id.short()")
	r.jj("bookmark", "set", "feat", "-r", `description(substring:"unmerged")`)
	r.commit(`description(substring:"second")`, "third")
	r.jj("bookmark", "set", branchMain, "-r", "@-")
	r.jj("--at-op", op, "bookmark", "set", "feat", "-r", `description(substring:"second")`)

	require.Contains(t, r.jj("bookmark", "list"), "feat (conflicted)")
	r.trim("bookmarks", "apply")

	left := r.jj("bookmark", "list")
	require.Contains(t, left, "feat (conflicted)")
	require.NotContains(t, left, "done")
}

func TestBookmarksApply_LeavesLocalTrunkBehind(t *testing.T) {
	for _, name := range []string{branchMain, "develop"} {
		t.Run(name, func(t *testing.T) {
			r := newTestRepo(t)
			remote := t.TempDir()
			mustRun(t, remote, "git", "init", "--bare")
			r.jj("git", "remote", "add", "origin", remote)
			r.jj("bookmark", "set", name, "-r", `description(substring:"second")`)
			r.jj("git", "push", "--remote", "origin", "--bookmark", name)
			r.jj("config", "set", "--repo", `revset-aliases."trunk()"`, name+"@origin")
			r.jj("bookmark", "delete", branchMain)
			r.jj(
				"bookmark",
				"set",
				name,
				"-r",
				`description(substring:"first")`,
				"--allow-backwards",
			)
			r.jj("bookmark", "create", "done", "-r", `description(substring:"first")`)

			r.trim("bookmarks", "apply")

			// "done", on the same commit, is still deleted.
			left, err := jj.LocalBookmarkNames(context.Background(), r.runner())
			require.NoError(t, err)
			require.Equal(t, []string{name}, left)
		})
	}
}

func TestStale_ExcludesTrackedBookmarks(t *testing.T) {
	r := newTestRepo(t)
	remote := t.TempDir()
	mustRun(t, remote, "git", "init", "--bare")
	r.jj("git", "remote", "add", "origin", remote)

	for _, name := range []string{"pushed", "ahead", "local"} {
		r.commit(branchMain, name)
		r.jj("bookmark", "create", name, "-r", "@-")
	}

	r.jj("git", "push", "--remote", "origin", "--bookmark", "pushed", "--bookmark", "ahead")
	r.commit("ahead", "more")
	r.jj("bookmark", "set", "ahead", "-r", "@-")

	legend := r.trim("bookmarks", "--stale-after", "0s", "preview")

	require.Contains(t, legend, "local (")
	require.NotContains(t, legend, "pushed")
	require.NotContains(t, legend, "ahead")
}

func TestForks_ExcludeOtherWorkspaces(t *testing.T) {
	r := newTestRepo(t)
	r.commit(branchMain, "fork")
	r.jj("new", branchMain)

	other := filepath.Join(t.TempDir(), "other")
	r.jj("workspace", "add", other, "-r", branchMain)
	require.NoError(t, os.WriteFile(filepath.Join(other, "wip"), []byte("wip"), 0o600))
	mustRun(t, other, "jj", "describe", "-m", "wip")

	forks := r.forks()
	require.Len(t, forks, 1)
	require.Equal(t, "fork\n", forks[0].Description)
}

func TestForks_DivergentVersionsAreSeparate(t *testing.T) {
	r := newTestRepo(t)
	r.commit(branchMain, "wip")

	change := r.id("@-", "change_id")
	r.jj("new", branchMain)
	op := r.jj("op", "log", "--no-graph", "--limit", "1", "-T", "id.short()")
	r.jj("describe", change, "-m", "version 1")
	r.jj("--at-op", op, "describe", change, "-m", "version 2")

	forks := r.forks()
	require.Len(t, forks, 2)

	ctx := context.Background()

	for _, c := range forks {
		require.True(t, c.Divergent)
		require.Contains(t, c.ShortChangeID(), "divergent, "+c.CommitID[:8])

		detail, err := newForkContext(commitsTrunk, forks)(ctx, r.runner(), c)
		require.NoError(t, err)
		require.Contains(t, detail, c.CommitID)
	}

	items := forkItemsForReason(
		forks[:1], classify.ReasonHasDescription, forks, commitsTrunk,
	)
	require.NoError(t, jj.Abandon(ctx, r.runner(), items[0].IDs))

	left := r.forks()
	require.Len(t, left, 1)
	require.Equal(t, forks[1].CommitID, left[0].CommitID)
	require.False(t, left[0].Divergent)

	// A candidate rewritten since it was read must not match anything.
	require.Empty(t, r.id("::"+forks[0].Revset(), "commit_id"))
}

func TestBookmarkNames_SpecialCharacters(t *testing.T) {
	r := newTestRepo(t)
	narrowSpace := "a\u202fb"
	r.jj("bookmark", "create", `"fix#1"`, `"`+narrowSpace+`"`, "-r", branchMain)

	names, err := jj.LocalBookmarkNames(context.Background(), r.runner())
	require.NoError(t, err)
	require.ElementsMatch(t, []string{branchMain, "fix#1", narrowSpace}, names)
}

func TestApply_UndoHintHasNoColorCodes(t *testing.T) {
	r := newTestRepo(t)
	r.jj("config", "set", "--repo", "ui.color", "always")
	r.jj("--color=never", "bookmark", "create", "done", "-r", `description(substring:"first")`)

	out := r.trim("bookmarks", "apply")
	require.Contains(t, out, "Undo with: jj op revert ")
	require.NotContains(t, out, "\x1b")
}

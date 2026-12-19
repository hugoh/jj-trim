package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/hugoh/jj-trim/internal/classify"
	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/stretchr/testify/require"
)

const (
	branchMain   = "main"
	branchDone   = "done"
	branchTip    = "tip"
	branchOpen   = "open"
	branchReused = "reused"

	branchSquashed = "squashed"
	remoteDone     = "done@origin"
	remoteTip      = "tip@origin"
)

func mustRun(t *testing.T, dir, name string, args ...string) string {
	t.Helper()

	//nolint:gosec // test helper, args are test-controlled fixtures
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Dir = dir

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s %v: %s", name, args, out)

	return string(out)
}

// repoWithRemoteOnlyBookmarks returns a repo and its bare remote, holding
// remote-only branches: "done" (ancestor of trunk), "tip" (on trunk's
// commit), branchSquashed (message found in a later trunk commit), "reused" (message
// found only in an older one) and "open" (unmerged), plus
// "main", which is also local.
func repoWithRemoteOnlyBookmarks(t *testing.T) (string, string) {
	t.Helper()

	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj not found on PATH")
	}

	remote := t.TempDir()
	mustRun(t, remote, "git", "init", "--bare")

	dir := t.TempDir()
	jjRun := func(args ...string) { mustRun(t, dir, "jj", args...) }
	jjRun("git", "init")
	jjRun("config", "set", "--repo", "user.email", "test@example.com")
	jjRun("config", "set", "--repo", "user.name", "Test")
	jjRun("git", "remote", "add", "origin", remote)

	// commitAt pins the commit time: it's only precise to the second, and
	// classification depends on the order.
	commitAt := func(minute int, args ...string) {
		jjRun(append(args, "--config",
			fmt.Sprintf(`debug.commit-timestamp="2026-01-01T00:%02d:00+00:00"`, minute))...)
	}

	commitAt(1, "describe", "-m", "first")
	jjRun("bookmark", "create", "done", "-r", "@")
	commitAt(2, "new", "-m", "second")
	jjRun("bookmark", "create", branchSquashed, "-r", "@")
	commitAt(3, "new", "done", "-m", "second")
	jjRun("bookmark", "create", "main", "tip", "-r", "@")
	commitAt(4, "new", "done", "-m", "first")
	jjRun("bookmark", "create", "reused", "-r", "@")
	commitAt(5, "new", "done", "-m", "unfinished")
	jjRun("bookmark", "create", "open", "-r", "@")
	jjRun("config", "set", "--repo", `revset-aliases."trunk()"`, "main")
	jjRun("git", "push", "--remote", "origin", "-b", "done", "-b", "main",
		"-b", "tip", "-b", branchSquashed, "-b", "open", "-b", "reused")
	jjRun("bookmark", "forget", "done", "tip", branchSquashed, "open", "reused")
	jjRun("new", "main")

	return dir, remote
}

func remoteIDs(candidates []classify.Candidate) []string {
	var ids []string

	for _, c := range candidates {
		ids = append(ids, c.RemoteIDs()...)
	}

	return ids
}

func remoteBranches(t *testing.T, remote string) string {
	t.Helper()

	return mustRun(t, remote, "git", "for-each-ref", "--format=%(refname:short)", "refs/heads")
}

func TestRemoteBookmarks_Classification(t *testing.T) {
	dir, _ := repoWithRemoteOnlyBookmarks(t)

	tests := []struct {
		name             string
		protected        []string
		merged, probably []string
	}{
		{
			name:     "merged and probably merged, never open, reused or main",
			merged:   []string{remoteDone, remoteTip},
			probably: []string{"squashed@origin"},
		},
		{
			name:      "protected globs",
			protected: []string{branchDone, "squash*"},
			merged:    []string{remoteTip},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			merged, probably, err := remoteBookmarks(
				context.Background(), jj.ExecRunner{Repository: dir},
				defaultTrunkRevset, tt.protected,
			)

			require.NoError(t, err)
			require.ElementsMatch(t, tt.merged, remoteIDs(merged))
			require.ElementsMatch(t, tt.probably, remoteIDs(probably))
		})
	}
}

func TestRemoteBookmarks_DeleteAndRestore(t *testing.T) {
	dir, remote := repoWithRemoteOnlyBookmarks(t)
	ctx := context.Background()
	r := jj.ExecRunner{Repository: dir}

	merged, probably, err := remoteBookmarks(ctx, r, defaultTrunkRevset, nil)
	require.NoError(t, err)

	all := slices.Concat(merged, probably)

	require.NoError(t, bookmarkDeleter(all)(ctx, r, remoteIDs(all)))
	require.ElementsMatch(
		t,
		[]string{branchMain, branchOpen, branchReused},
		lines(remoteBranches(t, remote)),
	)

	var out bytes.Buffer

	printRestoreHints(&out, all)

	hints := restoreCommands(all)
	require.Len(t, hints, 3)

	for _, args := range hints {
		mustRun(t, dir, "jj", args...)
	}

	require.ElementsMatch(
		t,
		[]string{
			branchDone,
			branchMain,
			branchOpen,
			branchReused,
			branchSquashed,
			branchTip,
		},
		lines(remoteBranches(t, remote)),
	)
	require.Contains(t, out.String(), "jj git push --remote origin --named done=")
}

func TestRemoteBookmarks_ApplyLeavesRemoteAlone(t *testing.T) {
	dir, remote := repoWithRemoteOnlyBookmarks(t)

	var stdout, stderr bytes.Buffer

	code := Run("test", []string{"-R", dir, "bookmarks", "apply"}, nil, &stdout, &stderr)

	require.Equal(t, exitOK, code, stderr.String())
	require.Contains(t, stdout.String(), remoteDone)
	require.Len(t, lines(remoteBranches(t, remote)), 6)
}

func lines(s string) []string { return strings.Fields(s) }

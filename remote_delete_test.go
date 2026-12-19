package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hugoh/jj-trim/internal/jj"
	"github.com/hugoh/jj-trim/internal/review"
	"github.com/stretchr/testify/require"
)

func TestRemoteBookmarkDeletion(t *testing.T) {
	tests := []struct {
		name         string
		hook         string
		body         string
		wantErr      bool
		wantBranches []string
		wantDone     []string
	}{
		{
			name:         "one push for all bookmarks on a remote",
			hook:         "pre-receive",
			body:         "echo push >>pushes",
			wantBranches: []string{branchMain, branchOpen, branchReused},
		},
		{
			name:    "rejected push leaves everything as it was",
			hook:    "pre-receive",
			body:    "exit 1",
			wantErr: true,
			wantBranches: []string{
				branchDone,
				branchMain,
				branchOpen,
				"reused",
				branchSquashed,
				branchTip,
			},
		},
		{
			name:         "one rejected ref leaves no pending deletion",
			hook:         "update",
			body:         `[ "$1" != refs/heads/tip ]`,
			wantErr:      true,
			wantBranches: []string{branchMain, branchOpen, branchReused, branchTip},
			wantDone:     []string{remoteDone, branchSquashed + "@origin"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, remote := repoWithRemoteOnlyBookmarks(t)
			ctx := context.Background()
			r := jj.ExecRunner{Repository: dir}

			merged, probably, err := remoteBookmarks(ctx, r, defaultTrunkRevset, nil)
			require.NoError(t, err)

			all := slices.Concat(merged, probably)
			hook := filepath.Join(remote, "hooks", tt.hook)
			//nolint:gosec // a hook has to be executable
			require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\n"+tt.body+"\n"), 0o700))

			err = bookmarkDeleter(all)(ctx, r, remoteIDs(all))

			require.Equal(t, tt.wantErr, err != nil, "error: %v", err)

			var partial *review.PartialError

			require.Equal(t, tt.wantDone != nil, errors.As(err, &partial))

			if partial != nil {
				require.ElementsMatch(t, tt.wantDone, partial.Done)
			}

			require.ElementsMatch(t, tt.wantBranches, lines(remoteBranches(t, remote)))
			require.NotContains(
				t,
				mustRun(t, dir, "jj", "bookmark", "list", "--all-remotes"),
				"(deleted)",
			)

			if !tt.wantErr {
				//nolint:gosec // path inside the test's temp dir
				pushes, err := os.ReadFile(filepath.Join(remote, "pushes"))
				require.NoError(t, err)
				require.Equal(t, []string{"push"}, lines(string(pushes)))
			}
		})
	}
}

func TestRemoteBookmarks_PendingDeletion(t *testing.T) {
	tests := []struct {
		name     string
		reject   bool
		wantLeft []string
	}{
		{
			name:     "listed and pushed",
			wantLeft: []string{branchMain, branchOpen, branchReused, branchSquashed, branchTip},
		},
		{
			name:   "rejected push keeps the deletion pending",
			reject: true,
			wantLeft: []string{
				branchDone, branchMain, branchOpen, branchReused, branchSquashed, branchTip,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, remote := repoWithRemoteOnlyBookmarks(t)
			ctx := context.Background()
			r := jj.ExecRunner{Repository: dir}

			mustRun(t, dir, "jj", "bookmark", "track", branchDone, "--remote", "origin")
			mustRun(t, dir, "jj", "bookmark", "delete", branchDone)

			merged, _, err := remoteBookmarks(ctx, r, defaultTrunkRevset, nil)
			require.NoError(t, err)
			require.ElementsMatch(t, []string{remoteDone, remoteTip}, remoteIDs(merged))

			if tt.reject {
				//nolint:gosec // a hook has to be executable
				require.NoError(t, os.WriteFile(
					filepath.Join(remote, "hooks", "pre-receive"),
					[]byte("#!/bin/sh\nexit 1\n"), 0o700,
				))
			}

			err = bookmarkDeleter(merged)(ctx, r, []string{remoteDone})

			require.Equal(t, tt.reject, err != nil, "error: %v", err)
			require.ElementsMatch(t, tt.wantLeft, lines(remoteBranches(t, remote)))
			require.Equal(t, tt.reject, strings.Contains(
				mustRun(t, dir, "jj", "bookmark", "list", "--all-remotes"), "(deleted)",
			))
		})
	}
}

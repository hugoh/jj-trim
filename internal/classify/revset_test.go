package classify_test

import (
	"testing"

	"github.com/hugoh/jj-trim/internal/classify"
	"github.com/stretchr/testify/assert"
)

const testChangeID = "abc"

// TestMergedBookmarks_ExcludesTrunkItself guards an exclusion that
// matters: jj's `::x` revset includes x
// itself, so a bookmark sitting exactly on trunk must not be classified
// merged. This test only checks the revset string is built with the
// exclusion; internal/jj's integration tests exercise it against a real
// repo (see TestLog_RealRepo_ProtectedTrunkBookmark).
func TestMergedBookmarks_ExcludesTrunkItself(t *testing.T) {
	t.Parallel()

	got := classify.MergedBookmarks("trunk()")
	assert.Equal(t, "bookmarks() & ::(trunk()) ~ (trunk())", got)
}

func TestMergedBookmarks_CustomTrunk(t *testing.T) {
	t.Parallel()

	got := classify.MergedBookmarks("main@origin")
	assert.Equal(t, "bookmarks() & ::(main@origin) ~ (main@origin)", got)
}

func TestUnmergedBookmarks(t *testing.T) {
	t.Parallel()

	got := classify.UnmergedBookmarks("trunk()")
	assert.Equal(t, "bookmarks() ~ ::(trunk()) ~ immutable()", got)
}

func TestAnonymousForks(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "heads(mutable()) ~ bookmarks() ~ working_copies()", classify.AnonymousForks())
}

func TestAnonymousForksNoDescription(t *testing.T) {
	t.Parallel()

	got := classify.AnonymousForksNoDescription()
	assert.Equal(t, `(heads(mutable()) ~ bookmarks() ~ working_copies()) & description("")`, got)
}

func TestKeptHistory(t *testing.T) {
	t.Parallel()

	assert.Equal(
		t,
		"((::working_copies() | bookmarks()) ~ root()) & "+
			"children(parents(heads(mutable()) ~ bookmarks() ~ working_copies()))",
		classify.KeptHistory(),
	)
}

func TestChangeIDRevset(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "change_id(abc)", classify.ChangeIDRevset("abc"))
}

func TestDescendantsRevset_WrapsChangeID(t *testing.T) {
	t.Parallel()

	got := classify.DescendantsRevset(classify.Candidate{ChangeID: testChangeID})
	assert.Equal(t, "descendants(change_id(abc)) & mutable() ~ change_id(abc)", got)
}

func TestKeepRevset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		trunk      string
		bookmarks  string
		extraRoots []classify.Candidate
		want       string
	}{
		{
			name:      "no extra roots",
			trunk:     "trunk()",
			bookmarks: "bookmarks()",
			want:      "::(trunk()) | ::(bookmarks()) | ::working_copies()",
		},
		{
			name:       "with extra roots",
			trunk:      "trunk()",
			bookmarks:  "bookmarks()",
			extraRoots: []classify.Candidate{{ChangeID: testChangeID}, {ChangeID: "def"}},
			want:       "::(trunk()) | ::(bookmarks()) | ::working_copies() | ::(change_id(abc)) | ::(change_id(def))",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := classify.KeepRevset(tt.trunk, tt.bookmarks, tt.extraRoots...)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPrivateChainRevset(t *testing.T) {
	t.Parallel()

	got := classify.PrivateChainRevset(
		classify.Candidate{ChangeID: testChangeID},
		"::(trunk()) | ::(bookmarks()) | ::working_copies()",
	)
	assert.Equal(
		t,
		"::(change_id(abc)) ~ (::(trunk()) | ::(bookmarks()) | ::working_copies())",
		got,
	)
}

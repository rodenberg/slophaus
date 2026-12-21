package objectreader

import (
	"errors"
	"strings"
	"testing"

	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gittest"
)

func TestParseCommit(t *testing.T) {
	cases := map[string]struct {
		content     string
		wantSubject string
		wantBody    string
		wantParents int
		wantAuthor  string
		wantTime    int64
	}{
		"a root commit": {
			content:     "tree abc\nauthor Ada Lovelace <ada@example.com> 1700000000 +0100\ncommitter Ada Lovelace <ada@example.com> 1700000001 +0100\n\nFirst\n",
			wantSubject: "First", wantParents: 0, wantAuthor: "Ada Lovelace", wantTime: 1700000000,
		},
		"a merge with a signature and a body": {
			content: "tree abc\nparent p1\nparent p2\nauthor A <a@x> 5 +0000\ncommitter C <c@x> 6 +0000\n" +
				"gpgsig -----BEGIN SSH SIGNATURE-----\n abc\n -----END SSH SIGNATURE-----\n\nMerge it\n\nBecause.\nReally.\n",
			wantSubject: "Merge it", wantBody: "Because.\nReally.", wantParents: 2, wantAuthor: "A", wantTime: 5,
		},
		"an author without an email": {
			content:     "tree abc\nauthor nobody 7 +0000\n\nx",
			wantSubject: "x", wantAuthor: "nobody 7 +0000",
		},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			commit, body := ParseCommit("h", testCase.content)
			if commit.Subject != testCase.wantSubject || body != testCase.wantBody ||
				len(commit.Parents) != testCase.wantParents || commit.Author.Name != testCase.wantAuthor || commit.AuthoredAt != testCase.wantTime {
				t.Fatalf("got %+v body %q", commit, body)
			}
		})
	}
}

func TestReaderReadsCommitsAndBlobs(t *testing.T) {
	directory := gittest.NewRepository(t)
	reader := New(gitcommand.NewRunner(directory))
	defer reader.Close()

	head := strings.TrimSpace(gittest.Run(t, directory, "rev-parse", "HEAD"))
	for range 3 {
		commit, _, err := reader.ReadCommit(head)
		if err != nil || commit.Subject != "initial commit" {
			t.Fatalf("commit = %+v, %v", commit, err)
		}
	}
	blob, err := reader.Read("HEAD:README.md")
	if err != nil || string(blob.Content) != "# test\n" {
		t.Fatalf("blob = %q, %v", blob.Content, err)
	}
	if _, err := reader.Read("HEAD:nothing"); !errors.Is(err, ErrMissing) {
		t.Fatalf("missing object error = %v", err)
	}
	if _, _, err := reader.ReadCommit(head); err != nil {
		t.Fatalf("reading after a missing object: %v", err)
	}
}

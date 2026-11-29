package gitinfo

import "testing"

func TestRemoteShortening(t *testing.T) {
	cases := map[string]string{
		"git@github.com:me/repo.git":              "github.com/me/repo",
		"https://github.com/me/repo.git":          "github.com/me/repo",
		"https://user:secret@github.com/me/repo":  "github.com/me/repo",
		"ssh://git@gitlab.com/group/sub/repo.git": "gitlab.com/group/sub/repo",
	}
	for in, want := range cases {
		if got := shortenRemote(in); got != want {
			t.Errorf("shortenRemote(%q) = %q, want %q", in, got, want)
		}
	}
}

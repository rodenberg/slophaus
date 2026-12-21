package remotes

import "testing"

func TestParseAddress(t *testing.T) {
	cases := map[string][3]string{
		"git@github.com:owner/project.git":              {"github.com", "owner", "project"},
		"https://github.com/owner/project":              {"github.com", "owner", "project"},
		"https://user:pw@gitlab.com/group/sub/proj.git": {"gitlab.com", "group/sub", "proj"},
		"ssh://git@host.example:2222/team/app.git":      {"host.example", "team", "app"},
		"/Users/x/repository.git":                       {"", "", ""},
	}
	for address, want := range cases {
		host, owner, project := ParseAddress(address)
		if host != want[0] || owner != want[1] || project != want[2] {
			t.Errorf("%s: %s %s %s", address, host, owner, project)
		}
	}
	if got := SwitchProtocol("https://github.com/owner/project.git"); got != "git@github.com:owner/project.git" {
		t.Errorf("to ssh = %s", got)
	}
	if got := SwitchProtocol("git@github.com:owner/project.git"); got != "https://github.com/owner/project.git" {
		t.Errorf("to https = %s", got)
	}
	if got := WebAddress("git@github.com:owner/project.git"); got != "https://github.com/owner/project" {
		t.Errorf("web = %s", got)
	}
}

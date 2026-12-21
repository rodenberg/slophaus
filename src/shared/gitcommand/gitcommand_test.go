package gitcommand

import "testing"

func TestReason(t *testing.T) {
	cases := map[string]struct {
		output string
		want   string
	}{
		"the first error of a failed checkout": {
			output: "Preparing worktree (checking out 'feature')\n" +
				"error: unable to create file a/very/deep/First.java: Filename too long\n" +
				"error: unable to create file a/very/deep/Second.java: Filename too long\n" +
				"fatal: Could not reset index file to revision 'HEAD'.",
			want: "unable to create file a/very/deep/First.java: Filename too long",
		},
		"the fatal message without errors": {
			output: "Preparing worktree (new branch 'feature')\nfatal: 'feature' is already checked out",
			want:   "'feature' is already checked out",
		},
		"the first line otherwise": {
			output: "\nsomething went wrong\nmore details",
			want:   "something went wrong",
		},
		"nothing when git said nothing": {
			output: "",
			want:   "",
		},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			commandError := &CommandError{Output: testCase.output}
			if got := commandError.Reason(); got != testCase.want {
				t.Errorf("Reason() = %q, want %q", got, testCase.want)
			}
		})
	}
}

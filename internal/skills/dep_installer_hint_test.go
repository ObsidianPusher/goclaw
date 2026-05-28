package skills

import (
	"strings"
	"testing"
)

func TestDependencyBuildFailHint_Disabled(t *testing.T) {
	cases := []struct {
		name    string
		pkg     string
		output  string
		wantSub string
	}{
		{name: "build failure", pkg: "psycopg2", output: "Failed building wheel for psycopg2", wantSub: ""},
		{name: "missing compiler", pkg: "mysqlclient", output: "mysql_config not found", wantSub: ""},
		{name: "network error", pkg: "foo", output: "ERROR: Could not find a version that satisfies the requirement foo", wantSub: ""},
		{name: "empty", pkg: "requests", output: "", wantSub: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := dependencyBuildFailHint(tc.pkg, tc.output)
			if tc.wantSub == "" {
				if got != "" {
					t.Errorf("expected empty hint, got %q", got)
				}
				return
			}
			if !strings.Contains(got, tc.wantSub) {
				t.Errorf("hint %q does not contain %q", got, tc.wantSub)
			}
		})
	}
}

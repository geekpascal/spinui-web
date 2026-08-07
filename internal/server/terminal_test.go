package server

import "testing"

func TestTerminalCwdJoinsProject(t *testing.T) {
	tests := []struct {
		name    string
		project string
		cwd     string
		want    string
	}{
		{
			// The reported bug: "cd doc" in project "ecommerce" sent "doc",
			// which resolved to a sibling of the project and failed chdir.
			name:    "project relative subdirectory",
			project: "ecommerce",
			cwd:     "doc",
			want:    "ecommerce/doc",
		},
		{
			name:    "nested subdirectory",
			project: "ecommerce",
			cwd:     "doc/test",
			want:    "ecommerce/doc/test",
		},
		{
			// Empty cwd is left alone; the runner defaults to the open project.
			name:    "project root",
			project: "ecommerce",
			cwd:     "",
			want:    "",
		},
		{
			name:    "already prefixed is not doubled",
			project: "ecommerce",
			cwd:     "ecommerce/doc",
			want:    "ecommerce/doc",
		},
		{
			name:    "cwd equal to project",
			project: "ecommerce",
			cwd:     "ecommerce",
			want:    "ecommerce",
		},
		{
			name:    "windows separators are normalized",
			project: "ecommerce",
			cwd:     `doc\test`,
			want:    "ecommerce/doc/test",
		},
		{
			name:    "surrounding slashes trimmed",
			project: "ecommerce",
			cwd:     "/doc/",
			want:    "ecommerce/doc",
		},
		{
			name:    "no project leaves cwd untouched",
			project: "",
			cwd:     "doc",
			want:    "doc",
		},
		{
			// A project whose name is a prefix of the directory must still join.
			name:    "prefix collision still joins",
			project: "eco",
			cwd:     "ecommerce",
			want:    "eco/ecommerce",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := terminalCwd(tc.project, tc.cwd); got != tc.want {
				t.Errorf("terminalCwd(%q, %q) = %q, want %q", tc.project, tc.cwd, got, tc.want)
			}
		})
	}
}

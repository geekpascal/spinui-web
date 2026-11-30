package tools

import "testing"

func TestValidateGitHubRepoName(t *testing.T) {
	cases := []struct {
		name    string
		wantErr bool
	}{
		{"uio", false},
		{"my-app", false},
		{"my_app", false},
		{"my.app", false},
		{"", true},
		{".hidden", true},
		{"-leading", true},
		{"bad name", true},
		{"ends.git", true},
		{".", true},
	}
	for _, tc := range cases {
		err := ValidateGitHubRepoName(tc.name)
		if tc.wantErr && err == nil {
			t.Fatalf("%q: expected error", tc.name)
		}
		if !tc.wantErr && err != nil {
			t.Fatalf("%q: unexpected error: %v", tc.name, err)
		}
	}
}

func TestNormalizeGitHubHTTPS(t *testing.T) {
	cases := map[string]string{
		"https://github.com/geekpascal/uio.git":                       "https://github.com/geekpascal/uio.git",
		"https://github.com/geekpascal/uio":                           "https://github.com/geekpascal/uio.git",
		"http://github.com/geekpascal/uio":                            "https://github.com/geekpascal/uio.git",
		"git@github.com:geekpascal/uio.git":                           "https://github.com/geekpascal/uio.git",
		"ssh://git@github.com/geekpascal/uio.git":                     "https://github.com/geekpascal/uio.git",
		"https://x-access-token:SECRET@github.com/geekpascal/uio.git": "https://github.com/geekpascal/uio.git",
		"https://gitlab.com/foo/bar":                                  "",
	}
	for in, want := range cases {
		got := normalizeGitHubHTTPS(in)
		if got != want {
			t.Fatalf("normalizeGitHubHTTPS(%q) = %q, want %q", in, got, want)
		}
	}
}

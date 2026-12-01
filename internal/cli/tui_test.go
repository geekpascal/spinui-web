package cli

import "testing"

func TestParseTUIArgs(t *testing.T) {
	cases := []struct {
		args       []string
		wantDir    string
		wantResume bool
		wantErr    bool
	}{
		{nil, ".", false, false},
		{[]string{"--resume"}, ".", true, false},
		{[]string{"-r", "/tmp/app"}, "/tmp/app", true, false},
		{[]string{"/tmp/app", "--resume"}, "/tmp/app", true, false},
		{[]string{"--bogus"}, "", false, true},
	}
	for _, tc := range cases {
		dir, resume, err := parseTUIArgs(tc.args)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseTUIArgs(%v) err=%v wantErr=%v", tc.args, err, tc.wantErr)
			continue
		}
		if err == nil && (dir != tc.wantDir || resume != tc.wantResume) {
			t.Errorf("parseTUIArgs(%v) = (%q, %v), want (%q, %v)", tc.args, dir, resume, tc.wantDir, tc.wantResume)
		}
	}
}

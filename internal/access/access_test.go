package access

import "testing"

func TestCan(t *testing.T) {
	for _, tc := range []struct {
		role    Role
		private bool
		p       Permission
		want    bool
	}{
		{None, false, ContentRead, true},
		{None, true, ContentRead, false},
		{None, false, ContentWrite, false},
		{"bogus", true, ContentRead, false},
		{Reader, true, ContentRead, true},
		{Reader, false, ContentWrite, false},
		{Writer, true, ContentWrite, true},
		{Writer, false, SecretsRead, false},
		{Maintainer, true, SecretsRead, true},
		{Maintainer, true, Settings, false},
		{Maintainer, true, Members, false},
		{Admin, true, Delete, true},
	} {
		if got := Can(tc.role, tc.private, tc.p); got != tc.want {
			t.Errorf("Can(%q, private=%v, %s) = %v", tc.role, tc.private, tc.p, got)
		}
	}
	for i := 1; i < len(Roles); i++ {
		for _, p := range grants[Roles[i-1]] {
			if !Can(Roles[i], true, p) {
				t.Errorf("%s lacks %s, which the weaker %s has", Roles[i], p, Roles[i-1])
			}
		}
	}
}

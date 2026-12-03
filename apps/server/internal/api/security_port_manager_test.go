package api

import "testing"

func TestPortManagerMode(t *testing.T) {
	for _, test := range []struct {
		raw, mode string
		manage    bool
	}{
		{"", "admin", true},
		{"operator", "operator", true},
		{"viewer", "read-only", false},
		{"read-only", "read-only", false},
	} {
		t.Run(test.raw, func(t *testing.T) {
			t.Setenv("NOCODE_PORT_MANAGER_MODE", test.raw)
			if got := portManagerMode(); got != test.mode || portManagerCanManage() != test.manage {
				t.Fatalf("mode=%q manage=%v", got, portManagerCanManage())
			}
			if portManagerCanManageRoutes() != (test.mode == "admin") {
				t.Fatalf("route capability mismatch for mode %q", test.mode)
			}
		})
	}
}

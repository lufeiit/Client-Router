package route

import (
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

// TestChainMatchesGroup locks in the three-mode behaviour of "close the
// connections of the group whose node was just switched":
//
//   - split mode: only the switched group is affected;
//   - simple / global mode: the single group covers all proxied traffic, but
//     direct connections must survive;
//   - nested groups: any level matches.
func TestChainMatchesGroup(t *testing.T) {
	cases := []struct {
		desc  string
		chain C.Chain
		group string
		want  bool
	}{
		{"split mode matches the switched group", C.Chain{"HK 02", "Telegram"}, "Telegram", true},
		{"split mode leaves other groups alone", C.Chain{"HK 02", "Telegram"}, "Netflix", false},
		{"simple mode matches its only group", C.Chain{"HK 02", "PROXY"}, "PROXY", true},
		{"global mode matches the built-in GLOBAL group", C.Chain{"HK 02", "GLOBAL"}, "GLOBAL", true},
		{"nested group matches the inner level", C.Chain{"HK 02", "Default", "GLOBAL"}, "Default", true},
		{"nested group matches the outer level", C.Chain{"HK 02", "Default", "GLOBAL"}, "GLOBAL", true},
		{"direct chain matches nothing", C.Chain{"DIRECT"}, "GLOBAL", false},
		{"group currently selecting DIRECT still matches", C.Chain{"DIRECT", "Apple"}, "Apple", true},
		{"node name alone is not a group", C.Chain{"HK 02"}, "HK 02", false},
		{"empty chain matches nothing", C.Chain{}, "GLOBAL", false},
		{"empty group name matches nothing", C.Chain{"HK 02", "GLOBAL"}, "", false},
	}
	for _, tc := range cases {
		if got := chainMatchesGroup(tc.chain, tc.group); got != tc.want {
			t.Errorf("%s: chainMatchesGroup(%v, %q) = %v, want %v", tc.desc, tc.chain, tc.group, got, tc.want)
		}
	}
}

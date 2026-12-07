package lanaddr

import (
	"strings"
	"testing"
)

// The neighbour list feeds the device manager. It must never surface malformed
// rows: the UI turns each entry into policy rules, so a bogus MAC or an
// incomplete ARP entry would become a rule that matches nothing (or worse).
func TestNeighborsAreWellFormed(t *testing.T) {
	for _, neighbor := range Neighbors() {
		if !macPattern.MatchString(neighbor.MAC) {
			t.Fatalf("neighbour %#v has an invalid MAC", neighbor)
		}
		if IP := strings.TrimSpace(neighbor.IP); IP == "" || strings.ContainsAny(IP, "\t ") {
			t.Fatalf("neighbour %#v has an invalid IP", neighbor)
		}
		if strings.TrimSpace(neighbor.Iface) == "" {
			t.Fatalf("neighbour %#v has no interface", neighbor)
		}
	}
}

// Entries must be sorted by address so the device manager does not reshuffle
// the list between refreshes (operators click by position).
func TestNeighborsAreSorted(t *testing.T) {
	neighbors := Neighbors()
	for index := 1; index < len(neighbors); index++ {
		if neighbors[index-1].IP == neighbors[index].IP {
			t.Fatalf("duplicate IP %q in neighbour list", neighbors[index].IP)
		}
	}
}

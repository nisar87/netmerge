package engine

import "testing"

func TestAllNamesOfASiteStayTogether(t *testing.T) {
	for _, c := range [][2]string{
		{"www.hbl.com", "secure.hbl.com"}, {"x.com", "api.x.com"}, {"www.bbc.com", "static.bbc.com"},
		{"www.ubl.com.pk", "netbanking.ubl.com.pk"}, {"news.bbc.co.uk", "www.bbc.co.uk"},
	} {
		if siteOf(c[0]) != siteOf(c[1]) {
			t.Errorf("%s (%s) and %s (%s) are one site", c[0], siteOf(c[0]), c[1], siteOf(c[1]))
		}
	}
	if siteOf("a.example.co.uk") == siteOf("b.other.co.uk") {
		t.Error("two sites under co.uk are not one site")
	}
	if siteOf("www.hbl.com") != "hbl.com" || siteOf("online.bank.com.pk") != "bank.com.pk" {
		t.Error(siteOf("www.hbl.com"), siteOf("online.bank.com.pk"))
	}
}

func TestALineComingBackMovesOnlyItsOwnSites(t *testing.T) {
	two, three := []string{"LINK1", "LINK2"}, []string{"LINK1", "LINK2", "LINK3"}
	moved, n := 0, 2000
	for i := 0; i < n; i++ {
		k := uint64(i)*0x9e3779b97f4a7c15 + 1
		a, b := rendezvous(k, two)[0], rendezvous(k, three)[0]
		if a != b {
			if b != "LINK3" {
				t.Fatalf("site %d moved from %s to %s: only moves to the new line are expected", i, a, b)
			}
			moved++
		}
	}
	// about a third of the sites go to the new line, the rest stay where they were
	if moved < n/4 || moved > n*5/12 {
		t.Fatalf("%d of %d sites moved", moved, n)
	}
}

func TestWeightedAliasesShareSitesByWeight(t *testing.T) {
	members := []string{"LINK1", "LINK1#2", "LINK1#3", "LINK2"}
	c := map[string]int{}
	for i := 0; i < 4000; i++ {
		first := rendezvous(uint64(i)*0x9e3779b97f4a7c15+7, members)[0]
		if first != "LINK2" {
			first = "LINK1"
		}
		c[first]++
	}
	if c["LINK1"] < 2700 || c["LINK1"] > 3300 {
		t.Fatalf("weight 3 against 1 gave %v", c)
	}
}

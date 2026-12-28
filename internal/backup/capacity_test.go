package backup

import "testing"

func TestTenGiBSiteOnFiveGiBFree(t *testing.T) {
	const GiB = 1 << 30
	c := Capacity{SourceFree: 5 * GiB, SourceReserve: GiB, DestinationFree: 20 * GiB, DestinationReserve: 2 * GiB, Estimate: 12 * GiB}
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	c.SourceTemporary = 10 * GiB
	if c.Check() == nil {
		t.Fatal("remote staging accepted")
	}
	c.SourceTemporary = 0
	c.DestinationFree = 13 * GiB
	if c.Check() == nil {
		t.Fatal("no room for reserve")
	}
}

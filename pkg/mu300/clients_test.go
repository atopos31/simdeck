package mu300_test

import (
	"testing"

	"github.com/atopos31/simdeck/pkg/mu300"
)

func TestParseLANClientSources(t *testing.T) {
	leases := mu300.ParseDHCPLeases(`1700003600 00:00:5e:00:53:02 192.168.77.218 iPhone 01:00:00:5e:00:53:02
1700001800 00:00:5e:00:53:01 192.168.77.200 mu300-usb-host 01:00:00:5e:00:53:01
`)
	if len(leases) != 2 || leases[0].Hostname != "iPhone" || leases[1].IP != "192.168.77.200" {
		t.Fatalf("unexpected leases: %+v", leases)
	}

	neighs := mu300.ParseIPNeigh(`192.168.77.200 lladdr 00:00:5e:00:53:01 REACHABLE
192.168.77.218 lladdr 00:00:5e:00:53:02 STALE
fe80::200:5eff:fe00:5302 lladdr 00:00:5e:00:53:02 STALE
`)
	if len(neighs) != 2 || neighs[0].State != "REACHABLE" {
		t.Fatalf("unexpected neighs: %+v", neighs)
	}

	macs := mu300.ParseBrctlShowmacs(`port no	mac addr		is local?	ageing timer
  1	00:00:5e:00:53:00	yes		   0.00
  1	00:00:5e:00:53:01	no		   0.00
  2	00:00:5e:00:53:02	no		   3.99
`, map[int]string{1: "usb0", 2: "wlan0"})
	if len(macs) != 2 {
		t.Fatalf("expected 2 non-local macs, got %+v", macs)
	}

	stations := mu300.ParseIWStationDump(`Station 00:00:5e:00:53:02 (on wlan0)
	current time:	1700000000000 ms
	signal:  	-48 dBm
`)
	sig, ok := stations["00:00:5e:00:53:02"]
	if !ok || sig == nil || *sig != -48 {
		t.Fatalf("unexpected stations: %+v", stations)
	}
}

package zfs

import (
	"errors"
	"reflect"
	"testing"
)

const healthy = `  pool: tank
 state: ONLINE
  scan: scrub repaired 0B in 05:12:33 with 0 errors on Sun Dec 14 05:36:34 2025
config:

	NAME          STATE     READ WRITE CKSUM
	tank          ONLINE       0     0     0
	  mirror-0    ONLINE       0     0     0
	    /dev/sda1 ONLINE       0     0     0
	    /dev/sdb1 ONLINE       0     0     0

errors: No known data errors
`

const scrubbing = `  pool: tank
 state: ONLINE
  scan: scrub in progress since Sun Dec 14 00:24:01 2025
	1.20T / 8.00T scanned at 400M/s, 300G / 8.00T issued at 100M/s
	0B repaired, 14.71% done, 21:05:00 to go
config:

	NAME          STATE     READ WRITE CKSUM
	tank          ONLINE       0     0     0
	  mirror-0    ONLINE       0     0     0
	    /dev/sda1 ONLINE       0     0     0
	    /dev/sdb1 ONLINE       0     0     0

errors: No known data errors
`

const degraded = `  pool: tank
 state: DEGRADED
status: One or more devices could not be opened.  Sufficient replicas exist for
	the pool to continue functioning in a degraded state.
  scan: resilver in progress since Mon Dec 15 08:00:00 2025
	500G / 8.00T scanned, 100G / 8.00T issued
	100G resilvered, 1.20% done, 20:00:00 to go
config:

	NAME            STATE     READ WRITE CKSUM
	tank            DEGRADED     0     0     0
	  mirror-0      DEGRADED     0     0     0
	    /dev/sda1   ONLINE       0     0     0
	    /dev/sdb1   UNAVAIL      0     0     0  cannot open
	    /dev/sdc1   ONLINE       0     0     0  (resilvering)

errors: No known data errors
`

func TestParseStatus(t *testing.T) {
	for _, c := range []struct {
		name, out string
		want      map[string]string
	}{
		{"healthy pool", healthy, map[string]string{"sda": "", "sdb": ""}},
		{"scrub in progress", scrubbing, map[string]string{"sda": Scrub, "sdb": Scrub}},
		{"degraded with a resilver that names its drive", degraded, map[string]string{"sda": "", "sdb": Fault, "sdc": Resilver}},
		{"no output", "", map[string]string{}},
		{"no pools", "no pools available\n", map[string]string{}},
	} {
		if got := ParseStatus(c.out); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestResilverWithoutAMarkTakesEveryMember(t *testing.T) {
	out := `  pool: p
  scan: resilver in progress since x
config:

	NAME        STATE     READ WRITE CKSUM
	p           ONLINE       0     0     0
	  /dev/sda  ONLINE       0     0     0
	  /dev/sdb  ONLINE       0     0     0
`
	if got := ParseStatus(out); got["sda"] != Resilver || got["sdb"] != Resilver {
		t.Errorf("%v", got)
	}
}

func TestTwoPoolsAndNVMe(t *testing.T) {
	out := healthy + "\n" + `  pool: fast
 state: ONLINE
  scan: scrub in progress since x
config:

	NAME               STATE     READ WRITE CKSUM
	fast               ONLINE       0     0     0
	  /dev/nvme0n1p1   ONLINE       0     0     0
	  /dev/sdd1        ONLINE       0     0     0
`
	got := ParseStatus(out)
	if got["sdd"] != Scrub || got["sda"] != "" || len(got) != 3 {
		t.Errorf("each pool counts for its own members and NVMe is left out: %v", got)
	}
}

func TestStatusWithoutZFS(t *testing.T) {
	run := func(string, ...string) ([]byte, error) { return nil, errors.New("not found") }
	if got := Status(run); len(got) != 0 {
		t.Errorf("%v", got)
	}
	var args []string
	Status(func(n string, a ...string) ([]byte, error) {
		args = append([]string{n}, a...)
		return []byte(healthy), nil
	})
	if !reflect.DeepEqual(args, []string{"zpool", "status", "-L", "-P"}) {
		t.Errorf("the call: %v", args)
	}
}

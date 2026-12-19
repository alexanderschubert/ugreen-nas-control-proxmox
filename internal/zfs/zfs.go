// Package zfs reads what the pools say about their member drives, for the LEDs of the bays: a scrub or a resilver that runs, a member that
// is faulted. Only `zpool status` is read; nothing is written.
package zfs

import (
	"regexp"
	"strings"
)

// Runner runs a program and gives its output; os/exec in production, a fake in tests.
type Runner func(name string, args ...string) ([]byte, error)

// Drive states, as the LEDs know them.
const (
	Scrub    = "scrub"
	Resilver = "resilver"
	Fault    = "fault"
)

var (
	poolRe   = regexp.MustCompile(`^\s*pool:\s+(\S+)`)
	scanRe   = regexp.MustCompile(`^\s*scan:\s+(.*)`)
	memberRe = regexp.MustCompile(`^\s+(/dev/\S+)\s+(\S+)(?:\s+\d+\s+\d+\s+\d+)?(.*)$`)
	// sdb1 and sdb belong to the drive sdb; NVMe drives have no bay and are left out.
	diskRe = regexp.MustCompile(`^/dev/(sd[a-z]+)\d*$`)
)

// Status runs `zpool status -L -P` (real device names, full paths) and returns the state of every SATA drive that is a pool member, by
// device name without /dev and without a partition number ("sda"). A machine without ZFS, or a failing call, gives an empty map.
func Status(run Runner) map[string]string {
	out, err := run("zpool", "status", "-L", "-P")
	if err != nil {
		return map[string]string{}
	}
	return ParseStatus(string(out))
}

type member struct {
	dev, state  string
	resilvering bool
}

// ParseStatus reads the output of `zpool status -L -P`.
func ParseStatus(out string) map[string]string {
	res := map[string]string{}
	var scan string
	var members []member
	flush := func() {
		resilver, scrub := strings.Contains(scan, "resilver in progress"), strings.Contains(scan, "scrub in progress")
		// A resilver names the drive it fills (resilvering); without that mark every member of the pool takes part.
		marked := false
		for _, m := range members {
			marked = marked || m.resilvering
		}
		for _, m := range members {
			state := ""
			switch strings.ToUpper(m.state) {
			case "FAULTED", "UNAVAIL", "OFFLINE", "REMOVED":
				state = Fault
			case "DEGRADED":
				// a leaf drive that is degraded has too many errors
				state = Fault
			default:
				switch {
				case resilver && (m.resilvering || !marked):
					state = Resilver
				case scrub:
					state = Scrub
				}
			}
			// A faulted drive stays faulted if it is also a member twice (a spare); the worst state wins.
			if rank(state) > rank(res[m.dev]) {
				res[m.dev] = state
			}
			if _, ok := res[m.dev]; !ok {
				res[m.dev] = state
			}
		}
		scan, members = "", nil
	}
	inConfig := false
	for _, line := range strings.Split(out, "\n") {
		switch {
		case poolRe.MatchString(line):
			flush()
			inConfig = false
		case scanRe.MatchString(line):
			scan = scanRe.FindStringSubmatch(line)[1]
		case strings.HasPrefix(strings.TrimSpace(line), "config:"):
			inConfig = true
		case strings.HasPrefix(strings.TrimSpace(line), "errors:"):
			inConfig = false
		case inConfig:
			if m := memberRe.FindStringSubmatch(line); m != nil {
				if d := diskRe.FindStringSubmatch(m[1]); d != nil {
					members = append(members, member{dev: d[1], state: m[2], resilvering: strings.Contains(m[3], "(resilvering)")})
				}
			}
		}
	}
	flush()
	return res
}

func rank(s string) int {
	switch s {
	case Fault:
		return 3
	case Resilver:
		return 2
	case Scrub:
		return 1
	}
	return 0
}

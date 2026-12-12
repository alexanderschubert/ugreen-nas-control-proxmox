package update

import (
	"strconv"
	"strings"
)

// Channel is where the service takes its updates from.
type Channel string

const (
	Stable Channel = "stable" // the releases pbs-vX.Y.Z and pve-vX.Y.Z
	Next   Channel = "next"   // the rolling prerelease built from the branch next
)

// ChannelOf says which channel a version belongs to: X.Y.Z+next.N is the test channel, a plain X.Y.Z is stable and everything else
// (a local build such as 1.1.0~dev3 or "dev") is neither.
func ChannelOf(version string) Channel {
	switch {
	case strings.Contains(version, "+next."):
		return Next
	case plain(version):
		return Stable
	}
	return ""
}

func plain(v string) bool {
	_, rest, ok := base(v)
	return ok && rest == ""
}

// base splits X.Y.Z from what follows it.
func base(v string) ([3]int, string, bool) {
	var n [3]int
	i := 0
	for k := 0; k < 3; k++ {
		j := i
		for j < len(v) && v[j] >= '0' && v[j] <= '9' {
			j++
		}
		if j == i {
			return n, "", false
		}
		n[k], _ = strconv.Atoi(v[i:j])
		i = j
		if k < 2 {
			if i >= len(v) || v[i] != '.' {
				return n, "", false
			}
			i++
		}
	}
	return n, v[i:], true
}

// Compare orders two versions like Debian does for the shapes the project uses: X.Y.Z, X.Y.Z+next.N (after X.Y.Z, before the next X.Y.Z)
// and X.Y.Z~anything (before X.Y.Z). It returns -1, 0 or 1; versions it cannot read are equal.
func Compare(a, b string) int {
	na, ra, oka := base(a)
	nb, rb, okb := base(b)
	if !oka || !okb {
		return 0
	}
	for i := 0; i < 3; i++ {
		if na[i] != nb[i] {
			if na[i] < nb[i] {
				return -1
			}
			return 1
		}
	}
	rank := func(r string) (int, int) {
		switch {
		case strings.HasPrefix(r, "~"):
			return -1, 0
		case strings.HasPrefix(r, "+next."):
			n, _ := strconv.Atoi(strings.TrimPrefix(r, "+next."))
			return 1, n
		}
		return 0, 0
	}
	ka, ma := rank(ra)
	kb, mb := rank(rb)
	switch {
	case ka != kb:
		if ka < kb {
			return -1
		}
		return 1
	case ma != mb:
		if ma < mb {
			return -1
		}
		return 1
	}
	return 0
}

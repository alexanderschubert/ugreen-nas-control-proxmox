package update

import "testing"

func TestChannelOf(t *testing.T) {
	for v, want := range map[string]Channel{"1.0.0": Stable, "10.2.13": Stable, "1.1.0+next.7": Next, "1.1.0~dev3": "", "dev": "", "": "", "1.0": ""} {
		if got := ChannelOf(v); got != want {
			t.Errorf("ChannelOf(%q) = %q, want %q", v, got, want)
		}
	}
}

func TestCompare(t *testing.T) {
	order := []string{"1.0.0~dev1", "1.0.0", "1.0.0+next.2", "1.0.0+next.10", "1.0.1", "1.1.0~dev3", "1.1.0", "2.0.0"}
	for i := range order {
		for j := range order {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := Compare(order[i], order[j]); got != want {
				t.Errorf("Compare(%q, %q) = %d, want %d", order[i], order[j], got, want)
			}
		}
	}
	if Compare("dev", "1.0.0") != 0 {
		t.Error("an unreadable version is equal to everything")
	}
}

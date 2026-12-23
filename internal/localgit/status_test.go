package localgit

import "testing"

func TestParseAheadBehind(t *testing.T) {
	cases := []struct {
		in            string
		ahead, behind int
		wantErr       bool
	}{
		{"2\t5\n", 2, 5, false},
		{"0 0", 0, 0, false},
		{" 12   3 ", 12, 3, false},
		{"", 0, 0, true},
		{"1", 0, 0, true},
		{"1 2 3", 0, 0, true},
		{"x y", 0, 0, true},
	}
	for _, c := range cases {
		a, b, err := ParseAheadBehind(c.in)
		if (err != nil) != c.wantErr {
			t.Errorf("ParseAheadBehind(%q) err=%v wantErr=%v", c.in, err, c.wantErr)
			continue
		}
		if err == nil && (a != c.ahead || b != c.behind) {
			t.Errorf("ParseAheadBehind(%q) = %d,%d want %d,%d", c.in, a, b, c.ahead, c.behind)
		}
	}
}

func TestCountPorcelain(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"\n\n", 0},
		{" M file.go\n", 1},
		{"M  staged.go\n?? untracked.txt\n", 2},
		{"R  old.go -> new.go\n D deleted.go\n", 2},
		{"?? dir/a b with spaces.txt\n", 1},
		{" M a.go\n\n M b.go\n", 2},
	}
	for _, c := range cases {
		if got := CountPorcelain(c.in); got != c.want {
			t.Errorf("CountPorcelain(%q) = %d want %d", c.in, got, c.want)
		}
	}
}

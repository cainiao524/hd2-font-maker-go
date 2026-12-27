package inventory

import "testing"

func TestWeightCoordinate(t *testing.T) {
	for _, c := range []struct {
		name              string
		initial, selected float32
		target            int
		mixed             bool
		want              float32
	}{
		{"starts at Thin, body", 100, 100, 500, false, 500},
		{"starts at Thin, title", 100, 100, 700, false, 700},
		{"starts at Regular", 400, 400, 700, false, 700},
		{"user's regular is 300", 100, 300, 700, false, 600},
		{"offset in a family", 400, 450, 500, true, 550},
		{"past the axis", 100, 100, 950, false, 900},
	} {
		if got := WeightCoordinate(100, c.initial, 900, c.selected, c.target, c.mixed); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

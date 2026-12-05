package coverage

import (
	"slices"
	"testing"
)

func TestTraditionalUsesBig5CommonHanzi(t *testing.T) {
	tc := ForLanguage("tc")
	if n := len(tc); n < 5401 || n > 6000 {
		t.Fatalf("tc set has %d characters, want Big5 symbols plus 5401 level-1 hanzi", n)
	}
	for _, cp := range []rune{'一', '的', '國', '龜', '，'} {
		if _, found := slices.BinarySearch(tc, cp); !found {
			t.Fatalf("tc set lacks %c", cp)
		}
	}
	// 乂 (U+4E42) is Big5 level 2 (C940), not common.
	if _, found := slices.BinarySearch(tc, '乂'); found {
		t.Fatal("tc set includes a level-2 hanzi")
	}
	if len(Set("big5")) <= len(tc) {
		t.Fatal("the full Big5 set is not larger than the common set")
	}
}

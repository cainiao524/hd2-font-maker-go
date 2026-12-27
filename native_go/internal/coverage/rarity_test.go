package coverage

import "testing"

func TestRarityKeepsEverydayTextOfEveryLanguage(t *testing.T) {
	for want, chars := range []string{"的動动気かキ한정합터АяéA。〇々", "鳌鳏", "囧㑇㕮𬭊乢"} {
		for _, cp := range chars {
			if got := Rarity(cp); got != want {
				t.Errorf("%c is %d, want %d", cp, got, want)
			}
		}
	}
}

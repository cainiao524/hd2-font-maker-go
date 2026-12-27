package pipeline

import "testing"

func TestFullSheetLeavesOutRareHanziBeforeHangul(t *testing.T) {
	const gameOwn = '㕮' // rare, but in the game's own Chinese text
	var optional []uint32
	for _, cp := range "㑇㕮动鳌𬭊정합" {
		optional = append(optional, uint32(cp))
	}
	commonFirst(optional, []uint32{gameOwn})
	var got []rune
	for _, cp := range optional {
		got = append(got, rune(cp))
	}
	if want := "㕮动정합鳌㑇𬭊"; string(got) != want {
		t.Errorf("order = %s, want %s", string(got), want)
	}
}

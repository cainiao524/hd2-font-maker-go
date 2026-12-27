package fontlang

import (
	"encoding/binary"
	"slices"
	"testing"

	"hd2font/native/internal/coverage"
)

func meta(value string) []byte {
	b := make([]byte, 28)
	binary.BigEndian.PutUint32(b[12:], 1)
	copy(b[16:], "dlng")
	binary.BigEndian.PutUint32(b[20:], 28)
	binary.BigEndian.PutUint32(b[24:], uint32(len(value)))
	return append(b, value...)
}

func name(languages ...uint16) []byte {
	b := make([]byte, 6+12*len(languages))
	binary.BigEndian.PutUint16(b[2:], uint16(len(languages)))
	for i, language := range languages {
		r := b[6+12*i:]
		binary.BigEndian.PutUint16(r, 3)
		binary.BigEndian.PutUint16(r[4:], language)
		binary.BigEndian.PutUint16(r[6:], 1)
	}
	return b
}

func os2(bits ...int) []byte {
	b := make([]byte, 96)
	binary.BigEndian.PutUint16(b, 4)
	var pages uint32
	for _, bit := range bits {
		pages |= 1 << bit
	}
	binary.BigEndian.PutUint32(b[78:], pages)
	return b
}

func TestDescribe(t *testing.T) {
	latin := []rune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz")
	all := slices.Concat(coverage.Everyday(), latin)
	hangul := slices.Concat(coverage.Hangul(), latin)
	type tables = map[string][]byte
	for _, c := range []struct {
		name   string
		tables tables
		chars  []rune
		want   string
	}{
		{"design language", tables{"meta": meta("Bopo, Hant"), "name": name(0x404, 0x804), "OS/2": os2(17, 18)}, all, "tc"},
		{"family name", tables{"name": name(0x409, 0x804), "OS/2": os2(17, 18)}, all, "sc"},
		{"code page", tables{"name": name(0x409), "OS/2": os2(17)}, all, "jp"},
		{"both Korean code pages", tables{"OS/2": os2(19, 21)}, all, "ko"},
		{"characters", nil, hangul, "ko"},
		{"a clue it cannot serve", tables{"name": name(0x411)}, hangul, "ko"},
		{"nothing says", tables{"name": name(0x409), "OS/2": os2(17, 18, 19, 20)}, all, ""},
		{"Latin only", tables{"OS/2": os2()}, latin, "latin"},
		{"broken tables", tables{"meta": meta("Hant")[:20], "name": {0}, "OS/2": {0, 4}}, latin, "latin"},
		{"symbols", nil, []rune("★"), ""},
	} {
		has := map[rune]bool{}
		for _, cp := range c.chars {
			has[cp] = true
		}
		if got := Describe(c.tables, func(cp rune) bool { return has[cp] }); got.MadeFor != c.want {
			t.Errorf("%s: %+v, want %q", c.name, got, c.want)
		}
	}
}

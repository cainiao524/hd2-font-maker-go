// Package coverage lists the character sets used to complete the Simplified
// Chinese UI atlas. The lists are standard repertoires, not game fonts, so
// nothing from the installation is redistributed.
package coverage

import (
	"encoding/binary"
	"sort"
	"unicode/utf8"

	_ "embed"

	"golang.org/x/text/encoding/simplifiedchinese"
)

//go:embed tongyong.bin
var tongyongRaw []byte

// Tongyong is the 通用规范汉字表 (2013), indexes 1 through 8105, taken from
// Unicode 17.0.0 Unihan field kTGH. The code points are sorted.
func Tongyong() []rune { return append([]rune(nil), tongyong...) }

// GB2312Hanzi is the 6,763 GB2312-80 hanzi. GB2312Symbols is the non-hanzi
// repertoire in that standard (punctuation, kana, greek, cyrillic, and so on).
func GB2312Hanzi() []rune   { return append([]rune(nil), gbHan...) }
func GB2312Symbols() []rune { return append([]rune(nil), gbSym...) }

// GeneralAndGB2312 is 通用规范汉字表 ∪ GB2312 hanzi ∪ GB2312 symbols.
func GeneralAndGB2312() []rune { return append([]rune(nil), generalUnion...) }

// GB2312 is GB2312 hanzi plus its symbols.
func GB2312() []rune { return append([]rune(nil), gbAll...) }

func Set(name string) []rune {
	if name == "gb2312" {
		return GB2312()
	}
	return GeneralAndGB2312()
}

var (
	tongyong     []rune
	gbHan        []rune
	gbSym        []rune
	gbAll        []rune
	generalUnion []rune
)

func init() {
	if len(tongyongRaw)%4 != 0 {
		panic("tongyong.bin is not a list of code points")
	}
	tongyong = make([]rune, 0, len(tongyongRaw)/4)
	for i := 0; i < len(tongyongRaw); i += 4 {
		cp := rune(binary.LittleEndian.Uint32(tongyongRaw[i:]))
		if !utf8.ValidRune(cp) {
			panic("tongyong.bin has a noncharacter")
		}
		tongyong = append(tongyong, cp)
	}
	dec := simplifiedchinese.GBK.NewDecoder()
	for row := 0xA1; row <= 0xF7; row++ {
		if row >= 0xAA && row <= 0xAF {
			continue // GB2312 leaves these rows empty
		}
		for cell := 0xA1; cell <= 0xFE; cell++ {
			out, err := dec.Bytes([]byte{byte(row), byte(cell)})
			if err != nil || len(out) == 0 {
				continue
			}
			r, size := utf8.DecodeRune(out)
			if r == utf8.RuneError || size != len(out) {
				continue
			}
			if row >= 0xB0 {
				gbHan = append(gbHan, r)
			} else {
				gbSym = append(gbSym, r)
			}
		}
	}
	sort.Slice(gbHan, func(i, j int) bool { return gbHan[i] < gbHan[j] })
	sort.Slice(gbSym, func(i, j int) bool { return gbSym[i] < gbSym[j] })
	gbAll = union(gbHan, gbSym)
	generalUnion = union(tongyong, gbAll)
}

func union(a, b []rune) []rune {
	out := make([]rune, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case j >= len(b) || (i < len(a) && a[i] < b[j]):
			out = append(out, a[i])
			i++
		case i >= len(a) || b[j] < a[i]:
			out = append(out, b[j])
			j++
		default:
			out = append(out, a[i])
			i++
			j++
		}
	}
	return out
}

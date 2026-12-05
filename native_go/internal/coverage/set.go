// Package coverage lists the character sets used to complete the Simplified
// Chinese UI atlas. The lists are standard repertoires, not game fonts, so
// nothing from the installation is redistributed.
package coverage

import (
	"encoding/binary"
	"sort"
	"unicode/utf8"

	_ "embed"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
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
	switch name {
	case "gb2312":
		return GB2312()
	case "tc", "big5":
		return append([]rune(nil), big5Set...)
	case "jp", "jis":
		return append([]rune(nil), jisSet...)
	case "ko", "ks":
		return append([]rune(nil), ksSet...)
	case "sc", "":
		return GeneralAndGB2312()
	default:
		return GeneralAndGB2312()
	}
}

// ForLanguage is the completion repertoire for one CJK atlas.
// Traditional uses Big5 symbols plus its level-1 common hanzi (A140-C67E):
// all 13,000 Big5 hanzi do not fit one game texture. Japanese uses JIS X 0208.
// Korean uses KS X 1001.
func ForLanguage(group string) []rune {
	if group == "tc" {
		return append([]rune(nil), big5Common...)
	}
	return Set(group)
}

// Big5Common is Big5 symbols and level-1 hanzi, the Traditional atlas set.
func Big5Common() []rune { return append([]rune(nil), big5Common...) }

var (
	tongyong     []rune
	gbHan        []rune
	gbSym        []rune
	gbAll        []rune
	generalUnion []rune
	big5Set      []rune
	big5Common   []rune
	jisSet       []rune
	ksSet        []rune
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
	big5Set = decodeRepertoire(traditionalchinese.Big5, big5Bytes())
	big5Common = decodeRepertoire(traditionalchinese.Big5, big5CommonBytes())
	jisSet = decodeRepertoire(japanese.EUCJP, eucPairs(0xA1, 0xFE))
	ksSet = decodeRepertoire(korean.EUCKR, eucPairs(0xA1, 0xFE))
}

func eucPairs(lo, hi int) [][]byte {
	var out [][]byte
	for a := lo; a <= hi; a++ {
		for b := lo; b <= hi; b++ {
			out = append(out, []byte{byte(a), byte(b)})
		}
	}
	return out
}

func big5Bytes() [][]byte {
	var out [][]byte
	for lead := 0x81; lead <= 0xFE; lead++ {
		for _, span := range [][2]int{{0x40, 0x7E}, {0xA1, 0xFE}} {
			for trail := span[0]; trail <= span[1]; trail++ {
				out = append(out, []byte{byte(lead), byte(trail)})
			}
		}
	}
	return out
}

// big5CommonBytes is A140-A3FE (symbols) and A440-C67E (level-1 hanzi).
func big5CommonBytes() [][]byte {
	var out [][]byte
	for _, seq := range big5Bytes() {
		code := int(seq[0])<<8 | int(seq[1])
		if code >= 0xA140 && code <= 0xC67E {
			out = append(out, seq)
		}
	}
	return out
}

func decodeRepertoire(enc encoding.Encoding, seqs [][]byte) []rune {
	dec := enc.NewDecoder()
	seen := map[rune]bool{}
	var out []rune
	for _, seq := range seqs {
		text, err := dec.Bytes(seq)
		if err != nil || len(text) == 0 {
			continue
		}
		r, size := utf8.DecodeRune(text)
		if r == utf8.RuneError || size != len(text) || r == 0xFFFD {
			continue
		}
		if seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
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

// Package fontlang tells which interface language a font was made for from
// what is inside it. File names are never looked at: they are often changed.
package fontlang

import (
	"encoding/binary"
	"slices"
	"strings"

	"hd2font/native/internal/coverage"
)

// Support is the languages (sc, tc, jp, ko, ru, latin) a font can serve.
type Support struct {
	// MadeFor is the language the font is designed for, latin for a font with
	// no CJK characters, or empty when nothing says so.
	MadeFor string
	// Covers are the languages whose everyday characters it has.
	Covers []string
}

// Describe reads a face's tables; has reports the characters it draws.
func Describe(tables map[string][]byte, has func(rune) bool) Support {
	var s Support
	for _, set := range sets {
		n := 0
		for _, cp := range set.chars {
			if has(cp) {
				n++
			}
		}
		if n*100 >= len(set.chars)*set.percent {
			s.Covers = append(s.Covers, set.language)
		}
	}
	cjk := slices.DeleteFunc(slices.Clone(s.Covers), func(l string) bool { return l == "ru" || l == "latin" })
	// Each clue counts only where it names one language, and the most explicit
	// one goes first. One the font has too few characters for is not believed.
	for _, clue := range [][]string{designLanguages(tables["meta"]), nameLanguages(tables["name"]), codePages(tables["OS/2"]), cjk} {
		slices.Sort(clue)
		if clue = slices.Compact(clue); len(clue) == 1 && slices.Contains(cjk, clue[0]) {
			s.MadeFor = clue[0]
			return s
		}
	}
	if len(cjk) == 0 && len(s.Covers) > 0 {
		s.MadeFor = "latin"
	}
	return s
}

var sets = func() []struct {
	language string
	percent  int
	chars    []rune
} {
	letters := []rune("АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯабвгдеёжзийклмнопрстуфхцчшщъыьэюя")
	var latin []rune
	for cp := 'A'; cp <= 'Z'; cp++ {
		latin = append(latin, cp, cp+'a'-'A')
	}
	var big5 []rune
	for _, cp := range coverage.Big5Common() {
		if cp >= 0x4E00 {
			big5 = append(big5, cp)
		}
	}
	return []struct {
		language string
		percent  int
		chars    []rune
	}{
		{"sc", 95, coverage.GB2312CommonHanzi()},
		{"tc", 95, big5},
		{"jp", 95, append(coverage.Kana(), coverage.JISCommonKanji()...)},
		{"ko", 95, coverage.Hangul()},
		{"ru", 100, letters},
		{"latin", 100, latin},
	}
}()

// designLanguages reads the dlng entry of a meta table: the scripts or
// languages the font is primarily for, such as "Hant" or "zh-Hans".
func designLanguages(meta []byte) []string {
	var out []string
	for i := 16; i+12 <= len(meta); i += 12 {
		if i >= 16+12*int(binary.BigEndian.Uint32(meta[12:])) {
			break
		}
		start, size := uint64(binary.BigEndian.Uint32(meta[i+4:])), uint64(binary.BigEndian.Uint32(meta[i+8:]))
		if string(meta[i:i+4]) != "dlng" || start+size > uint64(len(meta)) {
			continue
		}
		for _, tag := range strings.FieldsFunc(string(meta[start:start+size]), func(r rune) bool { return r == ',' || r == ' ' || r == '-' }) {
			switch strings.ToLower(tag) {
			case "hans":
				out = append(out, "sc")
			case "hant", "bopo":
				out = append(out, "tc")
			case "jpan", "hrkt", "hira", "kana", "ja":
				out = append(out, "jp")
			case "kore", "hang", "ko":
				out = append(out, "ko")
			}
		}
	}
	return out
}

// nameLanguages are the languages the family name is also written in.
func nameLanguages(name []byte) []string {
	var out []string
	if len(name) < 6 {
		return nil
	}
	for i := 6; i+12 <= len(name) && i < 6+12*int(binary.BigEndian.Uint16(name[2:])); i += 12 {
		platform, id := binary.BigEndian.Uint16(name[i:]), binary.BigEndian.Uint16(name[i+6:])
		if platform != 3 || id != 1 && id != 16 {
			continue
		}
		switch binary.BigEndian.Uint16(name[i+4:]) {
		case 0x0804, 0x1004:
			out = append(out, "sc")
		case 0x0404, 0x0C04, 0x1404:
			out = append(out, "tc")
		case 0x0411:
			out = append(out, "jp")
		case 0x0412:
			out = append(out, "ko")
		}
	}
	return out
}

// codePages are the CJK code pages OS/2 claims.
func codePages(os2 []byte) []string {
	if len(os2) < 82 || binary.BigEndian.Uint16(os2) < 1 {
		return nil
	}
	var out []string
	pages := binary.BigEndian.Uint32(os2[78:])
	for bit, language := range map[int]string{17: "jp", 18: "sc", 19: "ko", 20: "tc", 21: "ko"} {
		if pages>>bit&1 == 1 {
			out = append(out, language)
		}
	}
	return out
}

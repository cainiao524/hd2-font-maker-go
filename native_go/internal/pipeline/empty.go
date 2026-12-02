package pipeline

import (
	"encoding/binary"
	"fmt"
	"sort"
	"sync"
	"unicode"

	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

// stripEmptyGlyphs removes cmap entries whose glyph has no outline, for both
// TrueType (glyf) and CFF/CFF2. The engine can then fall through to the next
// font instead of drawing a blank. Space, other whitespace, and zero-width
// characters stay mapped: an empty outline is legitimate for those.
func stripEmptyGlyphs(data []byte) ([]byte, []rune, error) {
	font, err := sfntio.Parse(data, 0)
	if err != nil {
		return nil, nil, err
	}
	empty := emptyGlyphIDs(font)
	if len(empty) == 0 {
		return data, nil, nil
	}
	face, err := inventory.InspectFace(data)
	if err != nil {
		return nil, nil, err
	}
	mapping := make(map[rune]uint16, len(face.Cmap))
	var removed []rune
	for cp, gid := range face.Cmap {
		if empty[gid] && !legitimatelyEmpty(cp) {
			removed = append(removed, cp)
			continue
		}
		mapping[cp] = gid
	}
	if len(removed) == 0 || len(mapping) == 0 {
		return data, nil, nil
	}
	sort.Slice(removed, func(i, j int) bool { return removed[i] < removed[j] })
	font.Tables["cmap"] = sfntio.UnicodeCmap(mapping)
	out, err := font.Bytes()
	if err != nil {
		return nil, nil, err
	}
	return out, removed, nil
}

// withoutRunes copies set without the removed codepoints. The set may be
// shared by several replacements, so it is never changed in place.
func withoutRunes(set map[rune]struct{}, removed []rune) map[rune]struct{} {
	out := make(map[rune]struct{}, len(set))
	for cp := range set {
		out[cp] = struct{}{}
	}
	for _, cp := range removed {
		delete(out, cp)
	}
	return out
}

// legitimatelyEmpty reports codepoints whose outline is allowed to be blank:
// spaces, the rest of Unicode White_Space, and zero-width characters.
func legitimatelyEmpty(cp rune) bool {
	if unicode.Is(unicode.White_Space, cp) || unicode.IsSpace(cp) {
		return true
	}
	switch cp {
	case 0x200B, 0x200C, 0x200D, 0x2060, 0xFEFF, 0x180E:
		return true
	default:
		return false
	}
}

// faceDraws reports whether this face can draw cp. A blank non-whitespace
// glyph does not count, so atlas source selection will not claim it.
func faceDraws(face *inventory.Face, cp rune) bool {
	if face == nil {
		return false
	}
	if _, ok := face.Chars[cp]; !ok {
		return false
	}
	if legitimatelyEmpty(cp) {
		return true
	}
	gid, ok := face.Cmap[cp]
	if !ok {
		return true
	}
	return !emptyIDs(face)[gid]
}

var emptyCache sync.Map

func emptyIDs(face *inventory.Face) map[uint16]bool {
	if face == nil || len(face.Data) == 0 {
		return nil
	}
	if v, ok := emptyCache.Load(face.Digest); ok {
		return v.(map[uint16]bool)
	}
	font, err := sfntio.Parse(face.Data, 0)
	ids := map[uint16]bool{}
	if err == nil {
		if found := emptyGlyphIDs(font); found != nil {
			ids = found
		}
	}
	emptyCache.Store(face.Digest, ids)
	return ids
}

func emptyGlyphIDs(font *sfntio.Font) map[uint16]bool {
	if font == nil {
		return nil
	}
	if len(font.Tables["glyf"]) > 0 && len(font.Tables["loca"]) >= 4 {
		return glyfEmptyIDs(font)
	}
	if cff := font.Tables["CFF2"]; len(cff) > 0 {
		return cffEmptyIDs(cff, true)
	}
	if cff := font.Tables["CFF "]; len(cff) > 0 {
		return cffEmptyIDs(cff, false)
	}
	return nil
}

func glyfEmptyIDs(font *sfntio.Font) map[uint16]bool {
	loca, glyf, head := font.Tables["loca"], font.Tables["glyf"], font.Tables["head"]
	if len(loca) < 4 || len(glyf) == 0 || len(head) < 52 {
		return nil
	}
	wide := binary.BigEndian.Uint16(head[50:]) == 1
	var count int
	if wide {
		count = len(loca)/4 - 1
	} else {
		count = len(loca)/2 - 1
	}
	if count <= 0 {
		return nil
	}
	at := func(i int) int {
		if wide {
			return int(binary.BigEndian.Uint32(loca[4*i:]))
		}
		return int(binary.BigEndian.Uint16(loca[2*i:])) * 2
	}
	out := map[uint16]bool{}
	for i := 0; i < count; i++ {
		start, end := at(i), at(i+1)
		if end < start || end > len(glyf) {
			out[uint16(i)] = true
			continue
		}
		if end-start < 10 {
			out[uint16(i)] = true
			continue
		}
		contours := int16(binary.BigEndian.Uint16(glyf[start:]))
		if contours == 0 {
			out[uint16(i)] = true
		}
	}
	return out
}

func (s *buildState) noteEmpty(name string, removed []rune) {
	if len(removed) == 0 {
		return
	}
	s.report.EmptyGlyphs = append(s.report.EmptyGlyphs, fmt.Sprintf("%s:%d", name, len(removed)))
}

// cffEmptyIDs marks glyph IDs whose CharString draws nothing. A parse that
// cannot see whether a subroutine or a CID-keyed local subr draws treats that
// glyph as present, so a real outline is never stripped by mistake.
func cffEmptyIDs(table []byte, cff2 bool) map[uint16]bool {
	glyphs, gsubrs, lsubrs, cid := readCFFCharstrings(table, cff2)
	if glyphs == nil {
		return nil
	}
	out := map[uint16]bool{}
	for i, cs := range glyphs {
		if cffCharstringDraws(cs, gsubrs, lsubrs, cid, 0) {
			continue
		}
		out[uint16(i)] = true
	}
	return out
}

func readCFFCharstrings(table []byte, cff2 bool) (glyphs, gsubrs, lsubrs [][]byte, cid bool) {
	if cff2 {
		if len(table) < 5 || table[0] != 2 {
			return nil, nil, nil, false
		}
		hdr := int(table[2])
		topLen := int(binary.BigEndian.Uint16(table[3:]))
		if hdr < 5 || hdr+topLen > len(table) {
			return nil, nil, nil, false
		}
		top, err := readCFFDict(table[hdr : hdr+topLen])
		if err != nil {
			return nil, nil, nil, false
		}
		gsubrs, _, err = readCFFIndex(table, hdr+topLen)
		if err != nil {
			return nil, nil, nil, false
		}
		glyphs, lsubrs, cid = cffGlyphs(table, top)
		return glyphs, gsubrs, lsubrs, cid
	}
	if len(table) < 4 || table[0] != 1 || int(table[2]) > len(table) {
		return nil, nil, nil, false
	}
	_, at, err := readCFFIndex(table, int(table[2]))
	if err != nil {
		return nil, nil, nil, false
	}
	tops, at, err := readCFFIndex(table, at)
	if err != nil || len(tops) != 1 {
		return nil, nil, nil, false
	}
	_, at, err = readCFFIndex(table, at)
	if err != nil {
		return nil, nil, nil, false
	}
	gsubrs, _, err = readCFFIndex(table, at)
	if err != nil {
		return nil, nil, nil, false
	}
	top, err := readCFFDict(tops[0])
	if err != nil {
		return nil, nil, nil, false
	}
	glyphs, lsubrs, cid = cffGlyphs(table, top)
	return glyphs, gsubrs, lsubrs, cid
}

func cffGlyphs(table []byte, top []cffOp) ([][]byte, [][]byte, bool) {
	cid := cffDictOp(top, 0x0c24) != nil || cffDictOp(top, 0x0c25) != nil
	cs := cffDictOp(top, 17)
	if cs == nil || len(cs.args) != 1 {
		return nil, nil, cid
	}
	glyphs, _, err := readCFFIndex(table, int(cs.args[0]))
	if err != nil {
		return nil, nil, cid
	}
	priv := cffDictOp(top, 18)
	if priv == nil || len(priv.args) != 2 {
		return glyphs, nil, cid
	}
	size, offset := int(priv.args[0]), int(priv.args[1])
	if offset < 0 || size < 0 || offset > len(table) || size > len(table)-offset {
		return glyphs, nil, cid
	}
	entries, err := readCFFDict(table[offset : offset+size])
	if err != nil {
		return glyphs, nil, cid
	}
	sub := cffDictOp(entries, 19)
	if sub == nil || len(sub.args) != 1 {
		return glyphs, nil, cid
	}
	local, _, err := readCFFIndex(table, offset+int(sub.args[0]))
	if err != nil {
		return glyphs, nil, cid
	}
	return glyphs, local, cid
}

type cffOp struct {
	op   uint16
	args []float64
}

func cffDictOp(entries []cffOp, op uint16) *cffOp {
	for i := range entries {
		if entries[i].op == op {
			return &entries[i]
		}
	}
	return nil
}

func readCFFDict(data []byte) ([]cffOp, error) {
	var entries []cffOp
	var args []float64
	for at := 0; at < len(data); {
		b := data[at]
		at++
		if b <= 21 {
			op := uint16(b)
			if b == 12 {
				if at >= len(data) {
					return nil, fmt.Errorf("truncated CFF operator")
				}
				op = 0x0c00 | uint16(data[at])
				at++
			}
			entries = append(entries, cffOp{op, args})
			args = nil
			continue
		}
		value, next, err := cffDictNumber(data, at-1)
		if err != nil {
			return nil, err
		}
		args = append(args, value)
		at = next
	}
	if len(args) != 0 {
		return nil, fmt.Errorf("unterminated CFF dict")
	}
	return entries, nil
}

func cffDictNumber(data []byte, at int) (float64, int, error) {
	if at >= len(data) {
		return 0, 0, fmt.Errorf("truncated CFF number")
	}
	b := data[at]
	at++
	switch {
	case b >= 32 && b <= 246:
		return float64(int(b) - 139), at, nil
	case b >= 247 && b <= 250:
		if at >= len(data) {
			return 0, 0, fmt.Errorf("truncated CFF number")
		}
		return float64((int(b)-247)*256 + int(data[at]) + 108), at + 1, nil
	case b >= 251 && b <= 254:
		if at >= len(data) {
			return 0, 0, fmt.Errorf("truncated CFF number")
		}
		return float64(-(int(b)-251)*256 - int(data[at]) - 108), at + 1, nil
	case b == 28:
		if at+2 > len(data) {
			return 0, 0, fmt.Errorf("truncated CFF number")
		}
		return float64(int16(binary.BigEndian.Uint16(data[at:]))), at + 2, nil
	case b == 29:
		if at+4 > len(data) {
			return 0, 0, fmt.Errorf("truncated CFF number")
		}
		return float64(int32(binary.BigEndian.Uint32(data[at:]))), at + 4, nil
	case b == 30:
		for at < len(data) {
			n := data[at]
			at++
			if n>>4 == 0xf || n&0xf == 0xf {
				break
			}
		}
		return 0, at, nil
	default:
		return 0, 0, fmt.Errorf("unsupported CFF dict byte %d", b)
	}
}

func readCFFIndex(data []byte, at int) ([][]byte, int, error) {
	if at < 0 || at > len(data)-2 {
		return nil, 0, fmt.Errorf("truncated CFF index")
	}
	n := int(binary.BigEndian.Uint16(data[at:]))
	if n == 0 {
		return nil, at + 2, nil
	}
	if at+3 > len(data) {
		return nil, 0, fmt.Errorf("truncated CFF index")
	}
	size := int(data[at+2])
	if size < 1 || size > 4 {
		return nil, 0, fmt.Errorf("invalid CFF index")
	}
	base := at + 3 + (n+1)*size
	if base > len(data) {
		return nil, 0, fmt.Errorf("truncated CFF index")
	}
	objects := make([][]byte, 0, n)
	previous := uint64(1)
	for i := 0; i <= n; i++ {
		var offset uint64
		for _, b := range data[at+3+i*size : at+3+(i+1)*size] {
			offset = offset<<8 | uint64(b)
		}
		if offset < previous || offset-1 > uint64(len(data)-base) || i == 0 && offset != 1 {
			return nil, 0, fmt.Errorf("invalid CFF index")
		}
		if i > 0 {
			objects = append(objects, data[base+int(previous)-1:base+int(offset)-1])
		}
		previous = offset
	}
	return objects, base + int(previous) - 1, nil
}

func cffCharstringDraws(data []byte, gsubrs, lsubrs [][]byte, cid bool, depth int) bool {
	if depth > 8 {
		return true
	}
	var stack []int
	stems := 0
	for i := 0; i < len(data); {
		b := data[i]
		i++
		if b >= 32 || b == 28 || b == 255 {
			value, next, ok := cffCharNumber(data, i-1)
			if !ok {
				return true
			}
			stack = append(stack, value)
			i = next
			continue
		}
		if b == 12 {
			if i >= len(data) {
				return true
			}
			esc := data[i]
			i++
			switch esc {
			case 34, 35, 36, 37:
				return true
			default:
				stack = stack[:0]
			}
			continue
		}
		switch b {
		case 1, 3, 18, 23:
			stems += len(stack) / 2
			stack = stack[:0]
		case 19, 20:
			n := 0
			if stems > 0 {
				n = (stems + 7) / 8
			}
			if i+n > len(data) {
				return true
			}
			i += n
			stack = stack[:0]
		case 10, 29:
			if len(stack) == 0 {
				return true
			}
			idx := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if b == 10 && cid {
				return true
			}
			subs := lsubrs
			if b == 29 {
				subs = gsubrs
			}
			at := idx + cffSubrBias(len(subs))
			if at < 0 || at >= len(subs) {
				return true
			}
			if cffCharstringDraws(subs[at], gsubrs, lsubrs, cid, depth+1) {
				return true
			}
		case 11:
			return false
		case 14:
			if len(stack) >= 4 {
				return true
			}
			return false
		case 4, 5, 6, 7, 8, 21, 22, 24, 25, 26, 27, 30, 31:
			return true
		case 15, 16:
			return true
		default:
			stack = stack[:0]
		}
	}
	return false
}

func cffSubrBias(n int) int {
	switch {
	case n < 1240:
		return 107
	case n < 33900:
		return 1131
	default:
		return 32768
	}
}

func cffCharNumber(data []byte, at int) (int, int, bool) {
	if at >= len(data) {
		return 0, 0, false
	}
	b := data[at]
	at++
	switch {
	case b >= 32 && b <= 246:
		return int(b) - 139, at, true
	case b >= 247 && b <= 250:
		if at >= len(data) {
			return 0, 0, false
		}
		return (int(b)-247)*256 + int(data[at]) + 108, at + 1, true
	case b >= 251 && b <= 254:
		if at >= len(data) {
			return 0, 0, false
		}
		return -((int(b) - 251) * 256) - int(data[at]) - 108, at + 1, true
	case b == 28:
		if at+2 > len(data) {
			return 0, 0, false
		}
		return int(int16(binary.BigEndian.Uint16(data[at:]))), at + 2, true
	case b == 255:
		if at+4 > len(data) {
			return 0, 0, false
		}
		return int(int32(binary.BigEndian.Uint32(data[at:])) / 65536), at + 4, true
	default:
		return 0, 0, false
	}
}

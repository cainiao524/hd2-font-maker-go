package atlas

import (
	"encoding/binary"
	"image"
	"math"
	"slices"
)

// OriginalWidth is the shipping sheet width for a known font archive.
// Generation still reads the texture header; these are the sizes the game ships.
func OriginalWidth(archive string) (int, bool) {
	switch archive {
	case "41c8eff8188e4862":
		return 1024, true // Latin, also 256 tall
	case "0de4b81e19a79aa8":
		return 512, true // Cyrillic
	case "09caa46bc556e38f", "c0b7644cc5c4aaa8", "f7b9c03fff72ffd3", "9212d7034dc5d55a":
		return 2048, true
	default:
		return 0, false
	}
}

// TextureSize reads the DDS width and height stored in an atlas header.
func TextureSize(payload []byte) (width, height int, ok bool) {
	if len(payload) < TextureHeaderSize || string(payload[192:196]) != "DDS " {
		return 0, 0, false
	}
	height = int(binary.LittleEndian.Uint32(payload[204:]))
	width = int(binary.LittleEndian.Uint32(payload[208:]))
	return width, height, width > 1 && height > 1
}

// AppendGlyphTable keeps every original glyph record, in its original order,
// and appends new keys. The header's em size, line height, baseline, pixel
// range and default '?' glyph stay as shipped. Only the glyph count, the
// kerning offset and 1/height change. Original kerning bytes are copied.
func AppendGlyphTable(original []byte, width, height int, glyphs map[rune]Glyph, extra []uint32) ([]byte, error) {
	keys, err := GlyphKeys(original)
	if err != nil {
		return nil, err
	}
	if _, err = mipByteCount(width, height); err != nil {
		return nil, err
	}
	have := make(map[uint32]bool, len(keys))
	for _, cp := range keys {
		have[cp] = true
	}
	var added []uint32
	for _, cp := range extra {
		if !have[cp] {
			have[cp] = true
			added = append(added, cp)
		}
	}
	slices.Sort(added)
	count := len(keys) + len(added)
	kerns := binary.LittleEndian.Uint32(original[76:])
	kernAt := GlyphHeaderSize + 32*len(keys)
	if int(kernAt)+int(kerns)*12 > len(original) {
		return nil, errShortTable
	}
	kern := append([]byte(nil), original[kernAt:kernAt+int(kerns)*12]...)
	out := make([]byte, GlyphHeaderSize+32*count+len(kern))
	copy(out, original[:GlyphHeaderSize])
	putFloat(out, 20, 1/float64(width))
	putFloat(out, 24, 1/float64(height))
	binary.LittleEndian.PutUint32(out[68:], uint32(count))
	binary.LittleEndian.PutUint32(out[72:], GlyphHeaderSize)
	binary.LittleEndian.PutUint32(out[76:], kerns)
	binary.LittleEndian.PutUint32(out[80:], uint32(GlyphHeaderSize+32*count))
	metricAt := GlyphHeaderSize + 4*len(keys)
	copy(out[GlyphHeaderSize:], original[GlyphHeaderSize:metricAt])
	copy(out[GlyphHeaderSize+4*count:], original[metricAt:kernAt])
	for i, cp := range added {
		binary.LittleEndian.PutUint32(out[GlyphHeaderSize+4*(len(keys)+i):], cp)
		m := [7]float64{}
		if cp <= math.MaxInt32 {
			if g, ok := glyphs[rune(cp)]; ok {
				m, err = Metrics(g)
				if err != nil {
					return nil, err
				}
			}
		}
		putMetrics(out, GlyphHeaderSize+4*count+28*(len(keys)+i), m)
	}
	copy(out[GlyphHeaderSize+32*count:], kern)
	return out, nil
}

var errShortTable = errString("glyph table kerning section is truncated")

type errString string

func (e errString) Error() string { return string(e) }

// AppendImage places the new strip under the original level-0 image. The
// original rows stay byte-identical. The strip must use the same width.
func AppendImage(original *image.NRGBA, strip *image.NRGBA) (*image.NRGBA, error) {
	if original == nil || strip == nil {
		return nil, errString("missing atlas image")
	}
	ow, oh := original.Bounds().Dx(), original.Bounds().Dy()
	sw, sh := strip.Bounds().Dx(), strip.Bounds().Dy()
	if ow != sw || ow < 1 || sh < 1 {
		return nil, errString("appended strip width does not match the original atlas")
	}
	out := image.NewNRGBA(image.Rect(0, 0, ow, oh+sh))
	for y := 0; y < oh; y++ {
		copy(out.Pix[y*out.Stride:], original.Pix[y*original.Stride:y*original.Stride+4*ow])
	}
	for y := 0; y < sh; y++ {
		copy(out.Pix[(oh+y)*out.Stride:], strip.Pix[y*strip.Stride:y*strip.Stride+4*sw])
	}
	return out, nil
}

// AppendMips builds a mip chain for a taller image while keeping every original
// mip level as a byte-identical prefix of the corresponding new level.
func AppendMips(original []byte, origW, origH int, combined *image.NRGBA) ([]byte, error) {
	if err := validateImage(combined); err != nil {
		return nil, err
	}
	cw, ch := combined.Bounds().Dx(), combined.Bounds().Dy()
	if cw != origW || ch < origH {
		return nil, errString("combined atlas does not extend the original")
	}
	want, err := mipByteCount(origW, origH)
	if err != nil {
		return nil, err
	}
	if len(original) < want {
		return nil, errString("original mip chain is shorter than its header")
	}
	out := make([]byte, 0, want+cw*ch*4)
	level0 := combined.Pix
	for y := 0; y < ch; y++ {
		out = append(out, level0[y*combined.Stride:y*combined.Stride+4*cw]...)
	}
	origLevels := splitMips(original[:want], origW, origH)
	level := 1
	for {
		nw, nh := levelSize(origW, ch, level)
		ow, oh := levelSize(origW, origH, level)
		var buf []byte
		if level < len(origLevels) && ow == nw && len(origLevels[level]) == ow*oh*4 && oh <= nh {
			buf = make([]byte, nw*nh*4)
			copy(buf, origLevels[level])
			if nh > oh {
				lower := resizeBox(out[:cw*ch*4], cw, ch, nw, nh)
				copy(buf[oh*nw*4:], lower[oh*nw*4:])
			}
		} else {
			buf = resizeBox(out[:cw*ch*4], cw, ch, nw, nh)
		}
		out = append(out, buf...)
		if nw == 1 && nh == 1 {
			break
		}
		level++
	}
	return out, nil
}

func splitMips(chain []byte, w, h int) [][]byte {
	var levels [][]byte
	for {
		n := w * h * 4
		levels = append(levels, chain[:n])
		chain = chain[n:]
		if w == 1 && h == 1 {
			return levels
		}
		w, h = max(1, w/2), max(1, h/2)
	}
}

func levelSize(w, h, level int) (int, int) {
	for i := 0; i < level; i++ {
		w, h = max(1, w/2), max(1, h/2)
	}
	return w, h
}

// ShiftY moves atlas bounds down by rows so appended glyphs sit below the
// original sheet. Plane bounds and advance are unchanged.
func ShiftY(glyphs map[rune]Glyph, rows int) {
	for cp, g := range glyphs {
		if g.AtlasBounds == nil {
			continue
		}
		b := *g.AtlasBounds
		b.Top += float64(rows)
		b.Bottom += float64(rows)
		g.AtlasBounds = &b
		glyphs[cp] = g
	}
}

// InkFraction is the share of texels in boxes whose MTSDF median is past the
// edge (above 127). It is a stand-in for stroke weight when comparing an
// original glyph with a newly rendered one.
func InkFraction(img *image.NRGBA, boxes []Bounds) float64 {
	if img == nil || len(boxes) == 0 {
		return 0
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var ink, total int
	for _, box := range boxes {
		x0 := max(0, int(box.Left))
		y0 := max(0, int(box.Top))
		x1 := min(w, int(box.Right+0.999))
		y1 := min(h, int(box.Bottom+0.999))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				p := img.Pix[y*img.Stride+x*4:]
				med := median3(int(p[0]), int(p[1]), int(p[2]))
				total++
				if med > 127 {
					ink++
				}
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(ink) / float64(total)
}

func median3(a, b, c int) int {
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	return b
}

// BoldOffset is the SDF shift, in pixels, that makes a lighter drawing match
// a heavier original. Zero means the source is already at least as heavy.
func BoldOffset(original, source float64) float64 {
	if source <= 0 || original <= source+0.02 {
		return 0
	}
	return math.Min(3, (original-source)/source*4)
}

// ShiftDistance adds pixels of outward distance to an MTSDF image. pxRange is
// the generator's distance range (8). The original sheet is never passed here.
func ShiftDistance(img *image.NRGBA, pixels, pxRange float64) {
	if img == nil || pixels <= 0 || pxRange <= 0 {
		return
	}
	delta := int(math.Round(pixels / pxRange * 255))
	if delta <= 0 {
		return
	}
	for i := 0; i < len(img.Pix); i += 4 {
		for c := 0; c < 3; c++ {
			v := int(img.Pix[i+c]) + delta
			if v > 255 {
				v = 255
			}
			img.Pix[i+c] = byte(v)
		}
	}
}

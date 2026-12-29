package atlas

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"math/bits"
	"testing"
)

// Read the BPTC single-subset layouts least significant bit first. The
// spec's 2-, 3- and 4-bit interpolation weights are round(64*i/(2^n-1)).
func decodeBlock(data []byte) [16][4]int {
	pos := 0
	read := func(n int) int {
		v := 0
		for i := range n {
			v |= int(data[pos/8]>>(pos%8)&1) << i
			pos++
		}
		return v
	}
	mode := 0
	for read(1) == 0 {
		mode++
	}
	rot, sel := 0, 0
	rgb, alpha, first, second := 7, 7, 4, 0
	switch mode {
	case 4:
		rot, sel = read(2), read(1)
		rgb, alpha, first, second = 5, 6, 2, 3
	case 5:
		rot = read(2)
		alpha, first, second = 8, 2, 2
	case 6:
	default:
		panic("unsupported mode")
	}
	var ep [2][4]int
	for c, n := range []int{rgb, rgb, rgb, alpha} {
		for i := range ep {
			x := read(n)
			if mode == 6 {
				ep[i][c] = x * 2
			} else {
				ep[i][c] = (x << (8 - n)) | (x >> (2*n - 8))
			}
		}
	}
	if mode == 6 {
		for i := range ep {
			p := read(1)
			for c := range 4 {
				ep[i][c] += p
			}
		}
	}
	var weights [2][16]int
	for j, n := range []int{first, second} {
		if n == 0 {
			weights[j] = weights[0]
			break
		}
		top := (1 << n) - 1
		for i := range 16 {
			width := n
			if i == 0 {
				width--
			}
			weights[j][i] = (64*read(width) + top/2) / top
		}
	}
	if pos != 128 {
		panic("bad BC7 layout")
	}
	var pixels [16][4]int
	for i := range pixels {
		for c := range 4 {
			j := sel
			if c == 3 {
				j = 1 - j
			}
			w := weights[j][i]
			pixels[i][c] = ((64-w)*ep[0][c] + w*ep[1][c] + 32) / 64
		}
		if rot != 0 {
			pixels[i][3], pixels[i][rot-1] = pixels[i][rot-1], pixels[i][3]
		}
	}
	return pixels
}

func TestBC7RoundTrip(t *testing.T) {
	for v := range 256 {
		src := bytes.Repeat([]byte{byte(v), byte(v + 1), byte(255 - v), byte(v * 3)}, 16)
		var block [16]byte
		encodeBC7(block[:], src, 4, 4, 16, 1)
		for _, pixel := range decodeBlock(block[:]) {
			for c, x := range pixel {
				if x != int(src[c]) {
					t.Fatalf("constant %d: %v", v, pixel)
				}
			}
		}
	}
	// Exercise both index selections and both anchor inversions, even when
	// the encoder would prefer another mode.
	for _, mode := range []int{4, 5, 6} {
		for rot := range 4 {
			if mode == 6 && rot > 0 {
				continue
			}
			for _, n := range []int{2, 3} {
				b := bcBlock{mode: mode, rotation: rot, lo: rgba{0, 0, 0, 255}, hi: rgba{255, 255, 255, 0}, vectorBits: 2, scalarBits: 2}
				if mode == 4 {
					b.vectorBits, b.scalarBits = n, 5-n
				}
				if mode == 6 {
					b.vectorBits, b.scalarBits = 4, 0
					b.lo[3], b.hi[3] = 0, 255
				}
				for i := range 16 {
					b.vector[i] = (15 - i) & ((1 << b.vectorBits) - 1)
					b.scalar[i] = (15 - i) & ((1 << b.scalarBits) - 1)
				}
				var data [16]byte
				b.store(data[:])
				for i, p := range decodeBlock(data[:]) {
					ramp := func(bits int) int {
						max := (1 << bits) - 1
						return (255*((64*((15-i)&max)+max/2)/max) + 32) / 64
					}
					v := ramp(b.vectorBits)
					want := [4]int{v, v, v, v}
					if mode != 6 {
						want[3] = 255 - ramp(b.scalarBits)
					}
					if rot != 0 {
						want[rot-1], want[3] = want[3], want[rot-1]
					}
					if p != want {
						t.Fatalf("mode %d rotation %d pixel %d: %v want %v", mode, rot, i, p, want)
					}
				}
			}
		}
	}
}

// Non-extreme endpoints exercise bit replication and shared p-bits. The
// encoder's score must describe the bytes the game will actually sample.
func TestBC7ScoreMatchesDecoder(t *testing.T) {
	var samples [16]distanceSample
	for i := range samples {
		samples[i] = distanceSample{237 - i*11, (i*61 + 13) % 256, 8 + i}
	}
	for _, tc := range []struct{ mode, vector, scalar int }{{4, 2, 3}, {4, 3, 2}, {5, 2, 2}, {6, 4, 0}} {
		for rot := range 4 {
			if tc.mode == 6 && rot != 0 {
				continue
			}
			b := bcBlock{mode: tc.mode, rotation: rot, vectorBits: tc.vector, scalarBits: tc.scalar,
				lo: rgba{11, 49, 137, 22}, hi: rgba{146, 203, 246, 239}}
			want := b.fit(&samples, 1<<30)
			var encoded [16]byte
			b.store(encoded[:])
			score := 0
			for i, px := range decodeBlock(encoded[:]) {
				d := median3(px[0], px[1], px[2]) - samples[i].m
				e := px[3] - samples[i].a
				score += samples[i].weight*d*d + e*e
			}
			if score != want {
				t.Errorf("mode %d/%d rotation %d: decoded loss %d, scored %d", tc.mode, tc.vector, rot, score, want)
			}
		}
	}
}

func TestBC7Mips(t *testing.T) {
	for _, tc := range []struct{ w, h, size int }{{1, 1, 16}, {1, 9, 96}, {7, 5, 96}, {8, 8, 112}, {13, 9, 256}} {
		w, h := tc.w, tc.h
		parent := image.NewNRGBA(image.Rect(0, 0, w+4, h+4))
		for i := range parent.Pix {
			parent.Pix[i] = byte(i*31 + i/7)
		}
		img := parent.SubImage(image.Rect(2, 2, w+2, h+2)).(*image.NRGBA)
		got, err := BC7TexturePixels(img, 1)
		if err != nil || len(got) != tc.size {
			t.Fatalf("%dx%d: %d bytes, %v", w, h, len(got), err)
		}
		parallel, err := BC7TexturePixels(img, 8)
		if err != nil || !bytes.Equal(got, parallel) {
			t.Fatal("worker count changed the result")
		}
		template := textureFixture(2048, 1024, 28)
		header, stream, gpu, err := BC7TextureParts(template, w, h, got)
		if err != nil || len(header) != 340 || len(stream) != 0 || !bytes.Equal(gpu, got) || string(header[192:196]) != "DDS " {
			t.Fatal("invalid BC7 parts", err)
		}
		for off, v := range map[int]int{200: 0x21007, 204: h, 208: w, 212: 0, 220: bits.Len(uint(max(w, h))), 320: 98} {
			if x := binary.LittleEndian.Uint32(header[off:]); int(x) != v {
				t.Errorf("field %d = %d, want %d", off, x, v)
			}
		}
		if _, _, _, err := BC7TextureParts(template, w, h, got[1:]); err == nil {
			t.Fatal("accepted short chain")
		}
		raw, _ := TexturePixels(img)
		for len(raw) > 0 {
			for y := 0; y < h; y += 4 {
				for x := 0; x < w; x += 4 {
					var padded [64]byte
					for i := range 16 {
						off := 4 * (min(y+i/4, h-1)*w + min(x+i%4, w-1))
						copy(padded[i*4:i*4+4], raw[off:off+4])
					}
					var want [16]byte
					encodeBC7(want[:], padded[:], 4, 4, 16, 1)
					if !bytes.Equal(got[:16], want[:]) {
						t.Fatalf("mip %dx%d block at %d,%d", w, h, x, y)
					}
					got = got[16:]
				}
			}
			raw = raw[w*h*4:]
			w, h = max(1, w/2), max(1, h/2)
		}
	}
}

// Each texel has a different channel far from the outline. Only the median
// follows the smooth edge. An RGBA fit can lose that edge at the corner.
func TestBC7Corner(t *testing.T) {
	var src [64]byte
	for i := range 16 {
		m := byte(68 + 8*i)
		p := src[4*i : 4*i+4]
		p[i%3], p[(i+1)%3], p[(i+2)%3], p[3] = 0, m, 255, m
	}
	var data [16]byte
	encodeBC7(data[:], src[:], 4, 4, 16, 1)
	for i, p := range decodeBlock(data[:]) {
		m := int(src[4*i+3])
		if d := median3(p[0], p[1], p[2]) - m; d < -2 || d > 2 || p[3] < m-2 || p[3] > m+2 {
			t.Fatalf("pixel %d: %v, want median and alpha near %d", i, p, m)
		}
	}
}

func TestBC7BlockSeparation(t *testing.T) {
	var boxes glyphBoxes
	for i := range 12 {
		w, h := 9+i%4, 11+i%3
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for j := range img.Pix {
			img.Pix[j] = byte(i + 1)
		}
		cp := rune('a' + i)
		boxes.add(&Result{Image: img, Glyphs: map[rune]Glyph{cp: {Unicode: cp, AtlasBounds: &Bounds{Left: .5, Top: .5, Right: float64(w) - .5, Bottom: float64(h) - .5}}}})
	}
	r, err := boxes.pack(Result{}, 48, 0, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Image.Rect.Dx() != 48 || r.Image.Rect.Dy()%64 != 0 || len(r.Glyphs) != 12 {
		t.Fatalf("bad sheet: %v, %d glyphs", r.Image.Rect, len(r.Glyphs))
	}
	var placed []image.Rectangle
	blocks := map[image.Point]rune{}
	for cp, g := range r.Glyphs {
		b := g.AtlasBounds
		box := image.Rect(int(b.Left), int(b.Top), int(b.Right+.5), int(b.Bottom+.5))
		if box.Min.X%4 != 0 || box.Min.Y%4 != 0 || !box.In(r.Image.Rect) {
			t.Fatalf("bad box: %v", box)
		}
		for _, other := range placed {
			if other.Inset(-2).Overlaps(box) {
				t.Fatalf("missing gap: %v and %v", other, box)
			}
		}
		placed = append(placed, box)
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				if r.Pixels[r.Image.PixOffset(x, y)+3] != byte(cp-'a'+1) {
					t.Fatal("copied the wrong source")
				}
				key := image.Pt(x/4, y/4)
				if other := blocks[key]; other != 0 && other != cp {
					t.Fatalf("block %v contains %c and %c", key, other, cp)
				}
				blocks[key] = cp
			}
		}
	}
}

func TestBC7WidthAndCap(t *testing.T) {
	// Large virtual boxes cross each size limit without allocating the pixels.
	var items []packItem
	var optional []rune
	for i := range 90 {
		cp := rune(1000 - i)
		items = append(items, packItem{cp: cp, src: image.Rect(0, 0, 1018, 1018)})
		optional = append(optional, cp)
	}
	for _, tc := range []struct{ count, width, kept int }{{22, 2048, 22}, {23, 4096, 23}, {44, 4096, 44}, {45, 8192, 45}, {90, 8192, 88}} {
		w, h, n, err := packRows(items[:tc.count], 2048, 0, optional[:tc.count], true)
		if err != nil || w != tc.width || h%64 != 0 || h > maxBC7Height || n != tc.kept || n < tc.count && h != maxBC7Height {
			t.Errorf("%d boxes: %dx%d kept %d: %v", tc.count, w, h, n, err)
		}
	}
	if _, _, _, err := packRows(items, 2048, 0, nil, true); !errors.Is(err, ErrOverBudget) {
		t.Fatalf("required keys over budget: %v", err)
	}
	if n, err := mipStorage(8192, maxBC7Height, true); err != nil || n > 128<<20 {
		t.Fatalf("full chain: %d bytes, %v", n, err)
	}
	original := tableFixture([]uint32{'?'}, 0)
	putFloat(original, 20, 1./2048)
	table, err := ReplaceMatchingGlyphTable(original, 8192, 12224, map[rune]Glyph{'?': {Advance: .5}}, nil)
	if err != nil || readFloat(table, 20) != 1./8192 || readFloat(table, 24) != float64(float32(1./12224)) {
		t.Fatalf("wrong reciprocals on widened sheet: %v", err)
	}
}

func TestDropBlankKeepsSpaces(t *testing.T) {
	drawn := Glyph{AtlasBounds: &Bounds{Right: 1, Bottom: 1}}
	glyphs := map[rune]Glyph{'?': {}, 'A': {}, 0x3000: {Advance: 1}, 0x4e00: drawn, 0x4e01: {}}
	dropBlank(glyphs, []rune{'?', 0x3000, 0x4e00, 0x4e01})
	for cp, want := range map[rune]bool{'?': true, 'A': true, 0x3000: true, 0x4e00: true, 0x4e01: false} {
		if _, kept := glyphs[cp]; kept != want {
			t.Errorf("U+%04X kept %v, want %v", cp, kept, want)
		}
	}
}

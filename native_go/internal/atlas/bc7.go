package atlas

import (
	"encoding/binary"
	"math"
	"sync"
)

// BC7 single-subset modes. Work in decoded bytes, including endpoint bit
// replication and the hardware's rounded interpolation.
var bcWeights = [5][]int{
	2: {0, 21, 43, 64},
	3: {0, 9, 18, 27, 37, 46, 55, 64},
	4: {0, 4, 9, 13, 17, 21, 26, 30, 34, 38, 43, 47, 51, 55, 60, 64},
}

type rgba [4]int

type distanceSample struct{ m, a, weight int }

func (s distanceSample) loss(m, a int) int {
	d, e := m-s.m, a-s.a
	return s.weight*d*d + e*e
}

type bcBlock struct {
	mode, rotation         int
	lo, hi                 rgba
	vectorBits, scalarBits int
	vector, scalar         [16]int
}

func (b *bcBlock) quantize() {
	for c := range 4 {
		switch b.mode {
		case 6:
			// The four components share a low bit at each endpoint.
			b.lo[c] &^= 1
			b.hi[c] |= 1
		case 5:
			if c != 3 {
				b.lo[c] = b.lo[c]&254 | b.lo[c]>>7
				b.hi[c] = b.hi[c]&254 | b.hi[c]>>7
			}
		case 4:
			shift := 3
			if c == 3 {
				shift = 2
			}
			b.lo[c] = b.lo[c]>>shift<<shift | b.lo[c]>>(8-shift)
			b.hi[c] = b.hi[c]>>shift<<shift | b.hi[c]>>(8-shift)
		}
	}
}

func interpolate(lo, hi, w int) int { return (lo*(64-w) + hi*w + 32) >> 6 }

// After rotation the scalar is one of R,G,B. Its contribution to the
// median is just its value clamped between the other two colours. So the
// closest scalar to the target median works for every vector index.
func (b *bcBlock) fit(samples *[16]distanceSample, limit int) int {
	b.quantize()
	var palette [16]rgba
	for i, w := range bcWeights[b.vectorBits] {
		var v rgba
		for c := range 4 {
			v[c] = interpolate(b.lo[c], b.hi[c], w)
		}
		if b.rotation == 0 {
			v[0] = median3(v[0], v[1], v[2])
		} else {
			c := b.rotation - 1
			v[3] = v[c]
			x, y := v[(c+1)%3], v[(c+2)%3]
			v[0], v[1] = min(x, y), max(x, y)
		}
		palette[i] = v
	}
	var scalar [8]int
	for i, w := range bcWeights[b.scalarBits] {
		scalar[i] = interpolate(b.lo[3], b.hi[3], w)
	}
	score := 0
	for i, s := range samples {
		if b.scalarBits > 0 {
			target := s.a
			if b.rotation != 0 {
				target = s.m
			}
			for j := 1; j < 1<<b.scalarBits; j++ {
				if scalar[j]+scalar[j-1] >= 2*target {
					break
				}
				b.scalar[i] = j
			}
		}
		value := scalar[b.scalar[i]]
		best := math.MaxInt
		for j := 0; j < 1<<b.vectorBits; j++ {
			v := palette[j]
			m, a := v[0], v[3]
			if b.rotation != 0 {
				m = max(v[0], min(value, v[1]))
			} else if b.mode != 6 {
				a = value
			}
			if loss := s.loss(m, a); loss < best {
				best, b.vector[i] = loss, j
				if best == 0 {
					break
				}
			}
		}
		score += best
		if score >= limit {
			break
		}
	}
	return score
}

func chooseBlock(pixels *[16]rgba) bcBlock {
	var samples [16]distanceSample
	lo, hi := pixels[0], pixels[0]
	low, high := 255, 0
	for i, v := range pixels {
		for c := range 4 {
			lo[c] = min(lo[c], v[c])
			hi[c] = max(hi[c], v[c])
		}
		m := median3(v[0], v[1], v[2])
		low, high = min(low, m), max(high, m)
		// A median error moves the visible outline. Keep alpha secondary
		// throughout the field and give the outline the most weight.
		samples[i] = distanceSample{m, v[3], 8 + min(m, 255-m)/4}
	}
	if lo == hi {
		// In mode 5 both endpoints can preserve alpha exactly. Interpolating
		// adjacent 7-bit colours at 1/3 also recovers the missing low bit.
		b := bcBlock{mode: 5, lo: lo, hi: hi, vectorBits: 2, scalarBits: 2}
		for c := range 3 {
			q := lo[c] >> 1
			expanded := q<<1 | q>>6
			b.hi[c] = (q + lo[c] - expanded) << 1
		}
		for i := range b.vector {
			b.vector[i] = 1
		}
		return b
	}
	var best bcBlock
	score := math.MaxInt
	try := func(b bcBlock) {
		if cost := b.fit(&samples, score); cost < score {
			best, score = b, cost
		}
	}
	try(bcBlock{mode: 6, lo: lo, hi: hi, vectorBits: 4})
	if score != 0 {
		// At a corner the RGB extrema can belong to unrelated edges.
		// A grey ramp spends all sixteen levels on the median instead.
		try(bcBlock{mode: 6, lo: rgba{low, low, low, lo[3]}, hi: rgba{high, high, high, hi[3]}, vectorBits: 4})
	}
	for rot := 0; rot <= 3 && score != 0; rot++ {
		l, h := lo, hi
		if rot != 0 {
			c := rot - 1
			l[c], l[3] = l[3], l[c]
			h[c], h[3] = h[3], h[c]
		}
		try(bcBlock{mode: 4, rotation: rot, lo: l, hi: h, vectorBits: 3, scalarBits: 2})
		try(bcBlock{mode: 4, rotation: rot, lo: l, hi: h, vectorBits: 2, scalarBits: 3})
		try(bcBlock{mode: 5, rotation: rot, lo: l, hi: h, vectorBits: 2, scalarBits: 2})
	}
	return best
}

// Texel zero has one less index bit. Reverse each ramp independently so its
// first texel always uses the lower half of the index range.
func (b *bcBlock) anchor(indices *[16]int, bits, first, end int) {
	if indices[0] < 1<<(bits-1) {
		return
	}
	for c := first; c < end; c++ {
		b.lo[c], b.hi[c] = b.hi[c], b.lo[c]
	}
	for i, v := range indices {
		indices[i] = (1 << bits) - 1 - v
	}
}

func (b bcBlock) store(dst []byte) {
	var words [2]uint64
	pos := 0
	put := func(value, bits int) {
		word, shift := pos/64, pos%64
		words[word] |= uint64(value) << shift
		if shift+bits > 64 {
			words[1] |= uint64(value) >> (64 - shift)
		}
		pos += bits
	}
	put(1<<b.mode, b.mode+1)
	if b.mode == 6 {
		b.anchor(&b.vector, 4, 0, 4)
	} else {
		b.anchor(&b.vector, b.vectorBits, 0, 3)
		b.anchor(&b.scalar, b.scalarBits, 3, 4)
		put(b.rotation, 2)
		if b.mode == 4 {
			put(b.vectorBits-2, 1)
		}
	}
	for c := range 4 {
		bits := 7
		if b.mode == 4 {
			bits = 5
		}
		if b.mode != 6 && c == 3 {
			bits++
		}
		put(b.lo[c]>>(8-bits), bits)
		put(b.hi[c]>>(8-bits), bits)
	}
	if b.mode == 6 {
		put(b.lo[0]&1, 1)
		put(b.hi[0]&1, 1)
	}
	indices := func(values *[16]int, bits int) {
		put(values[0], bits-1)
		for _, v := range values[1:] {
			put(v, bits)
		}
	}
	if b.scalarBits == 2 && b.vectorBits == 3 {
		indices(&b.scalar, 2)
		indices(&b.vector, 3)
	} else {
		indices(&b.vector, b.vectorBits)
		if b.scalarBits != 0 {
			indices(&b.scalar, b.scalarBits)
		}
	}
	binary.LittleEndian.PutUint64(dst, words[0])
	binary.LittleEndian.PutUint64(dst[8:], words[1])
}

func encodeBC7(dst, src []byte, w, h, stride, workers int) {
	cols, rows := (w+3)/4, (h+3)/4
	workers = max(1, min(workers, rows))
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for by := worker; by < rows; by += workers {
				for bx := range cols {
					var block [16]rgba
					empty := true
					for y := range 4 {
						row := min(4*by+y, h-1) * stride
						for x := range 4 {
							off := row + 4*min(4*bx+x, w-1)
							v := binary.LittleEndian.Uint32(src[off:])
							if v != 0 {
								empty = false
							}
							block[4*y+x] = rgba{int(byte(v)), int(byte(v >> 8)), int(byte(v >> 16)), int(v >> 24)}
						}
					}
					out := dst[(by*cols+bx)*16:][:16]
					if empty {
						clear(out)
						out[0] = 0x40
						continue
					}
					chooseBlock(&block).store(out)
				}
			}
		})
	}
	wg.Wait()
}

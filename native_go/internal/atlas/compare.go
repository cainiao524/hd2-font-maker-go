package atlas

import "image"

// ComparisonSheet places an original glyph crop beside the newly drawn one.
func ComparisonSheet(original, next *image.NRGBA, oldBox, newBox Bounds) *image.NRGBA {
	ow, oh := cropSize(oldBox)
	nw, nh := cropSize(newBox)
	h := oh
	if nh > h {
		h = nh
	}
	if h < 1 {
		h = 1
	}
	out := image.NewNRGBA(image.Rect(0, 0, ow+4+nw, h))
	blit(out, 0, 0, original, oldBox)
	blit(out, ow+4, 0, next, newBox)
	return out
}

func cropSize(b Bounds) (int, int) {
	w := int(b.Right - b.Left)
	h := int(b.Bottom - b.Top)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

func blit(dst *image.NRGBA, dx, dy int, src *image.NRGBA, box Bounds) {
	if src == nil {
		return
	}
	w, h := cropSize(box)
	x0, y0 := int(box.Left), int(box.Top)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx, sy := x0+x, y0+y
			if sx < 0 || sy < 0 || sx >= src.Bounds().Dx() || sy >= src.Bounds().Dy() {
				continue
			}
			di := (dy+y)*dst.Stride + (dx+x)*4
			si := sy*src.Stride + sx*4
			if di+4 <= len(dst.Pix) && si+4 <= len(src.Pix) {
				copy(dst.Pix[di:di+4], src.Pix[si:si+4])
			}
		}
	}
}

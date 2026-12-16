package fontcore

import (
	"math"

	"hd2font/native/internal/geometry"
	"hd2font/native/internal/sfntio"
)

// glyphPath decodes one TrueType glyph, simple or composite.
func glyphPath(f *sfntio.Font, m *metrics, gid uint16) (geometry.Path, error) {
	path, simple, err := simplePath(f, m, int(gid))
	if err != nil || simple {
		return path, err
	}
	return sfntio.DecodeCompositeGlyph(f.Tables["glyf"], m.offsets, gid)
}

func eachPoint(path geometry.Path, visit func(x, y *float32)) {
	for i := range path {
		n := 0
		switch path[i].Verb {
		case geometry.Move, geometry.Line:
			n = 1
		case geometry.Quad:
			n = 2
		case geometry.Cubic:
			n = 3
		}
		for j := range n {
			visit(&path[i].Points[2*j], &path[i].Points[2*j+1])
		}
	}
}

// pathBox is the control-point box: exact for the straight edges of pixel fonts.
func pathBox(path geometry.Path) ([4]float64, bool) {
	box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	eachPoint(path, func(x, y *float32) {
		box[0], box[1] = min(box[0], float64(*x)), min(box[1], float64(*y))
		box[2], box[3] = max(box[2], float64(*x)), max(box[3], float64(*y))
	})
	if box[0] > box[2] {
		return [4]float64{}, false
	}
	return box, true
}

//go:build windows && amd64

package production

import (
	"context"
	"fmt"

	"hd2font/native/internal/inventory"
	"hd2font/native/mygoapp"
)

func faceStyle(s inventory.Style) mygoapp.FaceStyle {
	return mygoapp.FaceStyle{Family: s.Family, Subfamily: s.Subfamily, Weight: int(s.Weight), Width: int(s.Width), Italic: s.Italic}
}

// uniqueFamily also handles saved configurations made before import deduplication.
// Read actual content rather than trusting filenames or stored style labels.
func (b *Backend) uniqueFamily(ctx context.Context, data []byte, selected mygoapp.FontSelection) (mygoapp.FontSelection, []int, error) {
	keys := []string{fmt.Sprintf("%s#%d", digest(data), selected.FaceIndex)}
	selected.Family = append([]mygoapp.FamilyFace(nil), selected.Family...)
	// Collection faces are normally consecutive; verify/hash a TTC once, not
	// once per face on each page turn. Keep only one source file in memory.
	path, raw, hash := selected.Path, data, digest(data)
	for i, face := range selected.Family {
		if err := ctx.Err(); err != nil {
			return selected, nil, err
		}
		if path != face.Path {
			var err error
			raw, err = b.readFont(ctx, face.Path)
			if err != nil {
				return selected, nil, err
			}
			if err = b.verifyFont(face.Path, raw); err != nil {
				return selected, nil, err
			}
			path, hash = face.Path, digest(raw)
		}
		keys = append(keys, fmt.Sprintf("%s#%d", hash, face.FaceIndex))
		style, err := inventory.DescribeStyle(raw, face.FaceIndex)
		if err != nil {
			return selected, nil, err
		}
		// Preview and generation must both use the file's current design weight.
		selected.Family[i].Style = faceStyle(style)
	}
	keep, pins := inventory.UniqueFaces(keys, selected.WeightFaces)
	family := make([]mygoapp.FamilyFace, 0, len(keep)-1)
	for _, index := range keep[1:] {
		family = append(family, selected.Family[index-1])
	}
	selected.Family, selected.WeightFaces = family, pins
	var indices []int
	if len(keep) != len(keys) {
		_, indices = inventory.FaceIndexes(keys)
	}
	return selected, indices, nil
}

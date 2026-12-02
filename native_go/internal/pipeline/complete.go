package pipeline

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/coverage"
	"hd2font/native/internal/inventory"
)

const (
	scArchive      = "09caa46bc556e38f"
	scBoldTable    = 0xe01b1c60bb279a7c
	tcBoldTable    = 0x3da89f2c15b53d65
	jpBoldTable    = 0xb18e66ab16af6cd4
	scRegularTable = 0xfbb35bee675f2295
)

// originalAtlasSize is the shipping sheet's own width and height. The new sheet
// keeps that width exactly and only grows taller.
func originalAtlasSize(tex *inventory.Resource) (width, height int, err error) {
	width, height, ok := atlas.TextureSize(tex.Payload)
	if !ok {
		return 0, 0, fmt.Errorf("atlas texture %016x has no readable size", tex.Entry.NameID)
	}
	return width, height, nil
}

func mergeKeyList(keys, extra []uint32) []uint32 {
	set := make(map[uint32]bool, len(keys)+len(extra))
	for _, cp := range keys {
		set[cp] = true
	}
	for _, cp := range extra {
		set[cp] = true
	}
	return sortedKeys(set)
}

func levelZero(tex *inventory.Resource) *image.NRGBA {
	if tex == nil {
		return nil
	}
	w, h, ok := atlas.TextureSize(tex.Payload)
	if !ok || len(tex.GPU) < w*h*4 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	copy(img.Pix, tex.GPU[:w*h*4])
	return img
}

func originalGlyphCount(payload []byte) int {
	keys, err := atlas.GlyphKeys(payload)
	if err != nil {
		return 0
	}
	return len(keys)
}

func yingHeiFallbacks(sources []effectiveSource) []string {
	var out []string
	for _, source := range sources {
		name := strings.ToLower(source.face.Name)
		if !strings.Contains(name, "ying hei") && !strings.Contains(name, "yingheiprc") {
			continue
		}
		for _, cp := range source.chars {
			out = append(out, fmt.Sprintf("U+%04X", cp))
		}
	}
	return out
}

func boldMatch(original, rendered *image.NRGBA) (origInk, sourceInk, offset float64) {
	if original == nil || rendered == nil {
		return 0, 0, 0
	}
	origInk = atlas.InkFraction(original, []atlas.Bounds{{Right: float64(original.Bounds().Dx()), Bottom: float64(original.Bounds().Dy())}})
	h := rendered.Bounds().Dy()
	if oh := original.Bounds().Dy(); oh < h {
		h = oh
	}
	sourceInk = atlas.InkFraction(rendered, []atlas.Bounds{{Right: float64(rendered.Bounds().Dx()), Bottom: float64(h)}})
	return origInk, sourceInk, atlas.BoldOffset(origInk, sourceInk)
}

func boldTable(id uint64) bool {
	switch id {
	case scBoldTable, tcBoldTable, jpBoldTable:
		return true
	default:
		return false
	}
}

func yingHeiFace(inv *inventory.Inventory) *inventory.Face {
	for _, face := range inv.Groups["sc"] {
		name := strings.ToLower(face.Name)
		if strings.Contains(name, "ying hei") || strings.Contains(name, "yingheiprc") {
			return face
		}
	}
	if faces := inv.Groups["sc"]; len(faces) > 0 {
		return faces[0]
	}
	return nil
}

// completeSimplified appends missing Simplified Chinese UI glyphs from the
// game's own Ying Hei face. It does not replace Latin, Cyrillic, or the
// runtime font files, and it does not copy Ying Hei into the package.
func (s *buildState) completeSimplified(generate atlasGenerator) (*Report, error) {
	face := yingHeiFace(s.inv)
	if face == nil {
		return nil, fmt.Errorf("the game font M Ying Hei PRC W5 was not found")
	}
	uses, err := s.inv.SelectAtlases([]string{"sc"})
	if err != nil {
		return nil, err
	}
	if len(uses) == 0 {
		return nil, fmt.Errorf("simplified Chinese UI atlases were not found")
	}
	target := coverage.Set(s.options.SCCoverage)
	var source = atlas.Source{Name: face.Name, Data: face.Data}
	if !s.options.MemoryOnly {
		path := filepath.Join(s.work, "ying-hei.font")
		if err = os.WriteFile(path, face.Data, 0600); err != nil {
			return nil, err
		}
		source.FontPath = path
		source.Data = nil
	}
	for _, use := range uses {
		keys, err := atlas.GlyphKeys(use.Baked.Payload)
		if err != nil {
			return nil, err
		}
		have := make(map[uint32]bool, len(keys))
		for _, cp := range keys {
			have[cp] = true
		}
		var missing []rune
		for _, cp := range target {
			if !have[uint32(cp)] {
				if faceDraws(face, cp) {
					missing = append(missing, cp)
				}
			}
		}
		w, h, ok := atlas.TextureSize(use.Texture.Payload)
		if !ok {
			return nil, fmt.Errorf("simplified Chinese texture %016x has no size", use.Texture.Entry.NameID)
		}
		level := levelZero(use.Texture)
		if level == nil {
			return nil, fmt.Errorf("simplified Chinese texture %016x has no original pixels to keep", use.Texture.Entry.NameID)
		}
		var strip *image.NRGBA
		var glyphs map[rune]atlas.Glyph
		var origInk, sourceInk, offset float64
		if len(missing) > 0 {
			source.Charset = missing
			result, err := generate(s.ctx, []atlas.Source{source}, atlas.Options{Executable: s.options.AtlasExecutable, WorkDir: s.work, Keys: missing, RawPixels: true, Width: w})
			if err != nil {
				return nil, err
			}
			if use.Baked.Entry.NameID == scBoldTable {
				origInk, sourceInk, offset = boldMatch(level, result.Image)
				atlas.ShiftDistance(result.Image, offset, atlas.PixelRange)
			}
			applyUserSpaceToNBSP(result.Glyphs, face)
			atlas.ShiftY(result.Glyphs, h)
			strip = result.Image
			glyphs = result.Glyphs
		}
		combined := level
		newH := h
		if strip != nil {
			combined, err = atlas.AppendImage(level, strip)
			if err != nil {
				return nil, err
			}
			newH = combined.Bounds().Dy()
		}
		table, err := atlas.AppendGlyphTable(use.Baked.Payload, w, newH, glyphs, runesToKeys(missing))
		if err != nil {
			return nil, err
		}
		mips, err := atlas.AppendMips(use.Texture.GPU, w, h, combined)
		if err != nil {
			return nil, err
		}
		if err = s.put(use.Baked, table, nil, nil); err != nil {
			return nil, err
		}
		header, stream, gpu, err := atlas.TextureParts(use.Texture.Payload, combined, mips)
		if err != nil {
			return nil, err
		}
		if err = s.put(use.Texture, header, stream, gpu); err != nil {
			return nil, err
		}
		s.report.SCTables = append(s.report.SCTables, SCTableReport{
			ID: fmt.Sprintf("%016x", use.Baked.Entry.NameID), Mode: "append",
			OriginalGlyphs: len(keys), AddedGlyphs: len(missing), Width: w, Height: newH,
			OriginalInk: origInk, SourceInk: sourceInk, BoldOffsetPixels: offset,
		})
		s.report.Atlases = append(s.report.Atlases, AtlasReport{Archive: use.Archive, Group: use.Group, Width: w, Height: newH, Glyphs: len(keys) + len(missing), FontID: fmt.Sprintf("%016x", use.Baked.Entry.NameID), TextureID: fmt.Sprintf("%016x", use.Texture.Entry.NameID), OriginalFace: face.Name})
	}
	s.report.FullReplacement = false
	if err = s.packageOutput(); err != nil {
		return nil, err
	}
	return s.report, nil
}

func runesToKeys(chars []rune) []uint32 {
	out := make([]uint32, len(chars))
	for i, cp := range chars {
		out[i] = uint32(cp)
	}
	return out
}

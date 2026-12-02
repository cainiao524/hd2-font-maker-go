package pipeline

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"hd2font/native/internal/coverage"
	"hd2font/native/internal/inventory"
)

const (
	ruArchive    = "0de4b81e19a79aa8"
	latinArchive = "41c8eff8188e4862"
)

// Protected archives keep their baked tables unless a future advanced toggle
// says otherwise. Boot, the unknown bc92 pack, and the shared 6728 pack.
func protectedBaked(archive, kind string) bool {
	if kind != "font" && kind != "texture" {
		return false
	}
	switch archive {
	case "6728ac296c9eab7b", "9ba626afa44a3aa3", "bc923799e1f07a77":
		return true
	default:
		return false
	}
}

func (s *buildState) slotID(archive string, face *inventory.Face) string {
	role := slotRole(face)
	group := slotGroup(archive, face)
	if role == "" {
		role = "font"
	}
	return group + "." + role
}

func slotGroup(archive string, face *inventory.Face) string {
	if archive == ruArchive {
		return "ru"
	}
	if archive == latinArchive {
		return "latin"
	}
	if g, ok := inventory.AtlasGroup(archive); ok {
		return g
	}
	if face != nil && face.Group != "" {
		return face.Group
	}
	return "other"
}

func slotRole(face *inventory.Face) string {
	if face == nil {
		return ""
	}
	name := strings.ToLower(face.Name)
	switch {
	case strings.Contains(name, "nimbus"):
		return "header"
	case strings.Contains(name, "supermolot"):
		return "medium"
	case strings.Contains(name, "sinclair") && strings.Contains(name, "medium"):
		return "medium"
	case strings.Contains(name, "sinclair"):
		return "regular"
	case strings.Contains(name, "xianghe") && (strings.Contains(name, "bold") || strings.Contains(name, "sc pro")):
		return "bold"
	case strings.Contains(name, "ying hei"), strings.Contains(name, "yinghei"):
		return "regular"
	case strings.Contains(name, "xianghe") && strings.Contains(name, "tc"):
		return "bold"
	case strings.Contains(name, "mjngai"):
		return "regular"
	case strings.Contains(name, "folk"):
		return "bold"
	case strings.Contains(name, "kakumin"):
		return "regular"
	case strings.Contains(name, "yoon"):
		return "yoon"
	case strings.Contains(name, "core sans"), strings.Contains(name, "coresans"):
		return "coresans"
	case strings.Contains(name, "emoji"):
		return "emoji"
	case strings.Contains(name, "steelworks"):
		return "steelworks"
	case strings.Contains(name, "illuminate"):
		return "illuminate"
	case strings.Contains(name, "cyborg"):
		return "cyborg"
	default:
		if face.Weight >= 700 {
			return "bold"
		}
		return "regular"
	}
}

func (s *buildState) replaceSlot(archive, kind string, face *inventory.Face) bool {
	if face == nil || protectedBaked(archive, kind) {
		return false
	}
	if s.slotKept(s.slotID(archive, face)) {
		return false
	}
	switch {
	case archive == ruArchive:
		_, ok := s.selected["ru"]
		return ok
	case archive == latinArchive:
		_, ok := s.selected["latin"]
		return ok
	case face.Group == "emoji":
		return s.options.ReplaceEmoji || s.options.IncludeSymbols
	case face.Group == "special":
		return specialSelected(s.options, face.Name)
	default:
		group := slotGroup(archive, face)
		_, ok := s.selected[group]
		return ok
	}
}

func specialSelected(options Options, name string) bool {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "steelworks"):
		return options.ReplaceSteelworks
	case strings.Contains(n, "illuminate"):
		return options.ReplaceIlluminate
	case strings.Contains(n, "cyborg"):
		return options.ReplaceCyborg
	default:
		return false
	}
}

func cyrillic66() []rune {
	out := []rune{0x0401, 0x0451}
	for cp := rune(0x0410); cp <= 0x044F; cp++ {
		out = append(out, cp)
	}
	return out
}

func missingCyrillic(face *inventory.Face) []rune {
	var missing []rune
	for _, cp := range cyrillic66() {
		if _, ok := face.Chars[cp]; !ok {
			missing = append(missing, cp)
		}
	}
	return missing
}

// atlasMode is append or complete. A saved "replace" from test3–test6 reads as
// append, since every sheet now adds what its sources can draw.
func (s *buildState) atlasMode(group string) string {
	switch mode := s.options.AtlasModes[group]; mode {
	case "append", "complete":
		return mode
	}
	if group == "sc" && s.options.CompleteSC {
		return "complete"
	}
	return "append"
}

func (s *buildState) cjkExtraKeys(group string, have []uint32) []uint32 {
	if group != "sc" && group != "tc" && group != "jp" && group != "ko" {
		return nil
	}
	mode := s.atlasMode(group)
	if s.base == nil {
		return nil
	}
	present := map[uint32]bool{}
	for _, cp := range have {
		present[cp] = true
	}
	var extra []uint32
	add := func(cp rune) {
		if cp == 0 || !utf8.ValidRune(cp) || present[uint32(cp)] {
			return
		}
		present[uint32(cp)] = true
		extra = append(extra, uint32(cp))
	}
	chars := s.base.Chars
	if face := s.langFace[group]; face != nil {
		chars = face.Chars
	} else if len(s.family) > 1 {
		chars = unionFaces(s.family...)
	}
	// Append takes only the custom font's characters inside the language's
	// standard set, so a full CJK font still fits the original sheet width.
	standard := coverage.ForLanguage(group)
	inStandard := make(map[rune]bool, len(standard))
	for _, cp := range standard {
		inStandard[cp] = true
	}
	for cp := range chars {
		if inStandard[cp] && s.canDraw(cp, group, mode) {
			add(cp)
		}
	}
	if mode == "complete" {
		for _, cp := range standard {
			if s.canDraw(cp, group, mode) {
				add(cp)
			}
		}
	}
	return extra
}

func (s *buildState) canDraw(cp rune, group, mode string) bool {
	var faces []*inventory.Face
	if sources := s.langSources[group]; len(sources) > 0 {
		for _, src := range sources {
			faces = append(faces, src.face)
		}
	} else {
		faces = []*inventory.Face{s.base}
		faces = append(faces, s.family...)
	}
	if s.inv != nil {
		faces = append(faces, s.inv.Groups[group]...)
		if mode == "complete" {
			faces = append(faces, s.fallbackChain(nil)...)
		}
	}
	for _, face := range faces {
		if face == nil {
			continue
		}
		if faceDraws(face, cp) {
			return true
		}
	}
	return false
}

func (s *buildState) fallbackChain(already []*inventory.Face) []*inventory.Face {
	if s.inv == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, face := range already {
		if face != nil {
			seen[face.Digest] = true
		}
	}
	var out []*inventory.Face
	for _, needle := range []string{"sinclair", "supermolot", "noto sans", "mjngai", "ying hei", "yoon", "kakumin"} {
		for _, digest := range s.inv.FaceOrder {
			face := s.inv.Faces[digest]
			if face == nil || seen[face.Digest] || !strings.Contains(strings.ToLower(face.Name), needle) {
				continue
			}
			seen[face.Digest] = true
			out = append(out, face)
			break
		}
	}
	return out
}

func estimateModes(group string, original, custom int) []ModeSize {
	width := 2048
	modes := []struct {
		name   string
		glyphs int
	}{
		{"append", original + custom},
		{"complete", original + custom},
	}
	if group == "sc" || group == "tc" || group == "jp" || group == "ko" {
		full := len(coverage.ForLanguage(group))
		if full > modes[1].glyphs {
			modes[1].glyphs = full
		}
	}
	out := make([]ModeSize, len(modes))
	for i, mode := range modes {
		glyphs := mode.glyphs
		if glyphs < 1 {
			glyphs = 1
		}
		height := (glyphs*1525 + width - 1) / width
		if height < 64 {
			height = 64
		}
		out[i] = ModeSize{Language: group, Mode: mode.name, Glyphs: mode.glyphs, Width: width, Height: height, Bytes: width * height * 4 * 4 / 3}
	}
	return out
}

func formatMissing(chars []rune) string {
	parts := make([]string, 0, len(chars))
	for _, cp := range chars {
		parts = append(parts, fmt.Sprintf("U+%04X", cp))
		if len(parts) == 12 {
			break
		}
	}
	return strings.Join(parts, " ")
}

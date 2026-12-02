package pipeline

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"

	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

// DefaultSlotTier is the weight row a slot uses when the user has not
// rebound it. Korean slots follow the original face's OS/2 usWeightClass.
func DefaultSlotTier(slot string, weight int) int {
	switch slot {
	case "sc.bold", "tc.bold", "jp.bold", "latin.header", "ru.header":
		return 700
	case "tc.regular", "jp.regular", "latin.regular":
		return 400
	// Ying Hei PRC W5 is a 500 face, which is the row the main font fills.
	case "sc.regular", "latin.medium", "ru.medium":
		return 500
	}
	if weight > 0 {
		return inventory.WeightRow(weight)
	}
	return 400
}

// SlotChoice resolves a saved binding. keep means the original font stays.
// face is set when the binding names a family member.
func SlotChoice(bind map[string]string, keep map[string]bool, slot string, weight int) (tier int, face int, kept bool) {
	if keep[slot] || bind[slot] == "keep" {
		return 0, -1, true
	}
	value := bind[slot]
	if strings.HasPrefix(value, "face:") {
		n, err := strconv.Atoi(strings.TrimPrefix(value, "face:"))
		if err != nil || n < 0 {
			n = 0
		}
		return DefaultSlotTier(slot, weight), n, false
	}
	switch value {
	case "400", "500", "700":
		n, _ := strconv.Atoi(value)
		return n, -1, false
	default:
		return DefaultSlotTier(slot, weight), -1, false
	}
}

func (s *buildState) slotKept(id string) bool {
	_, _, kept := SlotChoice(s.options.SlotBind, s.options.SlotKeep, id, 0)
	return kept
}

func (s *buildState) replacementFor(archive string, face *inventory.Face) (replacement, bool) {
	if face == nil {
		return replacement{}, false
	}
	if repl, ok := s.slotRepl[archive+"/"+face.Digest]; ok {
		return repl, true
	}
	repl, ok := s.replacements[face.Digest]
	return repl, ok
}

func (s *buildState) styledFor(archive string, face *inventory.Face) *inventory.Face {
	if face == nil {
		return nil
	}
	if styled := s.slotStyled[archive+"/"+face.Digest]; styled != nil {
		return styled
	}
	return s.styled[face.Digest]
}

func (s *buildState) inspectLanguageFonts() error {
	s.langFace = map[string]*inventory.Face{}
	for lang, font := range s.options.LangFonts {
		if strings.TrimSpace(font.Path) == "" {
			continue
		}
		face, err := inspectFontFile(font.Path, font.FaceIndex)
		if err != nil {
			return fmt.Errorf("language %s font: %w", lang, err)
		}
		s.langFace[lang] = face
	}
	return nil
}

func inspectFontFile(path string, index int) (*inventory.Face, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parsed, err := sfntio.Parse(raw, index)
	if err != nil {
		return nil, err
	}
	data, err := parsed.Bytes()
	if err != nil {
		return nil, err
	}
	return inventory.InspectFace(data)
}

func (s *buildState) applyLanguageSlots() error {
	seen := map[string]bool{}
	for _, r := range s.inv.Resources {
		faces := r.Faces
		if len(faces) == 0 {
			continue
		}
		for _, face := range faces {
			if face == nil {
				continue
			}
			id := s.slotID(r.Archive, face)
			key := r.Archive + "/" + id
			if seen[key] {
				continue
			}
			if !s.wouldConsider(r.Archive, r.Kind, face) {
				continue
			}
			seen[key] = true
			tier, member, kept := SlotChoice(s.options.SlotBind, s.options.SlotKeep, id, int(face.Weight))
			lang := slotGroup(r.Archive, face)
			source := "main"
			if font := s.options.LangFonts[lang]; strings.TrimSpace(font.Path) != "" {
				source = font.Path
			}
			label := slotLabel(s.options.MatchWeights, kept, source != "main", tier, member)
			s.report.SlotUses = append(s.report.SlotUses, SlotUse{ID: id, Language: lang, Tier: tier, Source: source, Kept: kept, Label: label})
			if kept {
				continue
			}
			bind := s.options.SlotBind[id]
			ownFont := source != "main"
			if !ownFont && bind == "" {
				continue
			}
			if err := s.overrideSlot(r.Archive, face, lang, tier, member); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *buildState) wouldConsider(archive, kind string, face *inventory.Face) bool {
	if face == nil || protectedBaked(archive, kind) {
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
		_, ok := s.selected[slotGroup(archive, face)]
		return ok
	}
}

func slotLabel(match, kept, own bool, tier, member int) string {
	if kept {
		return "keep"
	}
	if !match {
		if own {
			return "lang-face"
		}
		return "custom-face"
	}
	if member >= 0 {
		return fmt.Sprintf("face:%d", member)
	}
	if own {
		return fmt.Sprintf("lang:%d", tier)
	}
	return fmt.Sprintf("custom:%d", tier)
}

func (s *buildState) overrideSlot(archive string, original *inventory.Face, lang string, tier, member int) error {
	source, pixel, single, pins, err := s.slotSource(lang, member)
	if err != nil {
		return err
	}
	data := source.Data
	if s.options.MatchWeights && member < 0 {
		emphasis, _ := inventory.SingleFontEmphasis(single, tier, pins)
		if emphasis != 0 {
			styled, _, err := s.ops.Style(s.ctx, source.Data, emphasis, pixel, s.options.ProcessOutlines)
			if err != nil {
				return err
			}
			data = styled
		}
	}
	styled, err := inventory.InspectFace(data)
	if err != nil {
		return err
	}
	merged, err := s.ops.Merge(s.ctx, data, nil)
	if err != nil {
		return err
	}
	ttf := original.Format == "ttf"
	converted, metrics, err := s.ops.Conform(s.ctx, merged, ttf, original.UPM, data, s.options.ProcessOutlines)
	if err != nil {
		return err
	}
	registered, err := s.ops.Register(converted, original.Data)
	if err != nil {
		return err
	}
	required := styled.Chars
	if s.options.StripEmptyGlyphs {
		stripped, removed, err := stripEmptyGlyphs(registered)
		if err != nil {
			return err
		}
		if len(removed) > 0 {
			registered = stripped
			required = withoutRunes(required, removed)
			s.noteEmpty(original.Name, removed)
		}
	}
	key := archive + "/" + original.Digest
	s.slotStyled[key] = styled
	s.slotRepl[key] = replacement{data: registered, metrics: metrics, required: required}
	return nil
}

func (s *buildState) slotSource(lang string, member int) (*inventory.Face, bool, int, map[int]int, error) {
	font, own := s.options.LangFonts[lang]
	path := s.options.FontPath
	index := s.options.FaceIndex
	single := s.options.SingleFontWeight
	pins := s.options.WeightFaces
	if own && strings.TrimSpace(font.Path) != "" {
		path = font.Path
		index = font.FaceIndex
		single = font.SingleFontWeight
		pins = font.WeightFaces
		if member >= 0 && member < len(font.Family) {
			path = font.Family[member].Path
			index = font.Family[member].FaceIndex
		}
	} else if member >= 0 && member < len(s.options.Family) {
		path = s.options.Family[member].Path
		index = s.options.Family[member].FaceIndex
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, 0, nil, err
	}
	parsed, err := sfntio.Parse(raw, index)
	if err != nil {
		return nil, false, 0, nil, err
	}
	pixel := false
	if len(parsed.Tables["head"]) >= 20 {
		pixel = binary.BigEndian.Uint16(parsed.Tables["head"][18:]) < 1000
	}
	prepared, err := s.ops.Prepare(s.ctx, raw, uint32(index), nil, s.options.ProcessOutlines)
	if err != nil {
		return nil, false, 0, nil, err
	}
	face, err := inventory.InspectFace(prepared)
	if err != nil {
		return nil, false, 0, nil, err
	}
	return face, pixel, single, pins, nil
}

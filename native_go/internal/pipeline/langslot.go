package pipeline

import (
	"fmt"
	"strconv"
	"strings"

	"hd2font/native/internal/inventory"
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
	s.langSources = map[string][]weightSource{}
	for lang, font := range s.options.LangFonts {
		if strings.TrimSpace(font.Path) == "" {
			continue
		}
		base, err := s.loadWeightSource(s.ctx, FontFace{font.Path, font.FaceIndex}, font.Axes)
		if err != nil {
			return fmt.Errorf("language %s font: %w", lang, err)
		}
		sources := []weightSource{base}
		faces := []*inventory.Face{base.face}
		for _, file := range font.Family {
			source, err := s.loadWeightSource(s.ctx, file, nil)
			if err != nil {
				return fmt.Errorf("language %s font: %w", lang, err)
			}
			sources = append(sources, source)
			faces = append(faces, source.face)
		}
		s.langSources[lang] = sources
		coverage := *base.face
		coverage.Chars = unionFaces(faces...)
		s.langFace[lang] = &coverage
	}
	return nil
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
			key := r.Archive + "/" + face.Digest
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
			use := SlotUse{ID: id, Language: lang, Tier: tier, Source: source, Kept: kept, Label: label}
			if kept {
				s.report.SlotUses = append(s.report.SlotUses, use)
				continue
			}
			sources, anchor, pins, rawRows := s.sources, s.options.SingleFontWeight, s.options.WeightFaces, s.options.RawWeights
			ownFont := s.langSources[lang] != nil
			if ownFont {
				font := s.options.LangFonts[lang]
				sources, anchor, pins, rawRows = s.langSources[lang], font.SingleFontWeight, font.WeightFaces, font.RawWeights
			}
			// Preserve the original game weight for legacy automatic selection.
			target := tier
			if !ownFont && s.options.SlotBind[id] == "" && !(len(s.sources) > 1 && s.options.AssignedSources) {
				target = int(face.Weight)
			}
			plan := s.planWeight(sources, target, anchor, pins, rawRows, member)
			use.FontName, use.Method = plan.source.face.Name, plan.method
			s.report.SlotUses = append(s.report.SlotUses, use)
			if !ownFont && member < 0 && target == int(face.Weight) {
				continue
			}
			if err := s.overrideSlot(r.Archive, face, plan, sources, target); err != nil {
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

func (s *buildState) overrideSlot(archive string, original *inventory.Face, plan sourcePlan, sources []weightSource, target int) error {
	styled, _, err := s.renderWeight(s.ctx, plan)
	if err != nil {
		return err
	}
	var family []*inventory.Face
	for _, other := range sources {
		family = append(family, other.face)
	}
	fallbacks := familyFallbacks(family, plan.source.face, target)
	var parts [][]byte
	for _, other := range fallbacks {
		parts = append(parts, other.Data)
	}
	if s.slotFallbacks == nil {
		s.slotFallbacks = map[string][]*inventory.Face{}
	}
	key := archive + "/" + original.Digest
	s.slotFallbacks[key] = fallbacks
	merged, err := s.ops.Merge(s.ctx, styled.Data, parts)
	if err != nil {
		return err
	}
	ttf := original.Format == "ttf"
	converted, metrics, err := s.ops.Conform(s.ctx, merged, ttf, original.UPM, styled.Data, s.options.ProcessOutlines)
	if err != nil {
		return err
	}
	registered, err := s.ops.Register(converted, original.Data)
	if err != nil {
		return err
	}
	required := unionFaces(append([]*inventory.Face{styled}, fallbacks...)...)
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
	s.slotStyled[key] = styled
	s.slotRepl[key] = replacement{data: registered, metrics: metrics, required: required}
	return nil
}

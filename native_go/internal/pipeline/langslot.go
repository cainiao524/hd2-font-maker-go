package pipeline

import (
	"context"
	"fmt"
	"maps"
	"slices"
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

// SlotFontBinding uses the full imported list (base=0). Old face:N values
// still index extras and always keep the design as drawn.
func SlotFontBinding(value string) (index int, raw, ok bool) {
	prefix, n, found := strings.Cut(value, ":")
	if !found || (prefix != "adapt" && prefix != "raw") {
		return 0, false, false
	}
	i, err := strconv.Atoi(n)
	if err != nil || i < 0 {
		return 0, false, false
	}
	return i, prefix == "raw", true
}

// Direct imports must remain available even if automatic matching is off or
// the primary is variable. Disabled languages and kept slots need no source.
func NeedsSlotMembers(bind map[string]string, keep map[string]bool, languages []string) bool {
	groups, _ := inventory.ResourceGroups(languages)
	for slot, value := range bind {
		lang, _, _ := strings.Cut(slot, ".")
		if _, _, ok := SlotFontBinding(value); ok && !keep[slot] && slices.Contains(groups, lang) {
			return true
		}
	}
	return false
}

// Remap full-list direct bindings after deduplicating source bytes. The
// legacy face:N namespace is separate and retains its historical semantics.
func RemapImportedSlots(bind map[string]string, indices []int) map[string]string {
	result := maps.Clone(bind)
	for slot, value := range bind {
		i, raw, ok := SlotFontBinding(value)
		if !ok || i >= len(indices) {
			continue
		}
		prefix := "adapt:"
		if raw {
			prefix = "raw:"
		}
		result[slot] = prefix + strconv.Itoa(indices[i])
	}
	return result
}

// ResolveSlot is shared by export and preview. originalWeight=0 means the
// game font hasn't been read; use the known role tier in that case.
func ResolveSlot(bind map[string]string, keep map[string]bool, slot string, originalWeight int, own, assigned bool, count int) (target, index int, raw, kept bool) {
	target, legacy, kept := SlotChoice(bind, keep, slot, originalWeight)
	if kept {
		return 0, -1, false, true
	}
	if i, r, ok := SlotFontBinding(bind[slot]); ok {
		if i < count {
			return target, i, r, false
		}
		return target, -1, false, false
	}
	if legacy >= 0 {
		i := 0
		if legacy < count-1 {
			i = legacy + 1
		}
		return target, i, true, false
	}
	if !own && !assigned && bind[slot] == "" && originalWeight > 0 {
		target = originalWeight
	}
	return target, -1, false, false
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
	groups, _ := inventory.ResourceGroups(s.options.Languages)
	for lang, font := range s.options.LangFonts {
		if strings.TrimSpace(font.Path) == "" || !slices.Contains(groups, lang) && !(lang == "sc" && s.options.CompleteSC) {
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
	var jobs []func(context.Context) (slotResult, error)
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
			_, _, importedDirect := SlotFontBinding(s.options.SlotBind[id])
			if font := s.options.LangFonts[lang]; !importedDirect && strings.TrimSpace(font.Path) != "" {
				source = "language:" + lang
			}
			label := slotLabel(s.options.MatchWeights, kept, source != "main", tier, member)
			use := SlotUse{ID: id, Language: lang, Tier: tier, Source: source, Kept: kept, Label: label}
			if kept {
				s.report.SlotUses = append(s.report.SlotUses, use)
				continue
			}
			sources, anchor, pins, rawRows := s.sources, s.options.SingleFontWeight, s.options.WeightFaces, s.options.RawWeights
			ownFont := !importedDirect && s.langSources[lang] != nil
			if ownFont {
				font := s.options.LangFonts[lang]
				sources, anchor, pins, rawRows = s.langSources[lang], font.SingleFontWeight, font.WeightFaces, font.RawWeights
			}
			target, direct, raw, _ := ResolveSlot(s.options.SlotBind, s.options.SlotKeep, id, int(face.Weight), ownFont, len(s.sources) > 1 && s.options.AssignedSources, len(sources))
			if _, _, ok := SlotFontBinding(s.options.SlotBind[id]); ok {
				use.Label = s.options.SlotBind[id]
			}
			plan := s.planWeight(sources, target, anchor, pins, rawRows, direct, raw)
			use.FontName, use.Method = plan.source.face.Name, plan.method
			s.report.SlotUses = append(s.report.SlotUses, use)
			if !ownFont && direct < 0 && target == int(face.Weight) {
				continue
			}
			jobs = append(jobs, func(ctx context.Context) (slotResult, error) {
				return s.overrideSlot(ctx, r.Archive, face, plan, sources, target, ownFont)
			})
		}
	}
	results, err := runJobs(s.ctx, jobs, s.options.Workers, s.stage("Preparing language fonts"))
	if err != nil {
		return err
	}
	for _, r := range results {
		s.slotStyled[r.key], s.slotRepl[r.key] = r.styled, r.replacement
		if s.slotFallbacks == nil {
			s.slotFallbacks = map[string][]*inventory.Face{}
		}
		s.slotFallbacks[r.key] = r.fallbacks
		s.noteEmpty(r.name, r.empty)
	}
	return nil
}

func (s *buildState) wouldConsider(archive, kind string, face *inventory.Face) bool {
	if face == nil || protectedBaked(archive, kind) {
		return false
	}
	switch {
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

type slotResult struct {
	key, name   string
	styled      *inventory.Face
	fallbacks   []*inventory.Face
	replacement replacement
	empty       []rune
}

// overrideSlot draws one game slot with its own choice of imported font. With
// own, sources are only the language's fonts, and the other imported ones lend
// the characters those lack.
func (s *buildState) overrideSlot(ctx context.Context, archive string, original *inventory.Face, plan sourcePlan, sources []weightSource, target int, own bool) (slotResult, error) {
	result := slotResult{key: archive + "/" + original.Digest, name: original.Name}
	styled, _, err := s.renderWeight(ctx, plan)
	if err != nil {
		return result, err
	}
	fit, err := s.fitToGame(ctx, styled, original)
	if err != nil {
		return result, err
	}
	styled = fit.face
	var family []*inventory.Face
	for _, other := range sources {
		family = append(family, other.face)
	}
	siblings := familyFallbacks(family, plan.source.face, target)
	var lent []*inventory.Face
	if own {
		if lent, err = s.lend(ctx, family, original, target, nil); err != nil {
			return result, err
		}
	}
	// The sheets take everything; they have no such limit as a font's.
	result.styled, result.fallbacks = styled, slices.Concat(siblings, lent)
	// The runtime font must still cover the game's original characters when
	// a language or slot chooses an imported face with incomplete coverage.
	game := atlasOriginals(s.inv, archive, slotGroup(archive, original), original.Group == "sc" || original.Group == "tc")
	slices.SortStableFunc(game, func(a, b *inventory.Face) int {
		return distance(int(a.Weight), int(original.Weight)) - distance(int(b.Weight), int(original.Weight))
	})
	merged, required, err := s.mergeFirst(ctx, styled,
		func() ([]*inventory.Face, error) { return slices.Concat(siblings, lent, game), nil },
		func() ([]*inventory.Face, error) {
			if own {
				return slices.Concat(siblings, game), nil
			}
			lent, err := s.lend(ctx, []*inventory.Face{plan.source.face}, original, target, nil)
			return append(lent, game...), err
		},
		func() ([]*inventory.Face, error) { return game, nil })
	if err != nil {
		return result, err
	}
	lines, _ := lineLayout(styled, original)
	converted, metrics, err := s.ops.Conform(ctx, merged, original.Format == "ttf", original.UPM, lines, s.options.ProcessOutlines)
	if err != nil {
		return result, err
	}
	registered, err := s.ops.Register(converted, original.Data)
	if err != nil {
		return result, err
	}
	if s.options.StripEmptyGlyphs {
		stripped, removed, err := stripEmptyGlyphs(registered)
		if err != nil {
			return result, err
		}
		if len(removed) > 0 {
			registered, result.empty = stripped, removed
			required = withoutRunes(required, removed)
		}
	}
	result.replacement = replacement{data: registered, metrics: metrics, required: required}
	return result, nil
}

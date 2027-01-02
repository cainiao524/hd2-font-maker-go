package pipeline

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sort"
	"unicode"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/coverage"
	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

// lendable are the characters one imported font may lend another: everyday ones
// of every language. Whole CJK fonts merged together would pass the 65,535
// glyphs a font can hold.
func (s *buildState) lendable() (map[rune]bool, error) {
	chinese, err := chineseUIKeys(s.inv)
	if err != nil {
		return nil, err
	}
	out := make(map[rune]bool, 20000)
	for _, cp := range chinese {
		out[rune(cp)] = true
	}
	for _, set := range [][]rune{coverage.Everyday(), coverage.ForLanguage("sc"), coverage.ForLanguage("tc"), coverage.ForLanguage("jp"), coverage.ForLanguage("ko"), cyrillic66()} {
		for _, cp := range set {
			out[cp] = true
		}
	}
	for cp := rune(0x20); cp < 0x7F; cp++ {
		out[cp] = true
	}
	return out, nil
}

// lend uses the runtime set unless a sheet requests more characters. Each
// wider piece also gets the glyphs FitToGame measures: the slot's own font or
// an earlier piece usually has them already.
func (s *buildState) lend(ctx context.Context, own []*inventory.Face, original *inventory.Face, target int, extra map[rune]bool) ([]*inventory.Face, error) {
	imports := s.sources
	if extra != nil {
		imports = s.sheetImports()
	}
	var others []weightSource
	for _, src := range imports {
		if !slices.ContainsFunc(own, func(face *inventory.Face) bool { return face.Digest == src.face.Digest }) {
			others = append(others, src)
		}
	}
	if len(others) == 0 {
		return nil, nil
	}
	sort.SliceStable(others, func(i, j int) bool {
		return others[i].distanceTo(target) < others[j].distanceTo(target)
	})
	wanted, err := s.lendable()
	if err != nil {
		return nil, err
	}
	maps.Copy(wanted, extra)
	for cp := range wanted {
		if slices.ContainsFunc(own, func(face *inventory.Face) bool { return faceDraws(face, cp) }) {
			delete(wanted, cp)
		}
	}
	var out []*inventory.Face
	for _, src := range others {
		var chars []rune
		var added map[rune]struct{}
		if extra != nil {
			added = make(map[rune]struct{})
		}
		for cp := range wanted {
			if faceDraws(src.face, cp) {
				chars = append(chars, cp)
				if extra[cp] {
					added[cp] = struct{}{}
				}
				delete(wanted, cp)
			}
		}
		if len(chars) == 0 || extra != nil && len(added) == 0 {
			continue
		}
		if extra != nil {
			for _, cp := range fontcore.SizeSample {
				if faceDraws(src.face, cp) {
					chars = append(chars, cp)
				}
			}
		}
		slices.Sort(chars)
		chars = slices.Compact(chars)
		face, err := s.lentPiece(ctx, src, chars, original, target)
		if err != nil {
			return nil, err
		}
		if extra != nil {
			// The sizing samples must not take over existing assignments.
			piece := *face
			piece.Chars = added
			face = &piece
		}
		out = append(out, face)
	}
	return out, nil
}

// Language-specific imports may also lend to other sheets. Keep tie breaks
// stable when several faces are equally close to the requested weight.
func (s *buildState) sheetImports() []weightSource {
	imports := slices.Clone(s.sources)
	for _, lang := range slices.Sorted(maps.Keys(s.langSources)) {
		imports = append(imports, s.langSources[lang]...)
	}
	return imports
}

// Reserve space for the original keys and all the slot's own characters
// before preparing any additional borrowed outlines.
func (s *buildState) extendSheet(use inventory.AtlasSelection, keys []uint32, fallbacks []*inventory.Face) ([]uint32, []*inventory.Face, error) {
	group, language := s.slotImports(use.Archive, use.Template)
	extra, split := sheetKeys(keys, group, s.sheetImports())
	room := max(0, atlas.BC7LendLimit-len(keys)-split)
	extra = extra[:min(len(extra), split+room)]
	wanted := make(map[rune]bool, len(extra)-split)
	for _, cp := range extra[split:] {
		// A runtime piece can already contain characters beyond this
		// sheet's everyday list. Reuse those without preparing them again.
		if !slices.ContainsFunc(fallbacks, func(face *inventory.Face) bool { return faceDraws(face, rune(cp)) }) {
			wanted[rune(cp)] = true
		}
	}
	if len(wanted) == 0 {
		return extra, nil, nil
	}
	slot := s.slotID(use.Archive, use.Template)
	target, _, _, _ := ResolveSlot(s.options.SlotBind, s.options.SlotKeep, slot, int(use.Template.Weight),
		language, len(s.sources) > 1 && s.options.AssignedSources, len(group))
	var own []*inventory.Face
	for _, src := range group {
		own = append(own, src.face)
	}
	lent, err := s.lend(s.ctx, own, use.Template, target, wanted)
	return extra, lent, err
}

// sheetKeys extends the existing priority list one tier at a time. Numeric
// order puts the BMP before supplementary planes within each tier.
func sheetKeys(wanted []uint32, own, others []weightSource) (extra []uint32, ownCount int) {
	seen := make(map[uint32]bool, len(wanted))
	for _, cp := range wanted {
		seen[cp] = true
	}
	add := func(group []weightSource) {
		start := len(extra)
		for _, source := range group {
			face := source.face
			blank := emptyIDs(face)
			for cp := range face.Chars {
				// IsGraphic excludes private use. Even spaces need ink here.
				if seen[uint32(cp)] || !unicode.IsGraphic(cp) || blank[face.Cmap[cp]] {
					continue
				}
				seen[uint32(cp)] = true
				extra = append(extra, uint32(cp))
			}
		}
		slices.Sort(extra[start:])
	}
	add(own)
	ownCount = len(extra)
	add(others)
	return extra, ownCount
}

// distanceTo is how far from target the source's nearest own weight is.
func (src weightSource) distanceTo(target int) int {
	for _, axis := range src.axes {
		if axis.Tag == "wght" {
			return distance(max(int(axis.Min), min(int(axis.Max), target)), target)
		}
	}
	return distance(int(src.weight), target)
}

func (s *buildState) lentPiece(ctx context.Context, src weightSource, chars []rune, original *inventory.Face, target int) (*inventory.Face, error) {
	key := jobKey(src.identity, src.coords, chars, original.Digest, target)
	s.loading.Lock()
	face := s.lent[key]
	s.loading.Unlock()
	if face != nil {
		return face, nil
	}
	piece := func(of *inventory.Face) (*inventory.Face, error) {
		data, err := s.ops.Subset(ctx, of.Data, chars)
		if err != nil {
			return nil, err
		}
		return inventory.InspectFace(data)
	}
	plan := s.planWeight([]weightSource{src}, target, inventory.WeightRow(int(src.weight)), nil, nil, -1, false)
	var err error
	if !plan.instance {
		// Thickening a piece is far quicker than thickening the whole font.
		if plan.source.face, err = piece(src.face); err != nil {
			return nil, err
		}
	}
	if face, _, err = s.renderWeight(ctx, plan); err != nil {
		return nil, err
	}
	if plan.instance {
		if face, err = piece(face); err != nil {
			return nil, err
		}
	}
	fit, err := s.fitToGame(ctx, face, original)
	if err != nil {
		return nil, err
	}
	s.loading.Lock()
	defer s.loading.Unlock()
	if s.lent == nil {
		s.lent = map[string]*inventory.Face{}
	}
	s.lent[key] = fit.face
	return fit.face, nil
}

// mergeFirst merges into custom the first list of fallbacks that fits in one
// font, and returns the characters the result must have. Lists go from the most
// complete to the least.
func (s *buildState) mergeFirst(ctx context.Context, custom *inventory.Face, lists ...func() ([]*inventory.Face, error)) ([]byte, map[rune]struct{}, error) {
	for i, list := range lists {
		last := i == len(lists)-1
		fallbacks, err := list()
		if err != nil {
			return nil, nil, err
		}
		required := unionFaces(append([]*inventory.Face{custom}, fallbacks...)...)
		if len(required) >= 65535 && !last {
			continue
		}
		parts := make([][]byte, len(fallbacks))
		for i, f := range fallbacks {
			parts[i] = f.Data
		}
		data, err := s.ops.Merge(ctx, custom.Data, parts)
		if errors.Is(err, sfntio.ErrFull) && !last {
			continue
		}
		return data, required, err
	}
	return nil, nil, sfntio.ErrFull
}

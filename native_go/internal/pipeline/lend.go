package pipeline

import (
	"context"
	"errors"
	"slices"
	"sort"

	"hd2font/native/internal/coverage"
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

// lend returns what the other imported fonts add to own, the faces a slot
// already draws with: each lendable character own lacks, once, from the font
// nearest in weight, then in import order. The pieces are styled for target and
// fitted to original like the slot's own font.
func (s *buildState) lend(ctx context.Context, own []*inventory.Face, original *inventory.Face, target int) ([]*inventory.Face, error) {
	var others []weightSource
	for _, src := range s.sources {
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
	for cp := range wanted {
		if slices.ContainsFunc(own, func(face *inventory.Face) bool { return faceDraws(face, cp) }) {
			delete(wanted, cp)
		}
	}
	var out []*inventory.Face
	for _, src := range others {
		var chars []rune
		for cp := range wanted {
			if faceDraws(src.face, cp) {
				chars = append(chars, cp)
				delete(wanted, cp)
			}
		}
		if len(chars) == 0 {
			continue
		}
		slices.Sort(chars)
		face, err := s.lentPiece(ctx, src, chars, original, target)
		if err != nil {
			return nil, err
		}
		out = append(out, face)
	}
	return out, nil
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

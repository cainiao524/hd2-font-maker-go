package pipeline

import (
	"context"
	"encoding/binary"
	"fmt"
	"sort"

	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

type weightSource struct {
	face     *inventory.Face
	identity string
	weight   uint16
	pixel    bool
	index    int
	raw      []byte // Needed only to instantiate variable faces at another coordinate.
	axes     []axis
	coords   map[string]float32
}

func newWeightSource(face *inventory.Face, raw []byte, index int, weight uint16, pixel bool, axes []axis, coords map[string]float32) weightSource {
	identity := fmt.Sprintf("%s#%d", inventory.Digest(raw), index)
	if len(axes) == 0 {
		raw = nil
	}
	return weightSource{face: face, identity: identity, weight: weight, pixel: pixel, index: index, raw: raw, axes: axes, coords: coords}
}

func loadKey(file FontFace, coords map[string]float32) string {
	if len(coords) == 0 {
		coords = nil
	}
	return jobKey(file.Path, file.FaceIndex, coords)
}

// loadWeightSource prepares an imported face. The language groups choose from
// the same files as the global one, so each is prepared once.
func (s *buildState) loadWeightSource(ctx context.Context, file FontFace, coords map[string]float32) (weightSource, error) {
	key := loadKey(file, coords)
	s.loading.Lock()
	src, ok := s.loaded[key]
	s.loading.Unlock()
	if ok {
		return src, nil
	}
	src, err := s.prepareWeightSource(ctx, file, coords)
	if err == nil {
		s.loading.Lock()
		if s.loaded == nil {
			s.loaded = map[string]weightSource{}
		}
		s.loaded[key] = src
		s.loading.Unlock()
	}
	return src, err
}

func (s *buildState) prepareWeightSource(ctx context.Context, file FontFace, coords map[string]float32) (weightSource, error) {
	raw, err := s.readFont(ctx, file.Path)
	if err != nil {
		return weightSource{}, err
	}
	parsed, err := sfntio.Parse(raw, file.FaceIndex)
	if err != nil {
		return weightSource{}, err
	}
	head := parsed.Tables["head"]
	pixel := len(head) >= 20 && binary.BigEndian.Uint16(head[18:]) < 1000
	style, err := inventory.DescribeStyle(raw, file.FaceIndex)
	if err != nil {
		return weightSource{}, err
	}
	axes, err := s.ops.Axes(raw, file.FaceIndex)
	if err != nil {
		return weightSource{}, err
	}
	data, err := s.ops.Prepare(ctx, raw, uint32(file.FaceIndex), coords, s.options.ProcessOutlines)
	if err != nil {
		return weightSource{}, fmt.Errorf("font %s#%d: %w", file.Path, file.FaceIndex, err)
	}
	face, err := inventory.InspectFace(data)
	if err != nil {
		return weightSource{}, err
	}
	return newWeightSource(face, raw, file.FaceIndex, style.Weight, pixel, axes, coords), nil
}

func (s *buildState) prepareFamily() error {
	var jobs []func(context.Context) (weightSource, error)
	for _, file := range s.options.Family {
		jobs = append(jobs, func(ctx context.Context) (weightSource, error) {
			return s.loadWeightSource(ctx, file, nil)
		})
	}
	others, err := runJobs(s.ctx, jobs, s.options.Workers, s.stage("Preparing imported faces"))
	if err != nil {
		return err
	}
	all := append(s.sources, others...)
	keys := make([]string, len(all))
	for i, src := range all {
		keys[i] = src.identity
	}
	keep, pins := inventory.UniqueFaces(keys, s.options.WeightFaces)
	s.options.WeightFaces = pins
	if len(keep) != len(keys) {
		_, indices := inventory.FaceIndexes(keys)
		s.options.SlotBind = RemapImportedSlots(s.options.SlotBind, indices)
	}
	s.sources = nil
	for _, index := range keep {
		s.sources = append(s.sources, all[index])
		s.family = append(s.family, all[index].face)
	}
	if len(s.family) > 1 {
		for _, face := range s.family {
			s.report.FamilyFaces = append(s.report.FamilyFaces, fmt.Sprintf("%s (%d)", face.Name, face.Weight))
		}
	}
	return nil
}

type sourcePlan struct {
	source   weightSource
	emphasis int
	method   string
	coords   map[string]float32
	instance bool
}

func (s *buildState) planWeight(sources []weightSource, target, anchor int, pins map[int]int, rawRows map[int]bool, direct int, slotRaw bool) sourcePlan {
	weights := make([]uint16, len(sources))
	for i, src := range sources {
		weights[i] = src.weight
	}
	row := inventory.WeightRow(target)
	index, emphasis, method, asDrawn := inventory.ResolveSlotWeight(weights, pins, target, anchor, s.options.MatchWeights, rawRows[row], len(sources[0].axes) > 0, direct, slotRaw)
	if direct >= 0 && slotRaw {
		method = "authored_static"
	}
	src := sources[index]
	plan := sourcePlan{source: src, emphasis: emphasis, method: method, coords: cloneAxes(src.coords)}
	if len(src.axes) != 0 && emphasis == 0 {
		plan.method = "native_variable"
	}
	if !s.options.MatchWeights || asDrawn {
		return plan
	}
	for _, axis := range src.axes {
		if axis.Tag != "wght" {
			continue
		}
		base, ok := plan.coords["wght"]
		if !ok {
			base = axis.Default
		}
		plan.coords["wght"] = inventory.WeightCoordinate(axis.Min, axis.Default, axis.Max, base, target, len(sources) > 1)
		plan.instance, plan.emphasis, plan.method = true, 0, "native_variable"
		break
	}
	return plan
}

func (s *buildState) renderWeight(ctx context.Context, plan sourcePlan) (*inventory.Face, int, error) {
	src := plan.source
	var data []byte
	var fallbacks int
	var err error
	switch {
	case plan.instance:
		data, err = s.ops.Prepare(ctx, src.raw, uint32(src.index), plan.coords, s.options.ProcessOutlines)
	case plan.emphasis != 0:
		data, fallbacks, err = s.ops.Style(ctx, src.face.Data, plan.emphasis, src.pixel, s.options.ProcessOutlines)
	default:
		return src.face, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	face, err := inventory.InspectFace(data)
	if err != nil {
		return nil, 0, err
	}
	return face, fallbacks, hasCoverage(face, src.face.Chars, "weight styling")
}

// familyFallbacks lists the family faces other than used, nearest weight first.
func familyFallbacks(family []*inventory.Face, used *inventory.Face, weight int) []*inventory.Face {
	var out []*inventory.Face
	for _, face := range family {
		if face.Digest != used.Digest {
			out = append(out, face)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return distance(int(out[i].Weight), weight) < distance(int(out[j].Weight), weight)
	})
	return out
}

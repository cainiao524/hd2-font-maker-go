package pipeline

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"hd2font/native/internal/inventory"
)

func (s *buildState) stage(label string) func(int, int) {
	return func(done, total int) { s.progress(fmt.Sprintf("%s %d/%d", label, done, total)) }
}

func mainTextGroup(group string) bool {
	switch group {
	case "sc", "tc", "latin", "jp", "ko":
		return true
	}
	return false
}

// fallbackKey names a fallback list: one per custom face, and in family mode
// one per target weight too, since family siblings are ordered by distance to it.
func (s *buildState) fallbackKey(original, custom *inventory.Face) string {
	if len(s.family) > 1 {
		return fmt.Sprintf("%s@%d", custom.Digest, original.Weight)
	}
	return custom.Digest
}

func (s *buildState) styles() error {
	type request struct {
		key    string
		weight int
		plan   sourcePlan
	}
	requests := make([]request, len(s.templates))
	indices := make(map[string]int)
	type styledFace struct {
		face      *inventory.Face
		fallbacks int
	}
	var jobs []func(context.Context) (styledFace, error)
	for i, original := range s.templates {
		weight := int(original.Weight)
		plan := s.planWeight(s.sources, weight, s.options.SingleFontWeight, s.options.WeightFaces, s.options.RawWeights, -1, false)
		r := request{weight: weight, plan: plan, key: jobKey(plan.source.identity, plan.coords, plan.instance, plan.emphasis, plan.source.pixel)}
		requests[i] = r
		if _, ok := indices[r.key]; ok {
			continue
		}
		indices[r.key] = len(jobs)
		jobs = append(jobs, func(ctx context.Context) (styledFace, error) {
			face, fallbacks, err := s.renderWeight(ctx, plan)
			return styledFace{face, fallbacks}, err
		})
	}
	results, err := runJobs(s.ctx, jobs, s.options.Workers, s.stage("Preparing font weights"))
	if err != nil {
		return err
	}
	s.report.Performance["unique_styles"] = len(jobs)
	// An oversized font is fitted to each game font in turn.
	fitIDs := make(map[string]int)
	fits := make([]int, len(s.templates))
	var fitJobs []func(context.Context) (fittedFace, error)
	for i, original := range s.templates {
		styled := results[indices[requests[i].key]].face
		key := styled.Digest + "|" + original.Digest
		id, ok := fitIDs[key]
		if !ok {
			id = len(fitJobs)
			fitIDs[key] = id
			fitJobs = append(fitJobs, func(ctx context.Context) (fittedFace, error) {
				return s.fitToGame(ctx, styled, original)
			})
		}
		fits[i] = id
	}
	fitted, err := runJobs(s.ctx, fitJobs, s.options.Workers, s.stage("Fitting glyph size"))
	if err != nil {
		return err
	}
	styleWeight := make(map[string]int)
	mode := "uniform"
	if s.options.MatchWeights {
		mode = "game"
	}
	seenStyle := map[string]bool{}
	totalFallbacks := 0
	for i, original := range s.templates {
		r := requests[i]
		styled := results[indices[r.key]]
		fit := fitted[fits[i]]
		face := fit.face
		s.styled[original.Digest] = face
		styleWeight[s.fallbackKey(original, face)] = r.weight
		if !seenStyle[r.key] {
			seenStyle[r.key] = true
			totalFallbacks += styled.fallbacks
		}
		s.report.StyleAdaptation = append(s.report.StyleAdaptation, StyleReport{
			TargetWeight: r.weight, Method: r.plan.method, Axes: r.plan.coords, Mode: mode,
			ProcessOutlines: s.options.ProcessOutlines, PixelGrid: r.plan.source.pixel,
			SourceSHA256: face.Digest, SourceName: face.Name,
			OriginalName: original.Name, OriginalSHA256: original.Digest, Group: original.Group,
			SyntheticFallbacks: styled.fallbacks, LetterScale: reportedScale(fit.fit.Letters), HanziScale: reportedScale(fit.fit.Hanzi),
			KeptStroke: r.plan.method == "synthetic_reduction" && styled.face.Digest == r.plan.source.face.Digest,
		})
	}
	s.report.Performance["synthetic_fallbacks"] = totalFallbacks
	chinese := append(append([]*inventory.Face{}, s.inv.Groups["sc"]...), s.inv.Groups["tc"]...)
	seen := make(map[string]map[string]bool)
	for _, original := range s.templates {
		digest := s.fallbackKey(original, s.styled[original.Digest])
		if seen[digest] == nil {
			seen[digest] = make(map[string]bool)
		}
		sources := append([]*inventory.Face{}, s.inv.Groups[original.Group]...)
		if original.Group == "sc" || original.Group == "tc" {
			sources = append(sources, chinese...)
		}
		for _, f := range sources {
			if !seen[digest][f.Digest] {
				seen[digest][f.Digest] = true
				s.fallbacks[digest] = append(s.fallbacks[digest], f)
			}
		}
	}
	for digest, sources := range s.fallbacks {
		sort.SliceStable(sources, func(i, j int) bool {
			return distance(int(sources[i].Weight), styleWeight[digest]) < distance(int(sources[j].Weight), styleWeight[digest])
		})
	}
	// Glyphs a family face lacks come from its siblings before the game's.
	prefixed := make(map[string]bool)
	for i, original := range s.templates {
		r := requests[i]
		digest := s.fallbackKey(original, s.styled[original.Digest])
		if len(s.family) < 2 || prefixed[digest] || isCJKGroup(original.Group) && len(s.langSources[original.Group]) > 0 {
			continue // a language with its own fonts borrows from the others in applyLanguageSlots
		}
		prefixed[digest] = true
		s.fallbacks[digest] = append(familyFallbacks(s.family, r.plan.source.face, r.weight), s.fallbacks[digest]...)
	}
	return nil
}

func distance(a, b int) int {
	if a < b {
		return b - a
	}
	return a - b
}

func (s *buildState) fonts() error {
	started := time.Now()
	type mergeResult struct {
		data     []byte
		required map[rune]struct{}
		face     *inventory.Face
	}
	mergeIDs := make(map[string]int)
	templateMerge := make(map[string]int)
	var mergeJobs []func(context.Context) (mergeResult, error)
	for _, original := range s.templates {
		custom := s.styled[original.Digest]
		fallbacks := s.fallbacks[s.fallbackKey(original, custom)]
		ids := make([]string, len(fallbacks))
		for i, f := range fallbacks {
			ids[i] = f.Digest
		}
		key := jobKey(custom.Digest, ids)
		i, ok := mergeIDs[key]
		if !ok {
			i = len(mergeJobs)
			mergeIDs[key] = i
			mergeJobs = append(mergeJobs, func(ctx context.Context) (mergeResult, error) {
				game := slices.DeleteFunc(slices.Clone(fallbacks), func(f *inventory.Face) bool { return slices.Contains(s.family, f) })
				lists := []func() ([]*inventory.Face, error){func() ([]*inventory.Face, error) { return fallbacks, nil }}
				if len(game) < len(fallbacks) {
					lists = append(lists, func() ([]*inventory.Face, error) {
						lent, err := s.lend(ctx, []*inventory.Face{custom}, original, int(original.Weight), nil)
						return append(lent, game...), err
					}, func() ([]*inventory.Face, error) { return game, nil })
				}
				data, required, err := s.mergeFirst(ctx, custom, lists...)
				if err != nil {
					return mergeResult{}, err
				}
				face, err := inventory.InspectFace(data)
				if err != nil {
					return mergeResult{}, err
				}
				if err = hasCoverage(face, required, "fallback merge"); err != nil {
					return mergeResult{}, err
				}
				return mergeResult{data, required, face}, nil
			})
		}
		templateMerge[original.Digest] = i
	}
	merged, err := runJobs(s.ctx, mergeJobs, s.options.Workers, s.stage("Merging full font repertoires"))
	if err != nil {
		return err
	}
	s.merged = make(map[string]*inventory.Face, len(s.templates))
	for _, original := range s.templates {
		s.merged[original.Digest] = merged[templateMerge[original.Digest]].face
	}
	s.report.Performance["unique_merges"] = len(mergeJobs)
	s.report.Performance["merge_seconds"] = time.Since(started).Seconds()
	started = time.Now()
	conversionIDs := make(map[string]int)
	templateConversion := make(map[string]int)
	var conversionJobs []func(context.Context) (replacement, error)
	for _, original := range s.templates {
		m := merged[templateMerge[original.Digest]]
		layout := s.styled[original.Digest]
		lines, linesKey := lineLayout(layout, original)
		key := jobKey(m.face.Digest, original.Format, original.UPM, linesKey, s.options.ProcessOutlines)
		i, ok := conversionIDs[key]
		if !ok {
			i = len(conversionJobs)
			conversionIDs[key] = i
			conversionJobs = append(conversionJobs, func(ctx context.Context) (replacement, error) {
				data, metrics, err := s.ops.Conform(ctx, m.data, original.Format == "ttf", original.UPM, lines, s.options.ProcessOutlines)
				if err != nil {
					return replacement{}, err
				}
				for _, value := range metrics {
					if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
						return replacement{}, fmt.Errorf("non-finite runtime metrics")
					}
				}
				face, err := inventory.InspectFace(data)
				if err != nil {
					return replacement{}, err
				}
				if face.Format != original.Format || face.UPM != original.UPM {
					return replacement{}, fmt.Errorf("converted font profile differs from original %q", original.Name)
				}
				if err = hasCoverage(face, m.required, "format conversion"); err != nil {
					return replacement{}, err
				}
				return replacement{data, metrics, m.required}, nil
			})
		}
		templateConversion[original.Digest] = i
	}
	converted, err := runJobs(s.ctx, conversionJobs, s.options.Workers, s.stage("Conforming font formats"))
	if err != nil {
		return err
	}
	s.report.Performance["unique_conversions"] = len(conversionJobs)
	var cffProfiles []map[string]any
	for _, result := range converted {
		if len(result.data) >= 4 && string(result.data[:4]) == "OTTO" {
			digest := inventory.Digest(result.data)
			cffProfiles = append(cffProfiles, map[string]any{"output_sha256": digest, "after_bytes": len(result.data), "method": "v13-absolute-integer-grid-cff", "post_encoding_compression": false})
		}
	}
	sort.Slice(cffProfiles, func(i, j int) bool {
		return cffProfiles[i]["output_sha256"].(string) < cffProfiles[j]["output_sha256"].(string)
	})
	if len(cffProfiles) > 0 {
		s.report.LosslessCompression["cff_profiles"] = cffProfiles
	}
	s.report.Performance["format_compression_seconds"] = time.Since(started).Seconds()
	started = time.Now()
	for _, original := range s.templates {
		if err = s.ctx.Err(); err != nil {
			return err
		}
		converted := converted[templateConversion[original.Digest]]
		data, err := s.ops.Register(converted.data, original.Data)
		if err != nil {
			return err
		}
		face, err := inventory.InspectFace(data)
		if err != nil {
			return err
		}
		if err = hasCoverage(face, converted.required, "font registration"); err != nil {
			return err
		}
		if s.options.StripEmptyGlyphs {
			stripped, removed, err := stripEmptyGlyphs(data)
			if err != nil {
				return err
			}
			if len(removed) > 0 {
				data = stripped
				// Readback checks what the saved font must still map: the
				// stripped blanks are left out on purpose.
				converted.required = withoutRunes(converted.required, removed)
				s.noteEmpty(original.Name, removed)
			}
		}
		if face.Name != original.Name || face.Weight != original.Weight || face.Format != original.Format || face.UPM != original.UPM {
			return fmt.Errorf("registration changed original identity/profile %q", original.Name)
		}
		converted.data = data
		s.replacements[original.Digest] = converted
		s.report.FontReadback = append(s.report.FontReadback, FontVerification{original.Digest, inventory.Digest(data), len(s.base.Chars), len(converted.required), len(face.Chars), true, true, face.Format, face.UPM})
	}
	s.report.Performance["registration_seconds"] = time.Since(started).Seconds()
	s.report.Performance["unique_registrations"] = len(s.replacements)
	return nil
}

package pipeline

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"hd2font/native/internal/archiveio"
	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/release"
	"hd2font/native/internal/sfntio"
)

type replacement struct {
	data     []byte
	metrics  [3]float32
	required map[rune]struct{}
}
type buildState struct {
	checks        sync.Mutex // guards report.FontIssues
	ctx           context.Context
	inv           *inventory.Inventory
	ops           fontOps
	options       Options
	progress      func(string)
	work          string
	report        *Report
	base          *inventory.Face
	selected      map[string]inventory.Selection
	templates     []*inventory.Face
	styled        map[string]*inventory.Face
	merged        map[string]*inventory.Face
	fallbacks     map[string][]*inventory.Face
	replacements  map[string]replacement
	atlasUses     []inventory.AtlasSelection
	changes       map[string][]archiveio.Resource
	changed       map[string]*inventory.Resource
	family        []*inventory.Face // base first, then the prepared Options.Family faces
	sources       []weightSource
	langSources   map[string][]weightSource
	loaded        map[string]weightSource // by loadKey
	lent          map[string]*inventory.Face
	loading       sync.Mutex // guards loaded and lent
	langFace      map[string]*inventory.Face
	slotStyled    map[string]*inventory.Face
	slotFallbacks map[string][]*inventory.Face
	slotRepl      map[string]replacement
}

func build(ctx context.Context, inv *inventory.Inventory, ops fontOps, options Options, progress func(string), generate atlasGenerator) (*Report, error) {
	started := time.Now()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if inv == nil || len(inv.Faces) == 0 || ops == nil {
		return nil, fmt.Errorf("font inventory and native processor are required")
	}
	if options.FaceIndex < 0 || uint64(options.FaceIndex) > math.MaxUint32 {
		return nil, fmt.Errorf("invalid font face index")
	}
	if options.ZIPLevel < 0 || options.ZIPLevel > 9 {
		return nil, fmt.Errorf("ZIP level must be between 0 and 9")
	}
	if options.OutputZIP == "" || (options.FontPath == "" && !options.CompleteSC) {
		return nil, fmt.Errorf("font path and output ZIP are required")
	}
	var err error
	if options.FontPath != "" {
		options.FontPath, err = filepath.Abs(options.FontPath)
		if err != nil {
			return nil, err
		}
	}
	options.OutputZIP, err = filepath.Abs(options.OutputZIP)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(options.OutputZIP), ".zip") {
		return nil, fmt.Errorf("output must use a .zip extension")
	}
	if options.FontPath != "" && strings.EqualFold(options.FontPath, options.OutputZIP) {
		return nil, fmt.Errorf("output cannot replace the input font")
	}
	if inv.Catalog != nil {
		root := inv.Catalog.Data
		if strings.EqualFold(filepath.Base(root), "data") {
			root = filepath.Dir(root)
		}
		for _, path := range []string{options.OutputZIP, options.WorkDir} {
			if path != "" && within(root, path) {
				return nil, fmt.Errorf("output and work directories must be outside the game directory")
			}
		}
	}
	options.Workers = max(1, min(MaxWorkers, options.Workers))
	if options.Name = strings.TrimSpace(options.Name); options.Name == "" {
		options.Name = "HD2 Custom Fonts"
	}
	if progress == nil {
		progress = func(string) {}
	}
	work := ""
	if !options.MemoryOnly {
		if options.WorkDir != "" {
			if err = os.MkdirAll(options.WorkDir, 0700); err != nil {
				return nil, err
			}
		}
		work, err = os.MkdirTemp(options.WorkDir, "hd2-font-build-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(work)
	} else if _, err = os.Lstat(options.OutputZIP); err == nil {
		return nil, fmt.Errorf("output ZIP already exists; choose a new name: %s", filepath.Base(options.OutputZIP))
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	s := &buildState{ctx: ctx, inv: inv, ops: ops, options: options, progress: progress, work: work, styled: make(map[string]*inventory.Face), fallbacks: make(map[string][]*inventory.Face), replacements: make(map[string]replacement), changes: make(map[string][]archiveio.Resource), changed: make(map[string]*inventory.Resource), slotStyled: map[string]*inventory.Face{}, slotRepl: map[string]replacement{}}
	s.report = &Report{Tool: "HD2 Font Mod Generator", Version: release.Version, EngineProfile: "python-1.3.7-parity-v1", CreatedAt: time.Now().UTC().Format(time.RFC3339), Name: options.Name, Selections: []SelectionReport{}, Resources: []ResourceReport{}, Atlases: []AtlasReport{}, RuntimeSlots: []RuntimeReport{}, StyleAdaptation: []StyleReport{}, FontReadback: []FontVerification{}, FullReplacement: true, NoesisFamilyStylePreserved: true, Files: make(map[string]FileReport), Performance: map[string]any{"package_cache_hit": false, "cache_hits": 0, "cache_misses": 0, "style_workers": options.Workers, "merge_workers": options.Workers, "format_workers": options.Workers, "atlas_workers": options.Workers}, LosslessCompression: map[string]any{"cff_profiles": []any{}, "zip_deflate_level": options.ZIPLevel, "texture_bytes_unchanged": true, "resource_offset_aliasing": false}, Note: "Font resources and packaging verified offline; in-game rendering has not been verified. Fallback glyphs do not add game translations."}
	s.report.Performance["glyph_pipeline"] = "python-1.3.7-parity-v1"
	if options.FontPath == "" {
		return s.completeSimplified(generate)
	}
	progress("Preparing selected font")
	raw, err := s.readFont(ctx, options.FontPath)
	if err != nil {
		return nil, err
	}
	f, err := sfntio.Parse(raw, options.FaceIndex)
	if err != nil {
		return nil, err
	}
	if len(f.Tables["head"]) < 20 {
		return nil, fmt.Errorf("input font has no units-per-em field")
	}
	pixelGrid := binary.BigEndian.Uint16(f.Tables["head"][18:]) < 1000
	sourceData, err := f.Bytes()
	if err != nil {
		return nil, err
	}
	sourceFace, err := inventory.InspectFace(sourceData)
	if err != nil {
		return nil, err
	}
	axes, err := ops.Axes(raw, options.FaceIndex)
	if err != nil {
		return nil, err
	}
	prepared, err := ops.Prepare(ctx, raw, uint32(options.FaceIndex), cloneAxes(options.Axes), options.ProcessOutlines)
	if err != nil {
		return nil, err
	}
	s.base, err = inventory.InspectFace(prepared)
	if err != nil {
		return nil, err
	}
	if err = hasCoverage(s.base, sourceFace.Chars, "preparation"); err != nil {
		return nil, err
	}
	s.sources = []weightSource{newWeightSource(s.base, raw, options.FaceIndex, sourceFace.Weight, pixelGrid, axes, options.Axes)}
	s.loaded = map[string]weightSource{loadKey(FontFace{options.FontPath, options.FaceIndex}, options.Axes): s.sources[0]}
	if len(options.Family) > 0 && (options.AssignedSources || NeedsSlotMembers(options.SlotBind, options.SlotKeep, options.Languages) || (len(axes) == 0 && options.MatchWeights)) {
		if err = s.prepareFamily(); err != nil {
			return nil, err
		}
	}
	planned := s.base
	if len(s.family) > 1 {
		// A group only a sibling covers is still the custom family's to draw.
		union := *s.base
		union.Chars = unionFaces(s.family...)
		planned = &union
	}
	if err = s.inspectLanguageFonts(); err != nil {
		return nil, err
	}
	if len(s.langFace) > 0 {
		faces := []*inventory.Face{planned}
		for _, face := range s.langFace {
			faces = append(faces, face)
		}
		union := *planned
		union.Chars = unionFaces(faces...)
		planned = &union
	}
	s.selected, s.report.Coverage, err = inventory.LanguagePlan(inv, planned, options.FontPath, options.FaceIndex, options.Languages, options.IncludeSymbols || options.ReplaceEmoji)
	if err != nil {
		return nil, err
	}
	if _, ok := s.selected["ru"]; ok {
		for _, slot := range []string{"ru.header", "ru.medium"} {
			if s.slotKept(slot) {
				continue
			}
			sources := s.sources
			if _, _, direct := SlotFontBinding(options.SlotBind[slot]); !direct && len(s.langSources["ru"]) > 0 {
				sources = s.langSources["ru"]
			}
			var faces []*inventory.Face
			for _, source := range sources {
				faces = append(faces, source.face)
			}
			if missing := missingCyrillic(&inventory.Face{Chars: unionFaces(faces...)}); len(missing) > 0 {
				return nil, fmt.Errorf("russian font for %s is missing %d cyrillic characters, including %s", slot, len(missing), formatMissing(missing))
			}
		}
	}
	var groups []string
	for _, row := range s.report.Coverage {
		if row.Selected {
			groups = append(groups, row.Group)
			s.report.Selections = append(s.report.Selections, SelectionReport{row.Group, row.Label, s.base.Name, s.base.Digest, options.FaceIndex, options.ProcessOutlines, row.OriginalCharacters, row.CustomCharacters, len(s.base.Chars), row.OriginalFallbackCharacters})
		}
	}
	s.atlasUses, err = inv.SelectAtlases(groups)
	if err != nil {
		return nil, err
	}
	// A slot kept original keeps its baked sheet too, not only its font file.
	s.atlasUses = slices.DeleteFunc(s.atlasUses, func(use inventory.AtlasSelection) bool {
		return s.slotKept(s.slotID(use.Archive, use.Template))
	})
	seen := make(map[string]bool)
	add := func(face *inventory.Face) {
		if face == nil || seen[face.Digest] {
			return
		}
		if face.Group == "special" {
			if specialSelected(options, face.Name) {
				seen[face.Digest] = true
				s.templates = append(s.templates, face)
			}
			return
		}
		if _, ok := s.selected[face.Group]; ok {
			seen[face.Digest] = true
			s.templates = append(s.templates, face)
			return
		}
		for _, group := range groups {
			for _, member := range inv.Groups[group] {
				if member != nil && member.Digest == face.Digest {
					seen[face.Digest] = true
					s.templates = append(s.templates, face)
					return
				}
			}
		}
	}
	for _, r := range inv.Resources {
		for _, face := range r.Faces {
			add(face)
		}
	}
	for _, use := range s.atlasUses {
		add(use.Template)
	}
	if len(s.templates) == 0 {
		return nil, fmt.Errorf("language selection has no replaceable font resources")
	}
	stage := time.Now()
	s.report.Performance["preparation_seconds"] = stage.Sub(started).Seconds()
	if err = s.styles(); err != nil {
		return nil, err
	}
	s.report.Performance["style_seconds"] = time.Since(stage).Seconds()
	stage = time.Now()
	if err = s.fonts(); err != nil {
		return nil, err
	}
	if err = s.applyLanguageSlots(); err != nil {
		return nil, err
	}
	s.report.Performance["font_merge_seconds"] = time.Since(stage).Seconds()
	stage = time.Now()
	if err = s.fontResources(); err != nil {
		return nil, err
	}
	s.report.Performance["runtime_font_seconds"] = time.Since(stage).Seconds()
	stage = time.Now()
	if err = s.atlases(generate); err != nil {
		return nil, err
	}
	s.report.Performance["atlas_seconds"] = time.Since(stage).Seconds()
	if len(s.changes) == 0 {
		return nil, fmt.Errorf("selected plan produced no font replacements")
	}
	if err = s.packageOutput(); err != nil {
		return nil, err
	}
	s.report.Performance["total_seconds"] = time.Since(started).Seconds()
	progress("Font package complete: " + filepath.Base(options.OutputZIP))
	return s.report, nil
}

func within(root, path string) bool {
	root, _ = filepath.Abs(root)
	path, _ = filepath.Abs(path)
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func cloneAxes(source map[string]float32) map[string]float32 {
	m := make(map[string]float32, len(source))
	for k, v := range source {
		m[k] = v
	}
	return m
}
func jobKey(values ...any) string { data, _ := json.Marshal(values); return inventory.Digest(data) }

func hasCoverage(face *inventory.Face, required map[rune]struct{}, stage string) error {
	var missing []rune
	for cp := range required {
		if _, ok := face.Chars[cp]; !ok {
			missing = append(missing, cp)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i] < missing[j] })
	return fmt.Errorf("%s lost %d required codepoints (first: %U)", stage, len(missing), missing[:min(8, len(missing))])
}

func unionFaces(faces ...*inventory.Face) map[rune]struct{} {
	result := make(map[rune]struct{})
	for _, f := range faces {
		for cp := range f.Chars {
			result[cp] = struct{}{}
		}
	}
	return result
}

// Results retain job order even when independent native jobs finish out of order.
func runJobs[T any](ctx context.Context, jobs []func(context.Context) (T, error), workers int, progress func(int, int)) ([]T, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]T, len(jobs))
	if len(jobs) == 0 {
		return results, ctx.Err()
	}
	queue := make(chan int, len(jobs))
	for i := range jobs {
		queue <- i
	}
	close(queue)
	type event struct {
		index int
		value T
		err   error
	}
	events := make(chan event, max(1, workers))
	var wg sync.WaitGroup
	for range min(max(1, workers), len(jobs)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				if ctx.Err() != nil {
					return
				}
				value, err := jobs[i](ctx)
				events <- event{i, value, err}
				if err != nil {
					return
				}
			}
		}()
	}
	go func() { wg.Wait(); close(events) }()
	var first error
	done := 0
	for event := range events {
		if event.err != nil {
			if first == nil {
				first = event.err
				cancel()
			}
			continue
		}
		results[event.index] = event.value
		done++
		if progress != nil {
			progress(done, len(jobs))
		}
	}
	if first != nil {
		return nil, first
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (s *buildState) readFont(ctx context.Context, path string) ([]byte, error) {
	read := func(_ context.Context, path string) ([]byte, error) { return os.ReadFile(path) }
	if s.options.ReadFont != nil {
		read = s.options.ReadFont
	}
	data, err := read(ctx, path)
	if err != nil {
		return nil, err
	}
	// Advice only: a font that cannot be checked fails later with its reason.
	if issues, err := s.ops.Check(data, 0); err == nil && len(issues) > 0 {
		s.checks.Lock()
		defer s.checks.Unlock()
		if s.report.FontIssues == nil {
			s.report.FontIssues = map[string][]fontcore.Issue{}
		}
		s.report.FontIssues[filepath.Base(path)] = issues
	}
	return data, nil
}

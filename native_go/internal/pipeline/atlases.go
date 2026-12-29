package pipeline

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"unicode/utf8"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/coverage"
	"hd2font/native/internal/inventory"
)

type effectiveSource struct {
	face   *inventory.Face
	chars  []rune
	custom bool
}

type atlasJob struct {
	custom    *inventory.Face
	originals []*inventory.Face
	keys      []uint32
	optional  []uint32 // the keys to leave out if not all fit, most wanted first
	sources   []effectiveSource
	width     int
	height    int
	maxHeight int
	bc7       bool
}

type atlasOutput struct {
	result *atlas.Result
	pixels []byte
}

type atlasSourceKey struct {
	Digest     string `json:"digest"`
	Characters []rune `json:"characters"`
}

func sortedKeys(set map[uint32]bool) []uint32 {
	out := make([]uint32, 0, len(set))
	for cp := range set {
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// effectiveSources mirrors atlas.py: the styled custom face wins, then each
// fallback supplies only characters not already assigned by an earlier face.
func effectiveSources(custom *inventory.Face, originals []*inventory.Face, keys []uint32) []effectiveSource {
	remaining := map[rune]bool{'?': true}
	for _, cp := range keys {
		if cp != 0 && cp <= utf8.MaxRune && utf8.ValidRune(rune(cp)) {
			remaining[rune(cp)] = true
		}
	}
	seen := make(map[string]bool)
	var result []effectiveSource
	for _, face := range append([]*inventory.Face{custom}, originals...) {
		if seen[face.Digest] {
			continue
		}
		seen[face.Digest] = true
		var chars []rune
		for cp := range remaining {
			if faceDraws(face, cp) {
				chars = append(chars, cp)
				delete(remaining, cp)
			}
		}
		if len(chars) == 0 {
			continue
		}
		sort.Slice(chars, func(i, j int) bool { return chars[i] < chars[j] })
		result = append(result, effectiveSource{face, chars, face.Digest == custom.Digest})
	}
	return result
}

// latinProportionalPunctuation is fullwidth in CJK fonts and proportional in
// the game's Latin and Cyrillic faces: ‘’“”—–…·×°¢£¤¥.
var latinProportionalPunctuation = []rune{
	0x2018, 0x2019, 0x201C, 0x201D,
	0x2013, 0x2014, 0x2026,
	0x00B7, 0x00D7, 0x00B0,
	0x00A2, 0x00A3, 0x00A4, 0x00A5,
}

func userFaces(custom *inventory.Face, family []*inventory.Face) map[string]bool {
	user := map[string]bool{}
	if custom != nil {
		user[custom.Digest] = true
	}
	for _, face := range family {
		if face != nil {
			user[face.Digest] = true
		}
	}
	return user
}

func gameFaces(original []*inventory.Face, custom *inventory.Face, family []*inventory.Face) []*inventory.Face {
	user := userFaces(custom, family)
	var game []*inventory.Face
	for _, face := range original {
		if face != nil && !user[face.Digest] {
			game = append(game, face)
		}
	}
	return game
}

func fullwidthAdvance(face *inventory.Face, cp rune) bool {
	if face == nil || face.UnitsPerEm == 0 {
		return false
	}
	advance, ok := face.Advances[cp]
	if !ok {
		return false
	}
	return uint32(advance)*10 >= uint32(face.UnitsPerEm)*9
}

func containsRune(chars []rune, cp rune) bool {
	for _, c := range chars {
		if c == cp {
			return true
		}
	}
	return false
}

// preferGamePunctuation moves fullwidth user punctuation onto the game face
// that already draws it proportionally. A proportional user glyph is kept.
// A character the game faces do not have stays with the user font.
func preferGamePunctuation(sources []effectiveSource, game []*inventory.Face, user map[string]bool) []effectiveSource {
	for _, cp := range latinProportionalPunctuation {
		from := -1
		for i := range sources {
			if containsRune(sources[i].chars, cp) {
				from = i
				break
			}
		}
		if from < 0 || !user[sources[from].face.Digest] || !fullwidthAdvance(sources[from].face, cp) {
			continue
		}
		var dest *inventory.Face
		for _, face := range game {
			if faceDraws(face, cp) {
				dest = face
				break
			}
		}
		if dest == nil {
			continue
		}
		kept := make([]rune, 0, len(sources[from].chars)-1)
		for _, c := range sources[from].chars {
			if c != cp {
				kept = append(kept, c)
			}
		}
		sources[from].chars = kept
		placed := false
		for i := range sources {
			if sources[i].face.Digest == dest.Digest {
				sources[i].chars = append(sources[i].chars, cp)
				sort.Slice(sources[i].chars, func(a, b int) bool { return sources[i].chars[a] < sources[i].chars[b] })
				placed = true
				break
			}
		}
		if !placed {
			sources = append(sources, effectiveSource{face: dest, chars: []rune{cp}})
		}
	}
	out := make([]effectiveSource, 0, len(sources))
	for _, source := range sources {
		if len(source.chars) > 0 {
			out = append(out, source)
		}
	}
	return out
}

// applyUserSpaceToNBSP sets U+00A0's em advance to the user font's U+0020
// advance. CJK fonts often give no-break space a full em; the game's Latin
// and Cyrillic sheets use a space-width advance.
func applyUserSpaceToNBSP(glyphs map[rune]atlas.Glyph, user *inventory.Face) {
	glyph, ok := glyphs[0x00A0]
	if !ok || user == nil || user.UnitsPerEm == 0 {
		return
	}
	space, ok := user.Advances[' ']
	if !ok {
		return
	}
	glyph.Advance = float64(space) / float64(user.UnitsPerEm)
	glyphs[0x00A0] = glyph
}

func archiveKeys(baked []*inventory.Resource, extra []uint32) ([]uint32, error) {
	keys := make(map[uint32]bool)
	for _, r := range baked {
		row, err := atlas.GlyphKeys(r.Payload)
		if err != nil {
			return nil, err
		}
		for _, cp := range row {
			keys[cp] = true
		}
	}
	for _, cp := range extra {
		keys[cp] = true
	}
	return sortedKeys(keys), nil
}

func atlasOriginals(inv *inventory.Inventory, archive, group string, withChinese bool) []*inventory.Face {
	seen := make(map[string]bool)
	var original []*inventory.Face
	add := func(f *inventory.Face) {
		if f != nil && !seen[f.Digest] {
			seen[f.Digest] = true
			original = append(original, f)
		}
	}
	for _, r := range inv.Resources {
		if r.Archive != archive {
			continue
		}
		for _, f := range r.Faces {
			if f.Group == group {
				add(f)
			}
		}
	}
	for _, f := range inv.Groups[group] {
		add(f)
	}
	if withChinese {
		for _, group := range []string{"sc", "tc"} {
			for _, f := range inv.Groups[group] {
				add(f)
			}
		}
	}
	return original
}

func atlasJobID(custom *inventory.Face, keys []uint32, sources []effectiveSource) string {
	sourceKeys := make([]atlasSourceKey, len(sources))
	for i, source := range sources {
		sourceKeys[i] = atlasSourceKey{source.face.Digest, source.chars}
	}
	return jobKey(custom.Digest, keys, sourceKeys)
}

func (s *buildState) prepareAtlasSources(job atlasJob) ([]atlas.Source, error) {
	prepared := make([]atlas.Source, len(job.sources))
	for i, source := range job.sources {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		data := source.face.Data
		if !source.custom {
			var err error
			data, err = s.ops.Subset(s.ctx, data, source.chars)
			if err != nil {
				return nil, err
			}
			data, err = s.ops.PrepareAtlasFallback(s.ctx, data, s.options.ProcessOutlines)
			if err != nil {
				return nil, err
			}
			face, err := inventory.InspectFace(data)
			if err != nil {
				return nil, err
			}
			required := make(map[rune]struct{}, len(source.chars))
			for _, cp := range source.chars {
				required[cp] = struct{}{}
			}
			if err = hasCoverage(face, required, "atlas fallback preparation"); err != nil {
				return nil, err
			}
		}
		if s.options.MemoryOnly {
			prepared[i] = atlas.Source{Data: data, Charset: source.chars, Name: source.face.Name, Custom: source.custom}
			continue
		}
		path := filepath.Join(s.work, fmt.Sprintf("atlas-source-%s-%d.font", jobKey(job.custom.Digest, source.face.Digest, source.chars), i))
		if err := os.WriteFile(path, data, 0600); err != nil {
			return nil, err
		}
		prepared[i] = atlas.Source{FontPath: path, Charset: source.chars, Name: source.face.Name, Custom: source.custom}
	}
	return prepared, nil
}

func (s *buildState) atlases(generate atlasGenerator) error {
	var err error
	// Each sheet starts from its own baked keys. Characters of another language
	// are not copied in, so the game's own fallback still finds them.
	bakedByArchive := make(map[string][]*inventory.Resource)
	for _, use := range s.atlasUses {
		bakedByArchive[use.Archive] = append(bakedByArchive[use.Archive], use.Baked)
	}
	keysByArchive := make(map[string][]uint32, len(bakedByArchive))
	for archive, baked := range bakedByArchive {
		keys, err := archiveKeys(baked, nil)
		if err != nil {
			return err
		}
		keysByArchive[archive] = keys
	}
	if s.options.CompleteSC {
		extra := make([]uint32, 0, 9000)
		for _, cp := range coverage.Set(s.options.SCCoverage) {
			extra = append(extra, uint32(cp))
		}
		for archive, keys := range keysByArchive {
			if archive != scArchive {
				continue
			}
			keysByArchive[archive] = mergeKeyList(keys, extra)
		}
	}

	var chineseUI []uint32
	if chineseUI, err = chineseUIKeys(s.inv); err != nil {
		return err
	}

	everyday := keyList(coverage.Everyday())

	jobIDs := make(map[string]int)
	var jobs []atlasJob
	useJobs := make([]int, len(s.atlasUses))
	stripJobs := make([]int, len(s.atlasUses))
	extraKeys := make([][]uint32, len(s.atlasUses))
	for i, use := range s.atlasUses {
		custom := s.styledFor(use.Archive, use.Template)
		if custom == nil {
			return fmt.Errorf("missing styled atlas template %q", use.Template.Name)
		}
		withChinese := use.Group == "sc" || use.Group == "tc"
		original := atlasOriginals(s.inv, use.Archive, use.Group, withChinese)
		sort.SliceStable(original, func(a, b int) bool {
			return distance(int(original[a].Weight), int(use.Template.Weight)) < distance(int(original[b].Weight), int(use.Template.Weight))
		})
		// Match runtime-font fallback order: siblings fill gaps before the game.
		family := s.family
		if own := s.langSources[use.Group]; len(own) > 0 {
			family = nil
			for _, src := range own {
				family = append(family, src.face)
			}
		}
		fallbacks, overridden := s.slotFallbacks[use.Archive+"/"+use.Template.Digest]
		if overridden {
			family = fallbacks // these are the actual imported siblings for this slot
		} else {
			fallbacks = familyFallbacks(family, custom, int(use.Template.Weight))
		}
		bc7 := s.options.CompressAtlas && isCJKGroup(use.Group)
		keys := keysByArchive[use.Archive]
		base := keys
		if extra := s.cjkExtraKeys(use, keys); len(extra) > 0 {
			keys = mergeKeyList(keys, extra)
		}
		// Names and mod texts come in any language.
		optional := missingKeys(base, keys)
		for _, wanted := range [][]uint32{chineseUI, everyday} {
			extra := s.otherLanguageKeys(use, keys, wanted)
			optional = append(optional, extra...)
			keys = mergeKeyList(keys, extra)
		}
		commonFirst(optional, chineseUI)
		if bc7 && s.fills(use.Group) {
			extra, lent, err := s.extendSheet(use, keys, fallbacks)
			if err != nil {
				return err
			}
			// Siblings and existing fitted pieces retain first choice.
			fallbacks = slices.Concat(fallbacks, lent)
			family = slices.Concat(family, lent)
			optional = append(optional, extra...)
			keys = slices.Concat(keys, extra)
		}
		original = append(fallbacks, original...)
		if s.atlasMode(use.Group) == "complete" {
			original = append(original, s.fallbackChain(original)...)
		}
		sources := effectiveSources(custom, original, keys)
		imported := userFaces(custom, family)
		if use.Group == "latin" {
			sources = preferGamePunctuation(sources, gameFaces(original, custom, family), imported)
		}
		for i := range sources {
			if imported[sources[i].face.Digest] {
				// Family faces already went through custom preparation; preserve
				// their authored spacing and avoid original-font cleanup a second time.
				sources[i].custom = true
			}
		}
		width, height, err := originalAtlasSize(use.Texture)
		if err != nil {
			return err
		}
		if inOriginalSlots(use.Group) {
			// Glyphs are packed freely, then moved into the original slots.
			width, height = 0, 0
		}
		id := atlasJobID(custom, keys, sources) + fmt.Sprintf("|%d|%d", width, height)
		if bc7 {
			id += "|bc7|" + jobKey(optional)
		}
		j, ok := jobIDs[id]
		if !ok {
			j = len(jobs)
			jobIDs[id] = j
			jobs = append(jobs, atlasJob{custom: custom, originals: original, keys: keys, optional: optional, sources: sources, width: width, height: height, bc7: bc7})
		}
		useJobs[i] = j
		bakedKeys, err := atlas.GlyphKeys(use.Baked.Payload)
		if err != nil {
			return err
		}
		have := make(map[uint32]bool, len(bakedKeys))
		for _, cp := range bakedKeys {
			have[cp] = true
		}
		stripJobs[i] = -1
		if inOriginalSlots(use.Group) && s.options.LatinChinese && len(chineseUI) > 0 {
			var stripKeys []uint32
			for _, cp := range chineseUI {
				if !have[cp] {
					stripKeys = append(stripKeys, cp)
				}
			}
			// The custom font draws what it has; the game's Chinese faces fill
			// the rest, as they would in a Chinese UI.
			cjk := atlasOriginals(s.inv, "", "sc", true)
			sort.SliceStable(cjk, func(a, b int) bool {
				return distance(int(cjk[a].Weight), int(use.Template.Weight)) < distance(int(cjk[b].Weight), int(use.Template.Weight))
			})
			cjk = append(append([]*inventory.Face(nil), fallbacks...), cjk...)
			// Kana, Hangul and more hanzi follow where the imported font has
			// them and the sheet has room. The Russian one is too narrow for
			// all of Hangul, and a part would leave gaps in every word.
			more := [][]rune{coverage.Kana(), coverage.Hangul(), coverage.EverydayHanzi()}
			if use.Group == "ru" {
				more = slices.Delete(more, 1, 2)
			}
			stripOptional := slices.Clone(stripKeys)
			for _, wanted := range more {
				extra := drawnKeys(custom, fallbacks, have, missingKeys(stripKeys, keyList(wanted)))
				stripOptional = append(stripOptional, extra...)
				stripKeys = mergeKeyList(stripKeys, extra)
			}
			stripSources := effectiveSources(custom, cjk, stripKeys)
			for k := range stripSources {
				if imported[stripSources[k].face.Digest] {
					stripSources[k].custom = true
				}
			}
			sw, _, err := originalAtlasSize(use.Texture)
			if err != nil {
				return err
			}
			id := "strip|" + atlasJobID(custom, stripKeys, stripSources) + fmt.Sprintf("|%d", sw)
			k, ok := jobIDs[id]
			if !ok {
				k = len(jobs)
				jobIDs[id] = k
				jobs = append(jobs, atlasJob{custom: custom, originals: cjk, keys: stripKeys, optional: stripOptional, sources: stripSources, width: sw, height: 256, maxHeight: maxStripHeight})
			}
			stripJobs[i] = k
		}
		for _, cp := range keys {
			if !have[cp] {
				extraKeys[i] = append(extraKeys[i], cp)
			}
		}
	}

	s.report.Performance["unique_atlases"] = len(jobs)
	s.report.Performance["atlas_resources"] = len(s.atlasUses)
	if len(jobs) == 0 {
		return nil
	}

	executable := s.options.AtlasExecutable
	if !s.options.MemoryOnly && executable == "" && s.options.BinDir != "" {
		for _, candidate := range []string{filepath.Join(s.options.BinDir, "msdf-atlas-gen.exe"), filepath.Join(s.options.BinDir, "vendor", "msdf-atlas-gen", "msdf-atlas-gen.exe"), filepath.Join(s.options.BinDir, "..", "..", "vendor", "msdf-atlas-gen", "msdf-atlas-gen.exe")} {
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				executable = candidate
				break
			}
		}
	}
	fontSources := make([][]atlas.Source, len(jobs))
	for i, job := range jobs {
		fontSources[i], err = s.prepareAtlasSources(job)
		if err != nil {
			return err
		}
	}
	s.report.Performance["unique_atlas_sources"] = len(jobs)

	// Concurrent atlas jobs share all but two logical CPUs; msdf-atlas-gen output
	// does not depend on its thread count.
	workers := s.options.Workers
	if slices.ContainsFunc(jobs, func(j atlasJob) bool { return j.bc7 }) {
		// Each large sheet needs both a generator canvas and a packed image.
		workers = min(workers, 2)
		s.report.Performance["atlas_workers"] = workers
		s.report.LosslessCompression["texture_bytes_unchanged"] = false
	}
	threads := max(1, max(1, runtime.NumCPU()-2)/min(workers, len(jobs)))
	var generators []func(context.Context) (atlasOutput, error)
	for index, job := range jobs {
		generators = append(generators, func(ctx context.Context) (atlasOutput, error) {
			runes := func(list []uint32) []rune {
				keys := make([]rune, 0, len(list))
				for _, cp := range list {
					if cp <= utf8.MaxRune && utf8.ValidRune(rune(cp)) {
						keys = append(keys, rune(cp))
					}
				}
				return keys
			}
			opts := atlas.Options{Executable: executable, WorkDir: s.work, Keys: runes(job.keys), Threads: threads, RawPixels: true, Width: job.width, Height: job.height, MaxHeight: job.maxHeight, Optional: runes(job.optional), BC7: job.bc7}
			result, err := generate(ctx, fontSources[index], opts)
			if err != nil {
				return atlasOutput{}, err
			}
			// The weight is already in the styled source (synthetic emphasis or
			// a real bold face), so the sheet is not thickened again here.
			var pixels []byte
			if job.bc7 {
				pixels, err = atlas.BC7TexturePixels(result.Image, threads)
				// Keep the dimensions for table/header writing, release both
				// references to the RGBA canvas before starting the next job.
				if err == nil {
					result.Image.Pix, result.Pixels = nil, nil
				}
			} else {
				pixels, err = atlas.TexturePixels(result.Image)
			}
			if err != nil {
				return atlasOutput{}, err
			}
			result.PNG = nil
			result.Metadata = nil
			return atlasOutput{result, pixels}, nil
		})
	}
	outputs, err := runJobs(s.ctx, generators, workers, s.stage("Generating MTSDF atlases"))
	if err != nil {
		return err
	}
	for i, use := range s.atlasUses {
		out := outputs[useJobs[i]]
		result := out.result
		applyUserSpaceToNBSP(result.Glyphs, s.styledFor(use.Archive, use.Template))
		var glyphs []byte
		var slots *atlas.SlotReport
		sheet, pixels := result.Image, out.pixels
		if inOriginalSlots(use.Group) {
			placed, err := s.placeInOriginalSlots(use, result)
			if err != nil {
				return err
			}
			glyphs, sheet, pixels, slots = placed.table, placed.sheet, placed.pixels, &placed.report
		} else {
			glyphs, err = atlas.ReplaceMatchingGlyphTable(use.Baked.Payload, sheet.Bounds().Dx(), sheet.Bounds().Dy(), result.Glyphs, result.Kerning, extraKeys[i]...)
			if err != nil {
				return err
			}
		}
		appended := 0
		if k := stripJobs[i]; k >= 0 {
			glyphs, sheet, pixels, appended, err = appendStrip(glyphs, sheet, pixels, outputs[k].result)
			if err != nil {
				return err
			}
		}
		w, h := sheet.Bounds().Dx(), sheet.Bounds().Dy()
		if err = s.put(use.Baked, glyphs, nil, nil); err != nil {
			return err
		}
		var main, stream, gpu []byte
		format := ""
		if jobs[useJobs[i]].bc7 {
			format = "bc7"
			main, stream, gpu, err = atlas.BC7TextureParts(use.Texture.Payload, w, h, pixels)
		} else {
			main, stream, gpu, err = atlas.TextureParts(use.Texture.Payload, sheet, pixels)
		}
		if err != nil {
			return err
		}
		if err = s.put(use.Texture, main, stream, gpu); err != nil {
			return err
		}
		s.report.Atlases = append(s.report.Atlases, AtlasReport{
			Report: result.Report, Archive: use.Archive, Group: use.Group,
			Width: w, Height: h, Glyphs: len(result.Glyphs),
			FontID: fmt.Sprintf("%016x", use.Baked.Entry.NameID), TextureID: fmt.Sprintf("%016x", use.Texture.Entry.NameID),
			OriginalFace: use.Template.Name, TargetWeight: int(use.Template.Weight),
			CustomSHA256:  s.styledFor(use.Archive, use.Template).Digest,
			OriginalSlots: slots, AppendedChinese: appended, Format: format,
		})
		if s.options.CompleteSC && use.Archive == scArchive {
			s.report.SCTables = append(s.report.SCTables, SCTableReport{
				ID: fmt.Sprintf("%016x", use.Baked.Entry.NameID), Mode: "custom",
				OriginalGlyphs: originalGlyphCount(use.Baked.Payload), AddedGlyphs: len(result.Glyphs),
				Width: w, Height: h,
				Fallbacks: yingHeiFallbacks(jobs[useJobs[i]].sources),
			})
		}
	}
	// The legacy mode estimates assume RGBA8 at the original width.
	if !s.options.CompressAtlas {
		s.report.ModeSizes = append(s.report.ModeSizes, s.modeSizes()...)
	}
	return nil
}

// maxStripHeight leaves room for the original sheet, and the letters moved
// below it, within the tallest texture the game's renderer takes.
const maxStripHeight = 16384 - 1536

func keyList(chars []rune) []uint32 {
	out := make([]uint32, len(chars))
	for i, cp := range chars {
		out[i] = uint32(cp)
	}
	return out
}

// missingKeys are the wanted keys that have lacks, in their own order.
func missingKeys(have, wanted []uint32) []uint32 {
	present := make(map[uint32]bool, len(have))
	for _, cp := range have {
		present[cp] = true
	}
	var out []uint32
	for _, cp := range wanted {
		if !present[cp] {
			out = append(out, cp)
		}
	}
	return out
}

// commonFirst moves rare hanzi to the end of the characters a sheet may leave
// out. The sets are in code point order, which puts all of Hangul last.
func commonFirst(optional, chineseUI []uint32) {
	game := make(map[uint32]bool, len(chineseUI))
	for _, cp := range chineseUI {
		game[cp] = true
	}
	rarity := func(cp uint32) int {
		if game[cp] {
			return 0
		}
		return coverage.Rarity(rune(cp))
	}
	slices.SortStableFunc(optional, func(a, b uint32) int { return rarity(a) - rarity(b) })
}

// drawnKeys are the wanted characters the table lacks that the imported face
// or one of its siblings draws.
func drawnKeys(custom *inventory.Face, siblings []*inventory.Face, have map[uint32]bool, wanted []uint32) []uint32 {
	var out []uint32
	for _, cp := range wanted {
		if have[cp] {
			continue
		}
		for _, face := range append([]*inventory.Face{custom}, siblings...) {
			if faceDraws(face, rune(cp)) {
				out = append(out, cp)
				break
			}
		}
	}
	return out
}

// chineseUIKeys is every key of the game's Simplified and Traditional Chinese
// tables: the characters the game itself uses for Chinese text.
func chineseUIKeys(inv *inventory.Inventory) ([]uint32, error) {
	keys := make(map[uint32]bool)
	for _, r := range inv.Resources {
		if r.Kind != "font" {
			continue
		}
		if group, known := inventory.AtlasGroup(r.Archive); !known || (group != "sc" && group != "tc") {
			continue
		}
		row, err := atlas.GlyphKeys(r.Payload)
		if err != nil {
			return nil, err
		}
		for _, cp := range row {
			if cp > 0x2E7F { // CJK punctuation and ideographs; Latin stays as shipped
				keys[cp] = true
			}
		}
	}
	return sortedKeys(keys), nil
}

// appendStrip puts the generated strip under a finished sheet and appends its
// glyphs to the table. Existing rows keep their positions. A strip that would
// pass the texture budget is left out.
func appendStrip(table []byte, sheet *image.NRGBA, pixels []byte, strip *atlas.Result) ([]byte, *image.NRGBA, []byte, int, error) {
	w, h := sheet.Bounds().Dx(), sheet.Bounds().Dy()
	if strip == nil || strip.Image == nil || w*(h+strip.Image.Bounds().Dy()) > atlas.MaxSheetPixels {
		return table, sheet, pixels, 0, nil
	}
	have, err := atlas.GlyphKeys(table)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	present := make(map[uint32]bool, len(have))
	for _, cp := range have {
		present[cp] = true
	}
	glyphs := make(map[rune]atlas.Glyph, len(strip.Glyphs))
	var keys []uint32
	for cp, g := range strip.Glyphs {
		if g.AtlasBounds == nil || present[uint32(cp)] {
			continue // only drawn glyphs; a blank row would stop the fallback
		}
		glyphs[cp] = g
		keys = append(keys, uint32(cp))
	}
	if len(keys) == 0 {
		return table, sheet, pixels, 0, nil
	}
	atlas.ShiftY(glyphs, h)
	combined, err := atlas.AppendImage(sheet, strip.Image)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	out, err := atlas.AppendGlyphTable(table, w, combined.Bounds().Dy(), glyphs, keys)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	mips, err := atlas.TexturePixels(combined)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	return out, combined, mips, len(keys), nil
}

// inOriginalSlots reports the groups whose sheets keep their shipping layout:
// Latin and Cyrillic glyphs are redrawn into their original slots, never added
// or moved, so the sheet's size and every key's position stay the same.
func inOriginalSlots(group string) bool { return group == "latin" || group == "ru" }

type slotPlacement struct {
	table  []byte
	sheet  *image.NRGBA
	pixels []byte
	report atlas.SlotReport
}

// placeInOriginalSlots draws the generated glyphs into the original sheet. A
// missing original level 0 starts from a blank sheet of the original size.
func (s *buildState) placeInOriginalSlots(use inventory.AtlasSelection, result *atlas.Result) (slotPlacement, error) {
	original := levelZero(use.Texture)
	if original == nil {
		width, height, err := originalAtlasSize(use.Texture)
		if err != nil {
			return slotPlacement{}, err
		}
		original = image.NewNRGBA(image.Rect(0, 0, width, height))
	}
	table, sheet, report, err := atlas.PlaceInOriginalSlots(use.Baked.Payload, original, result.Image, result.Glyphs)
	if err != nil {
		return slotPlacement{}, err
	}
	pixels, err := atlas.TexturePixels(sheet)
	if err != nil {
		return slotPlacement{}, err
	}
	return slotPlacement{table, sheet, pixels, report}, nil
}

func (s *buildState) modeSizes() []ModeSize {
	var out []ModeSize
	for _, group := range []string{"sc", "tc", "jp", "ko"} {
		if _, ok := s.selected[group]; !ok {
			continue
		}
		original := 0
		for _, use := range s.atlasUses {
			if use.Group == group {
				original += originalGlyphCount(use.Baked.Payload)
			}
		}
		custom := 0
		if s.base != nil {
			custom = len(s.base.Chars)
		}
		out = append(out, estimateModes(group, original, custom)...)
	}
	return out
}

//go:build windows && amd64

// Package production connects the native UI to the native font and ZIP pipeline.
package production

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/pipeline"
	"hd2font/native/mygoapp"
)

var ErrClosed = errors.New("native font backend is closed")

// Backend stores configuration only. Native processors and their conversion
// caches belong to one preview/build and are closed before that job returns.
type Backend struct {
	binDir, userData  string
	workers           int
	sessionFonts      map[string][]byte // non-nil only in the single executable; guarded by mu
	mu                sync.Mutex
	closed            bool
	nextJob           uint64
	jobs              map[uint64]context.CancelFunc
	wg                sync.WaitGroup
	deps              dependencies
	previewGameFolder string
	previewGameFonts  map[string][]byte
}

type dependencies struct {
	inspect func(context.Context, []byte, string) (mygoapp.FontInfo, error)
	scan    func(context.Context, string, func(string)) (*inventory.Inventory, error)
	build   func(context.Context, *inventory.Inventory, pipeline.Options, func(string)) (*pipeline.Report, error)
	preview func(context.Context, []byte, mygoapp.PreviewRequest) (mygoapp.PreviewResult, error)
}

var _ mygoapp.Backend = (*Backend)(nil)

// New does not load DLLs, scan a game, or retain font data. binDir must be the
// executable directory or its explicit bin directory; it never searches PATH.
func New(binDir, userData string) (*Backend, error) {
	if binDir == "" || userData == "" {
		return nil, errors.New("native binary and portable UserData directories are required")
	}
	binDir, err := filepath.Abs(binDir)
	if err != nil {
		return nil, err
	}
	userData, err = filepath.Abs(userData)
	if err != nil {
		return nil, err
	}
	b := &Backend{binDir: binDir, userData: userData, workers: max(1, min(12, runtime.NumCPU()-2)), jobs: make(map[uint64]context.CancelFunc)}
	b.deps = dependencies{inspect: inspectData, scan: scanInventory, build: b.build, preview: b.preview}
	return b, nil
}

func (b *Backend) begin(ctx context.Context) (context.Context, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, nil, ErrClosed
	}
	ctx, cancel := context.WithCancel(ctx)
	b.nextJob++
	id := b.nextJob
	b.jobs[id] = cancel
	b.wg.Add(1)
	return ctx, func() { cancel(); b.mu.Lock(); delete(b.jobs, id); b.mu.Unlock(); b.wg.Done() }, nil
}

// Close cancels outstanding jobs, then waits for each job's native resources
// and temporary files to be released. It is safe to call more than once.
func (b *Backend) Close() error {
	b.mu.Lock()
	b.closed = true
	for _, cancel := range b.jobs {
		cancel()
	}
	b.mu.Unlock()
	b.wg.Wait()
	b.mu.Lock()
	clear(b.sessionFonts)
	b.mu.Unlock()
	return nil
}

func (b *Backend) InspectFont(ctx context.Context, path string) (mygoapp.FontInfo, error) {
	return b.inspectSource(ctx, path, false)
}

func (b *Backend) InspectSavedFont(ctx context.Context, path string) (mygoapp.FontInfo, error) {
	return b.inspectSource(ctx, path, true)
}

func (b *Backend) inspectSource(ctx context.Context, path string, saved bool) (mygoapp.FontInfo, error) {
	ctx, done, err := b.begin(ctx)
	if err != nil {
		return mygoapp.FontInfo{}, err
	}
	defer done()
	var data []byte
	if !saved && b.sessionFonts != nil {
		// An explicit re-import snapshots the current bytes on disk again.
		data, err = readSource(ctx, path)
	} else if saved && b.sessionFonts == nil {
		data, path, err = readSavedSource(ctx, b.userData, path)
	} else {
		data, err = b.readFont(ctx, path)
		if err == nil {
			err = b.verifyFont(path, data)
		}
	}
	if err != nil {
		return mygoapp.FontInfo{}, err
	}
	info, err := b.deps.inspect(ctx, data, path)
	if err != nil {
		return mygoapp.FontInfo{}, err
	}
	if err := ctx.Err(); err != nil {
		return mygoapp.FontInfo{}, err
	}
	stored, err := b.keepFont(ctx, path, data)
	if err != nil {
		return mygoapp.FontInfo{}, err
	}
	info.Path = stored
	// Only collection faces inside the selected file are discovered.
	info.Siblings = nil
	info.Issues = b.fontIssues(data)
	return info, nil
}

// fontIssues is advice, so a font it cannot check has none.
func (b *Backend) fontIssues(data []byte) []mygoapp.FontIssue {
	processor, err := fontcore.NewProcessor(b.binDir, 1)
	if err != nil {
		return nil
	}
	defer processor.Close()
	issues, _ := processor.Check(data, 0)
	out := make([]mygoapp.FontIssue, len(issues))
	for i, issue := range issues {
		out[i] = mygoapp.FontIssue(issue)
	}
	return out
}

func (b *Backend) Preview(ctx context.Context, req mygoapp.PreviewRequest) (mygoapp.PreviewResult, error) {
	ctx, done, err := b.begin(ctx)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	defer done()
	if req.GameFontID != "" {
		return b.originalGamePreview(ctx, req)
	}
	if req.Font.FaceIndex < 0 {
		return mygoapp.PreviewResult{}, errors.New("font face index must be nonnegative")
	}
	req.Font.Axes = maps.Clone(req.Font.Axes)
	data, err := b.readFont(ctx, req.Font.Path)
	if err != nil {
		return mygoapp.PreviewResult{}, err
	}
	if err := b.verifyFont(req.Font.Path, data); err != nil {
		return mygoapp.PreviewResult{}, err
	}
	return b.deps.preview(ctx, data, req)
}

func (b *Backend) Generate(ctx context.Context, req mygoapp.BuildRequest, progress func(mygoapp.Progress)) (mygoapp.BuildResult, error) {
	ctx, done, err := b.begin(ctx)
	if err != nil {
		return mygoapp.BuildResult{}, err
	}
	defer done()
	if key := mygoapp.ValidateRequest(req); key != "" {
		return mygoapp.BuildResult{}, fmt.Errorf("%s", mygoapp.Translate("en", key))
	}
	if err := b.checkOutput(req.GameFolder, req.OutputZIP); err != nil {
		return mygoapp.BuildResult{}, err
	}
	var data []byte
	if strings.TrimSpace(req.Font.Path) != "" {
		data, err = b.readFont(ctx, req.Font.Path)
		if err != nil {
			return mygoapp.BuildResult{}, err
		}
		if err = b.verifyFont(req.Font.Path, data); err != nil {
			return mygoapp.BuildResult{}, err
		}
	}
	// Publish an immutable, byte-identical source path. Only Preview subsets;
	// the pipeline always reads this complete source, including every glyph.
	stored := ""
	if len(data) > 0 {
		stored, err = b.keepFont(ctx, req.Font.Path, data)
		if err != nil {
			return mygoapp.BuildResult{}, err
		}
	}
	// Only current explicit selections override the old unused-family rules.
	var family []pipeline.FontFace
	assigned := req.Font.AssignedSources()
	direct := pipeline.NeedsSlotMembers(req.SlotBind, req.SlotKeep, req.Languages)
	if (assigned || direct || req.MatchWeights) && len(req.Font.Family) > 0 {
		axes, err := fontcore.VariableAxes(data, req.Font.FaceIndex)
		if err != nil {
			return mygoapp.BuildResult{}, err
		}
		if assigned || direct || len(axes) == 0 {
			var indices []int
			if req.Font, indices, err = b.uniqueFamily(ctx, data, req.Font); err != nil {
				return mygoapp.BuildResult{}, err
			}
			if indices != nil {
				req.SlotBind = pipeline.RemapImportedSlots(req.SlotBind, indices)
			}
			if family, err = b.storedFamily(ctx, req.Font.Family); err != nil {
				return mygoapp.BuildResult{}, err
			}
		}
	}
	data = nil
	if progress == nil {
		progress = func(mygoapp.Progress) {}
	}
	progress = overallProgress(progress)
	progress(mygoapp.Progress{Stage: "scan", Fraction: 0})
	inv, err := b.deps.scan(ctx, req.GameFolder, func(s string) { progress(progressMessage(s, "scan")) })
	if err != nil {
		return mygoapp.BuildResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return mygoapp.BuildResult{}, err
	}
	if inv.Catalog != nil {
		if err := b.checkOutput(filepath.Dir(inv.Catalog.Data), req.OutputZIP); err != nil {
			return mygoapp.BuildResult{}, err
		}
	}
	opts := pipeline.DefaultOptions()
	opts.FontPath = stored
	opts.FaceIndex = req.Font.FaceIndex
	opts.Axes = maps.Clone(req.Font.Axes)
	opts.Languages = slices.Clone(req.Languages)
	opts.MatchWeights = req.MatchWeights
	opts.ProcessOutlines = req.ProcessOutlines
	opts.FitSize = req.FitSize
	opts.IncludeSymbols = req.IncludeSymbols
	opts.CompleteSC = req.CompleteSC
	opts.SCCoverage = req.SCCoverage
	opts.AtlasModes = maps.Clone(req.AtlasModes)
	opts.SlotKeep = maps.Clone(req.SlotKeep)
	opts.SlotBind = maps.Clone(req.SlotBind)
	opts.LangFonts = langFonts(req.LangFonts)
	opts.ReplaceEmoji = req.ReplaceEmoji
	opts.ReplaceSteelworks = req.ReplaceSteelworks
	opts.ReplaceIlluminate = req.ReplaceIlluminate
	opts.ReplaceCyborg = req.ReplaceCyborg
	opts.StripEmptyGlyphs = req.StripEmptyGlyphs
	opts.CompressAtlas = req.CompressAtlas
	switch req.Fill {
	case mygoapp.FillNone:
		opts.FillLanguages = []string{}
	case mygoapp.FillAll:
		opts.LatinChinese = true
	}
	opts.OutputZIP = req.OutputZIP
	opts.BinDir = b.binDir
	opts.WorkDir = filepath.Join(b.userData, "Work")
	opts.AtlasExecutable = filepath.Join(b.binDir, "vendor", "msdf-atlas-gen", "msdf-atlas-gen.exe")
	if b.sessionFonts != nil {
		opts.MemoryOnly = true
		opts.WorkDir = ""
		opts.AtlasExecutable = ""
		opts.ReadFont = b.readFont
	}
	opts.Family = family
	opts.AssignedSources = assigned
	opts.RawWeights = maps.Clone(req.Font.RawWeights)
	opts.WeightFaces = maps.Clone(req.Font.WeightFaces)
	opts.SingleFontWeight = req.Font.SingleFontWeight
	opts.Name = strings.TrimSpace(req.ModName)
	if opts.Name == "" {
		opts.Name = "HD2 Custom Fonts"
	}
	report, err := b.deps.build(ctx, inv, opts, func(s string) { progress(progressMessage(s, "working")) })
	if err != nil {
		return mygoapp.BuildResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return mygoapp.BuildResult{}, err
	}
	if report == nil || !report.OfflineReadbackVerified {
		return mygoapp.BuildResult{}, errors.New("native pipeline did not verify the output package")
	}
	if report.Output == "" {
		return mygoapp.BuildResult{}, errors.New("native pipeline returned no output ZIP")
	}
	stat, err := os.Stat(report.Output)
	if err != nil {
		return mygoapp.BuildResult{}, err
	}
	var groups []string
	for _, selection := range report.Selections {
		if !slices.Contains(groups, selection.Group) {
			groups = append(groups, selection.Group)
		}
	}
	progress(mygoapp.Progress{Stage: "done", Fraction: 1})
	return mygoapp.BuildResult{OutputZIP: report.Output, Bytes: stat.Size(), ResourceGroups: groups}, nil
}

func langFonts(in map[string]mygoapp.FontSelection) map[string]pipeline.LangFont {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]pipeline.LangFont, len(in))
	for lang, font := range in {
		if strings.TrimSpace(font.Path) == "" {
			continue
		}
		var family []pipeline.FontFace
		for _, face := range font.Family {
			family = append(family, pipeline.FontFace{Path: face.Path, FaceIndex: face.FaceIndex})
		}
		out[lang] = pipeline.LangFont{Path: font.Path, FaceIndex: font.FaceIndex, Family: family, WeightFaces: maps.Clone(font.WeightFaces), RawWeights: maps.Clone(font.RawWeights), Axes: maps.Clone(font.Axes), SingleFontWeight: font.SingleFontWeight}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (b *Backend) build(ctx context.Context, inv *inventory.Inventory, opts pipeline.Options, progress func(string)) (*pipeline.Report, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	processor, err := fontcore.NewProcessor(b.binDir, b.workers)
	if err != nil {
		return nil, err
	}
	defer processor.Close()
	return pipeline.Build(ctx, inv, processor, opts, progress)
}

// storedFamily verifies each family face's stored copy, as Generate does for
// the selected font, and returns the paths the pipeline reads.
func (b *Backend) storedFamily(ctx context.Context, faces []mygoapp.FamilyFace) ([]pipeline.FontFace, error) {
	var out []pipeline.FontFace
	copies := map[string]string{}
	for _, face := range faces {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if path, ok := copies[face.Path]; ok {
			out = append(out, pipeline.FontFace{Path: path, FaceIndex: face.FaceIndex})
			continue
		}
		data, err := b.readFont(ctx, face.Path)
		if err != nil {
			return nil, err
		}
		if err := b.verifyFont(face.Path, data); err != nil {
			return nil, err
		}
		stored, err := b.keepFont(ctx, face.Path, data)
		if err != nil {
			return nil, err
		}
		copies[face.Path] = stored
		out = append(out, pipeline.FontFace{Path: stored, FaceIndex: face.FaceIndex})
	}
	return out, nil
}

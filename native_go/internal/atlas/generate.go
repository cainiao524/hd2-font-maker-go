package atlas

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Source is a prepared font and its supported/requestable Unicode characters.
// Sources are ordered by priority; the first source containing a rune wins.
// Include '?' in a source's Charset if the prepared font supports it.
type Source struct {
	Data     []byte // prepared bytes for the in-process generator
	FontPath string
	Charset  []rune
	Name     string
	Custom   bool
}

type Options struct {
	// Executable is the native helper path. Empty uses the vendor location
	// beside the running application (or ../vendor in the development module).
	Executable string
	// WorkDir holds a unique temporary child directory, removed after the call.
	// Empty uses the operating system's temporary directory.
	WorkDir string
	// Keys restricts generation to these keys plus '?'. Nil uses all sources.
	// Sentinel zero is never sent to the generator.
	Keys []rune
	// RawPixels uses lossless RGBA transport instead of PNG. Result.PNG is nil.
	// Leave false for diagnostic consumers that need the encoded PNG.
	RawPixels bool
	// Threads zero uses max(1, min(16, NumCPU()-2)).
	Threads int
	// MaxWidth caps an automatic sheet. Zero uses MaxAtlasWidth. Ignored when
	// Width is set, because packing then chooses the final width.
	MaxWidth int
	// BC7 packs CJK sheets on block boundaries under a separate area limit.
	BC7 bool
	// Width and Height start the sheet at the original texture size. Height
	// increases, including to a non-power-of-two, until the glyphs fit; the
	// game loads those tall sheets. Only past the 16384 px height limit does
	// the width double. BC7 chooses the final width after cropping.
	Width  int
	Height int
	// MaxHeight limits a sheet with a Width. Zero means the texture limit.
	MaxHeight int
	// Optional lists keys, the most wanted first, that are left out from the
	// end until a sheet with a Width fits. It is a subset of Keys.
	Optional []rune
	Progress func(string)
}

type SourceReport struct {
	Font       string `json:"font"`
	Characters int    `json:"characters"`
	Custom     bool   `json:"custom"`
}

type Report struct {
	Sources                []SourceReport `json:"sources"`
	DefaultGlyphCharacters []string       `json:"default_glyph_characters"`
	Threads                int            `json:"threads"`
	CacheHit               bool           `json:"cache_hit"`
	// TrimmedToOriginal counts appended characters left out because the sheet
	// would pass MaxSheetPixels or the texture height limit.
	TrimmedToOriginal int `json:"trimmed_to_original,omitempty"`
}

type Result struct {
	// PNG contains the encoded atlas unless Options.RawPixels was enabled.
	PNG []byte
	// Image and Pixels contain the base level in straight (non-premultiplied)
	// RGBA8. Pixels aliases Image.Pix; TexturePixels builds the full mip chain.
	Image  *image.NRGBA
	Pixels []byte
	Glyphs map[rune]Glyph
	// Kerning advances are in ems, matching Glyph.Advance.
	Kerning  []Kerning
	Metadata []byte
	Report   Report
}

// ExecutablePath resolves only the bundled native helper; it never searches PATH.
func ExecutablePath() (string, error) {
	var bases []string
	if executable, err := os.Executable(); err == nil {
		bases = append(bases, filepath.Dir(executable))
	}
	if cwd, err := os.Getwd(); err == nil {
		bases = append(bases, cwd, filepath.Dir(cwd))
	}
	for _, base := range bases {
		candidate := filepath.Join(base, "vendor", "msdf-atlas-gen", "msdf-atlas-gen.exe")
		if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("bundled msdf-atlas-gen.exe not found; set atlas.Options.Executable")
}

// removeWorkDir deletes the atlas workspace. msdf-atlas-gen can keep that
// directory open briefly after it exits, which surfaces as a sharing
// violation. The pixels and metadata have already been read.
func removeWorkDir(path string) {
	for attempt := 0; attempt < 25; attempt++ {
		if err := os.RemoveAll(path); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Generate renders one atlas. Full imported character sets can exceed the
// generator's largest canvas. Render those in priority order so batches past
// the area limit can be skipped entirely.
func Generate(ctx context.Context, sources []Source, opts Options) (*Result, error) {
	if !opts.BC7 {
		return generateSheet(ctx, sources, opts)
	}
	if opts.Width < 1 || opts.Width > 8192 {
		return nil, fmt.Errorf("invalid BC7 sheet width %d", opts.Width)
	}
	keys := priorityKeys(sources, opts)
	var boxes glyphBoxes
	var out Result
	// Keep the generator's scratch canvas near 200 MB for typical CJK boxes.
	const batchSize = 24000
	for {
		n := min(len(keys), batchSize)
		part := opts
		part.Keys = keys[:n:n]
		if boxes.glyphs != nil {
			if _, ok := boxes.glyphs['?']; !ok {
				part.Keys = append(part.Keys, 0x25a1)
			}
		}
		sheet, err := generateSheet(ctx, sources, part)
		if err != nil {
			return nil, err
		}
		if boxes.glyphs == nil {
			out.Report = sheet.Report
		} else {
			out.Report.Sources = append(out.Report.Sources, sheet.Report.Sources...)
			out.Report.DefaultGlyphCharacters = append(out.Report.DefaultGlyphCharacters, sheet.Report.DefaultGlyphCharacters...)
		}
		out.Kerning = append(out.Kerning, sheet.Kerning...)
		boxes.add(sheet)
		keys = keys[n:]
		if len(keys) == 0 || boxes.blockArea > maxBC7Pixels {
			break
		}
	}
	dropBlank(boxes.glyphs, opts.Optional)
	result, err := boxes.pack(out, opts.Width, 0, opts.Optional, true)
	if err == nil {
		result.Report.TrimmedToOriginal += len(keys)
	}
	return result, err
}

// dropBlank removes added characters that turned out blank, as some composite
// glyphs only do once rendered: a blank row would prevent the game's own
// fallback. Spaces stay. Without a row U+3000 shows as a question mark.
func dropBlank(glyphs map[rune]Glyph, optional []rune) {
	for _, cp := range optional {
		if cp != '?' && cp != 0x25a1 && !unicode.IsSpace(cp) && glyphs[cp].AtlasBounds == nil {
			delete(glyphs, cp)
		}
	}
}

// Keep required keys and the default glyph in front, followed by optional
// characters in the caller's order, independent of source font order.
func priorityKeys(sources []Source, opts Options) []rune {
	wanted := opts.Keys
	if wanted == nil {
		for _, src := range sources {
			wanted = append(wanted, src.Charset...)
		}
		slices.Sort(wanted)
		wanted = slices.Compact(wanted)
	}
	optional := make(map[rune]bool, len(opts.Optional))
	for _, cp := range opts.Optional {
		optional[cp] = true
	}
	keys := make([]rune, 0, len(wanted))
	for _, cp := range wanted {
		if !optional[cp] || cp == '?' || cp == 0x25a1 {
			keys = append(keys, cp)
		}
	}
	for _, cp := range opts.Optional {
		if cp != '?' && cp != 0x25a1 {
			keys = append(keys, cp)
		}
	}
	return keys
}

// generateExternal invokes msdf-atlas-gen directly, without a shell or Python runtime.
// It always generates 32px MTSDF, range 8, top origin, 2 px of glyph padding,
// 1 px of outer padding, and the canvas dimensions chosen by fitSheet.
// Kerning pairs are kept. Font preparation and caching belong to callers.
func generateExternal(ctx context.Context, sources []Source, opts Options) (*Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	selected, missing, err := selectSources(sources, opts.Keys)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no prepared font can draw the requested glyphs")
	}
	threads := opts.Threads
	if threads < 0 {
		return nil, fmt.Errorf("atlas threads must not be negative")
	}
	if threads == 0 {
		threads = max(1, min(16, runtime.NumCPU()-2))
	}
	executable := opts.Executable
	if executable == "" {
		executable, err = ExecutablePath()
		if err != nil {
			return nil, err
		}
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return nil, err
	}
	if opts.WorkDir != "" {
		if err := os.MkdirAll(opts.WorkDir, 0755); err != nil {
			return nil, fmt.Errorf("create atlas workspace: %w", err)
		}
	}
	work, err := os.MkdirTemp(opts.WorkDir, "atlas-")
	if err != nil {
		return nil, fmt.Errorf("create atlas workspace: %w", err)
	}
	defer removeWorkDir(work)
	work, err = filepath.Abs(work)
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, len(selected)*5+24)
	report := Report{Sources: []SourceReport{}, DefaultGlyphCharacters: []string{}, Threads: threads}
	expected := map[rune]bool{}
	for i, source := range selected {
		// The bundled Windows helper uses narrow file APIs. Keep every path
		// argument ASCII and relative; Go handles the Unicode source/work paths.
		fontName := fmt.Sprintf("font-%d.ttf", i)
		if err := copyPreparedFont(source.FontPath, filepath.Join(work, fontName)); err != nil {
			return nil, fmt.Errorf("stage atlas font: %w", err)
		}
		charsetName := fmt.Sprintf("chars-%d.txt", i)
		charset := filepath.Join(work, charsetName)
		chars := make([]string, len(source.Charset))
		for j, cp := range source.Charset {
			chars[j] = fmt.Sprintf("0x%X", cp)
			expected[cp] = true
		}
		if err := os.WriteFile(charset, []byte(strings.Join(chars, ",")), 0600); err != nil {
			return nil, err
		}
		if i > 0 {
			args = append(args, "-and")
		}
		args = append(args, "-font", fontName, "-charset", charsetName)
		name := source.Name
		if name == "" {
			name = filepath.Base(source.FontPath)
		}
		report.Sources = append(report.Sources, SourceReport{Font: name, Characters: len(chars), Custom: source.Custom})
	}
	for _, cp := range missing {
		report.DefaultGlyphCharacters = append(report.DefaultGlyphCharacters, fmt.Sprintf("U+%04X", cp))
	}
	format := "png"
	if opts.RawPixels {
		format = "rgba"
		args = append(args, "-format", format)
	}
	imageName, metaName := "atlas."+format, "atlas.json"
	args = append(args, "-type", "mtsdf", "-size", strconv.Itoa(EmSize), "-pxrange", strconv.Itoa(PixelRange),
		"-pxpadding", strconv.Itoa(GlyphPadding), "-outerpxpadding", strconv.Itoa(OuterPadding),
		"-yorigin", "top", "-pxalign", "on",
		"-imageout", imageName, "-json", metaName, "-threads", strconv.Itoa(threads))
	if opts.Progress != nil {
		opts.Progress(fmt.Sprintf("Generating atlas: %d glyphs / %d threads", len(expected), threads))
	}
	decode := decodeResult
	if opts.RawPixels {
		decode = decodeRawResult
	}
	run := func(width, height int) (*Result, error) {
		cmdArgs := append([]string{}, args...)
		if width == 0 {
			cmdArgs = append(cmdArgs, "-potr")
		} else {
			cmdArgs = append(cmdArgs, "-dimensions", strconv.Itoa(width), strconv.Itoa(height))
		}
		meta, data, err := runAtlas(ctx, executable, work, cmdArgs)
		if err != nil {
			return nil, err
		}
		result, err := decode(data, meta, expected)
		if err != nil {
			return nil, err
		}
		result.Report = report
		return result, nil
	}
	return fitSheet(run, opts)
}

func fitSheet(run func(width, height int) (*Result, error), opts Options) (*Result, error) {
	if opts.BC7 {
		// This is scratch space only. Choose the shipping width after cropping.
		w, h := canvas(opts.Width, opts.Height, len(opts.Keys))
		return growHeight(run, w, h, 2*maxBC7Pixels)
	}
	if opts.Width > 0 {
		// The generator packs loosely and is only asked for a few heights, so
		// it gets twice the room and the budget is checked after compacting.
		limit := maxSheetSide
		if opts.MaxHeight > 0 {
			limit = min(limit, opts.MaxHeight)
		}
		room := min(opts.Width*limit, MaxSheetPixels)
		if least := (len(opts.Keys) - len(opts.Optional)) * leastGlyphPixels; least > room {
			return nil, fmt.Errorf("%w (%d glyphs)", ErrOverBudget, len(opts.Keys)-len(opts.Optional))
		}
		width, height := canvas(opts.Width, opts.Height, len(opts.Keys))
		result, err := growHeight(run, width, height, 2*MaxSheetPixels)
		if err != nil {
			return nil, err
		}
		if result, err = compact(result, opts.Width, room/opts.Width, opts.Optional); err != nil {
			return nil, err
		}
		return result, nil
	}
	maxWidth := opts.MaxWidth
	if maxWidth <= 0 || maxWidth > MaxAtlasWidth {
		maxWidth = MaxAtlasWidth
	}
	result, err := run(0, 0)
	if err != nil {
		return nil, err
	}
	if result.Image.Bounds().Dx() <= maxWidth {
		return result, nil
	}
	heights := tallerHeights(result.Image.Bounds().Dx(), result.Image.Bounds().Dy(), maxWidth)
	var last error
	for _, height := range heights {
		constrained, err := run(maxWidth, height)
		if err == nil {
			if constrained.Image.Bounds().Dx() > maxWidth {
				return nil, fmt.Errorf("atlas stayed %d px wide after the %d px cap", constrained.Image.Bounds().Dx(), maxWidth)
			}
			return constrained, nil
		}
		last = err
		if !packFailed(err) {
			return nil, err
		}
	}
	if last == nil {
		last = fmt.Errorf("no taller power-of-two height fits a %d px width", maxWidth)
	}
	return nil, last
}

// maxSheetSide is the largest texture side the generator is asked for.
const maxSheetSide = 16384

// MaxSheetPixels caps one atlas sheet's area. Sheets are uncompressed RGBA8 with
// a full mip chain, so 2048x11776 is just under 128 MiB on the GPU. 2048x11664
// sheets load in game; a 4096x11664 Traditional Chinese pair (about 255 MiB
// each) made D3D12 fail with E_OUTOFMEMORY and the game crash on switching to it.
const MaxSheetPixels = 2048 * 11776

// maxBC7Height keeps an 8192 px wide BC7 sheet with its mips just under 128 MiB
// (127.3). In game that size loads, while 8192x14336 (149 MiB) fails like the
// RGBA8 pair above.
const (
	maxBC7Height = 12224
	maxBC7Pixels = 8192 * maxBC7Height
)

// ErrOverBudget means the required glyphs do not fit the texture budget.
var ErrOverBudget = errors.New("atlas glyphs do not fit the game's texture memory budget")

// Sheet area per glyph in px, padding included: a hanzi-sized glyph as the
// generator packs it, and less than any usable CJK font can do.
const (
	looseGlyphPixels = 2100
	leastGlyphPixels = 800

	// BC7LendLimit uses the same generous space estimate as fitSheet.
	// The actual cutoff still comes from packing the cropped boxes.
	BC7LendLimit = maxBC7Pixels / leastGlyphPixels
)

// canvas is the first size to ask the generator for. Every size that does not
// fit costs a full load of the fonts, so it starts where count glyphs should
// fit, wider than the sheet when the height would not do.
func canvas(width, height, count int) (int, int) {
	area := count * looseGlyphPixels
	for width*maxSheetSide < area && 2*width <= maxSheetSide {
		width *= 2
	}
	return width, min(max(height, (area/width+63)&^63), maxSheetSide)
}

// growHeight keeps the original width and lengthens the sheet until the glyphs
// fit. The added height is not forced to a power of two. A sheet that would
// pass maxSheetSide in height doubles its width and goes on from the same area,
// or from the original height if that is less. No sheet is asked for past maxPixels.
func growHeight(run func(width, height int) (*Result, error), width, height, maxPixels int) (*Result, error) {
	if width < 1 || width > maxSheetSide {
		return nil, fmt.Errorf("atlas width %d is not usable", width)
	}
	if height < 1 {
		height = width
	}
	start := height
	var last error
	for attempt := 0; attempt < 80; attempt++ {
		if height > maxSheetSide || width*height > maxPixels {
			wider := min(start, (height+1)/2)
			if width*2 > maxSheetSide || width*2*wider > maxPixels {
				if width*height > maxPixels {
					return nil, fmt.Errorf("%w (%d px wide; last error: %v)", ErrOverBudget, width, last)
				}
				break
			}
			width, height = width*2, wider
		}
		result, err := run(width, height)
		if err == nil {
			if got := result.Image.Bounds().Dx(); got != width {
				return nil, fmt.Errorf("atlas width %d does not match the requested %d", got, width)
			}
			return result, nil
		}
		last = err
		if !packFailed(err) {
			return nil, err
		}
		step := height / 2
		if step < 32 {
			step = 32
		}
		height += step
	}
	if last == nil {
		last = fmt.Errorf("glyphs do not fit in width %d", width)
	}
	return nil, last
}

func tallerHeights(width, height, maxWidth int) []int {
	if width < 1 || height < 1 || maxWidth < 1 {
		return nil
	}
	area := width * height
	h := 1
	for h < height || h*maxWidth < area {
		if h > 16384/2 {
			return nil
		}
		h *= 2
	}
	var out []int
	for h <= 16384 {
		out = append(out, h)
		h *= 2
	}
	return out
}

func packFailed(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	return strings.Contains(text, "Failed to pack") || strings.Contains(text, "Could not fit")
}

func runAtlas(ctx context.Context, executable, work string, args []string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = work
	configureProcess(cmd)
	var stdout, stderr tailBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, nil, fmt.Errorf("atlas generation: %w", ctx.Err())
		}
		detail := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
		return nil, nil, fmt.Errorf("atlas generation failed: %w: %s", err, detail)
	}
	metaName, imageName := "atlas.json", "atlas.png"
	for i, arg := range args {
		if arg == "-json" && i+1 < len(args) {
			metaName = args[i+1]
		}
		if arg == "-imageout" && i+1 < len(args) {
			imageName = args[i+1]
		}
	}
	meta, err := os.ReadFile(filepath.Join(work, metaName))
	if err != nil {
		return nil, nil, fmt.Errorf("read generated glyph metadata: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(work, imageName))
	if err != nil {
		return nil, nil, fmt.Errorf("read generated atlas: %w", err)
	}
	return meta, data, nil
}

func copyPreparedFont(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.Create(destination)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func selectSources(sources []Source, keys []rune) ([]Source, []rune, error) {
	required := map[rune]bool{'?': true}
	add := func(cp rune) error {
		if !utf8.ValidRune(cp) {
			return fmt.Errorf("invalid Unicode character U+%X", cp)
		}
		if cp != 0 {
			required[cp] = true
		}
		return nil
	}
	if keys == nil {
		for _, s := range sources {
			for _, cp := range s.Charset {
				if err := add(cp); err != nil {
					return nil, nil, err
				}
			}
		}
	} else {
		for _, cp := range keys {
			if err := add(cp); err != nil {
				return nil, nil, err
			}
		}
	}
	var selected []Source
	for _, source := range sources {
		chars := make([]rune, 0, len(source.Charset))
		for _, cp := range source.Charset {
			if !utf8.ValidRune(cp) {
				return nil, nil, fmt.Errorf("invalid source character U+%X", cp)
			}
			if required[cp] {
				chars = append(chars, cp)
				delete(required, cp)
			}
		}
		if len(chars) == 0 {
			continue
		}
		if source.FontPath == "" && len(source.Data) == 0 {
			return nil, nil, fmt.Errorf("prepared source font path is empty")
		}
		slices.Sort(chars)
		source.Charset = chars
		selected = append(selected, source)
	}
	missing := make([]rune, 0, len(required))
	for cp := range required {
		missing = append(missing, cp)
	}
	slices.Sort(missing)
	return selected, missing, nil
}

func decodeResult(data, metadata []byte, expected map[rune]bool) (*Result, error) {
	return decodeAtlasResult(data, metadata, expected, false)
}

func decodeRawResult(data, metadata []byte, expected map[rune]bool) (*Result, error) {
	return decodeAtlasResult(data, metadata, expected, true)
}

func decodeAtlasResult(data, metadata []byte, expected map[rune]bool, rawPixels bool) (*Result, error) {
	var doc struct {
		Atlas struct {
			Type          string  `json:"type"`
			YOrigin       string  `json:"yOrigin"`
			Size          float64 `json:"size"`
			DistanceRange float64 `json:"distanceRange"`
			Width         int     `json:"width"`
			Height        int     `json:"height"`
		} `json:"atlas"`
		Glyphs   []Glyph    `json:"glyphs"`
		Kerning  []kernJSON `json:"kerning"`
		Variants []struct {
			Glyphs  []Glyph    `json:"glyphs"`
			Kerning []kernJSON `json:"kerning"`
		} `json:"variants"`
	}
	if err := json.Unmarshal(metadata, &doc); err != nil {
		return nil, fmt.Errorf("decode atlas metadata: %w", err)
	}
	if doc.Atlas.Type != "mtsdf" || doc.Atlas.YOrigin != "top" || doc.Atlas.Size != EmSize || doc.Atlas.DistanceRange != PixelRange {
		return nil, fmt.Errorf("unexpected atlas format: need top-origin 32px MTSDF with range 8")
	}
	glyphs := map[rune]Glyph{}
	add := func(list []Glyph) error {
		for _, g := range list {
			if !utf8.ValidRune(g.Unicode) {
				return fmt.Errorf("invalid generated Unicode character")
			}
			if _, err := Metrics(g); err != nil {
				return err
			}
			glyphs[g.Unicode] = g
		}
		return nil
	}
	if doc.Variants == nil {
		if err := add(doc.Glyphs); err != nil {
			return nil, err
		}
	} else {
		for _, variant := range doc.Variants {
			if err := add(variant.Glyphs); err != nil {
				return nil, err
			}
		}
	}
	for cp := range expected {
		if _, ok := glyphs[cp]; !ok {
			return nil, fmt.Errorf("generator omitted supported glyph U+%04X", cp)
		}
	}
	seenKern := make(map[[2]uint32]bool)
	var kerns []Kerning
	addKern := func(list []kernJSON) {
		for _, pair := range list {
			if pair.Advance == 0 || math.IsNaN(pair.Advance) || math.IsInf(pair.Advance, 0) {
				continue
			}
			id := [2]uint32{pair.Unicode1, pair.Unicode2}
			if seenKern[id] {
				continue
			}
			seenKern[id] = true
			kerns = append(kerns, Kerning{Left: pair.Unicode1, Right: pair.Unicode2, Advance: pair.Advance})
		}
	}
	addKern(doc.Kerning)
	for _, variant := range doc.Variants {
		addKern(variant.Kerning)
	}
	if _, ok := glyphs['?']; !ok {
		if _, square := glyphs[0x25a1]; !square {
			return nil, fmt.Errorf("missing default '?' glyph")
		}
	}
	if rawPixels {
		img, err := decodeRGBA(data, doc.Atlas.Width, doc.Atlas.Height)
		if err != nil {
			return nil, err
		}
		return &Result{Image: img, Pixels: img.Pix, Glyphs: glyphs, Kerning: kerns, Metadata: metadata}, nil
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode atlas PNG: %w", err)
	}
	w, h := decoded.Bounds().Dx(), decoded.Bounds().Dy()
	if w != doc.Atlas.Width || h != doc.Atlas.Height {
		return nil, fmt.Errorf("atlas PNG dimensions do not match metadata")
	}
	img, ok := decoded.(*image.NRGBA)
	if !ok {
		img = image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(img, img.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	}
	return &Result{PNG: data, Image: img, Pixels: img.Pix, Glyphs: glyphs, Kerning: kerns, Metadata: metadata}, nil
}

type kernJSON struct {
	Unicode1 uint32  `json:"unicode1"`
	Unicode2 uint32  `json:"unicode2"`
	Advance  float64 `json:"advance"`
}

func decodeRGBA(data []byte, width, height int) (*image.NRGBA, error) {
	const headerSize = 12
	if len(data) < headerSize || string(data[:4]) != "RGBA" {
		return nil, fmt.Errorf("decode atlas RGBA: invalid or truncated header")
	}
	if _, err := mipByteCount(width, height); err != nil {
		return nil, fmt.Errorf("decode atlas RGBA: %w", err)
	}
	if uint64(binary.BigEndian.Uint32(data[4:8])) != uint64(width) || uint64(binary.BigEndian.Uint32(data[8:12])) != uint64(height) {
		return nil, fmt.Errorf("atlas RGBA dimensions do not match metadata")
	}
	pixels := data[headerSize:]
	expected := uint64(width) * uint64(height) * 4
	if uint64(len(pixels)) != expected {
		return nil, fmt.Errorf("atlas RGBA pixel byte count is %d, expected %d", len(pixels), expected)
	}
	// MSDFgen's RGBA writer emits top-down, straight RGBA8, just like PNG.
	// Retain the file buffer without a second atlas-sized allocation or conversion.
	return &image.NRGBA{Pix: pixels, Stride: 4 * width, Rect: image.Rect(0, 0, width, height)}, nil
}

type tailBuffer struct{ data []byte }

func (b *tailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	const limit = 1600
	if len(p) >= limit {
		b.data = append(b.data[:0], p[len(p)-limit:]...)
	} else {
		if len(b.data)+len(p) > limit {
			b.data = b.data[len(b.data)+len(p)-limit:]
		}
		b.data = append(b.data, p...)
	}
	return n, nil
}
func (b *tailBuffer) String() string { return strings.ToValidUTF8(string(b.data), "\uFFFD") }

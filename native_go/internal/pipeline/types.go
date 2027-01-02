// Package pipeline builds complete, offline-verified HD2 font replacement ZIPs.
package pipeline

import (
	"context"
	"runtime"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/inventory"
)

type Options struct {
	// MemoryOnly creates only a new, explicitly named output ZIP.
	MemoryOnly      bool
	ReadFont        func(context.Context, string) ([]byte, error)
	FontPath        string
	FaceIndex       int
	Axes            map[string]float32
	Languages       []string
	MatchWeights    bool
	ProcessOutlines bool
	// FitSize draws a font that fills its em at the size of the game font it
	// replaces. Off keeps every font's own size. Default is on.
	FitSize        bool
	IncludeSymbols bool
	OutputZIP      string
	BinDir         string
	WorkDir        string
	Name           string
	// Workers is the number of independent build jobs, 1 through MaxWorkers.
	Workers int
	// ZIPLevel accepts 0..9; DefaultOptions selects fast, lossless level 1.
	ZIPLevel int
	// AtlasExecutable overrides the bundled native msdf-atlas-gen path.
	AtlasExecutable string
	// Family lists other source faces. Explicit imports can mix font families
	// and variable fonts. Legacy auto-discovered families still require matching.
	Family          []FontFace
	AssignedSources bool
	RawWeights      map[int]bool
	// WeightFaces pins the face of a weight row (inventory.WeightRow): 0 is the
	// source, 1.. index Family, and -1 asks for synthetic emphasis of the source.
	WeightFaces map[int]int
	// SingleFontWeight assigns a lone static source to 400, 500, or 700.
	// Zero defaults to 500. Multiple family faces and variable axes ignore it.
	SingleFontWeight int
	// CompleteSC fills the Simplified Chinese UI atlases out to a standard
	// repertoire. SCCoverage "gb2312" limits that to GB2312; anything else uses
	// 通用规范汉字表 plus GB2312. With no custom font the original glyphs stay
	// byte-identical and only missing characters are appended from the game's
	// Ying Hei. With a custom font the whole SC sheet is redrawn from it.
	CompleteSC bool
	SCCoverage string
	// AtlasModes is append or complete per CJK language. Empty or an older
	// "replace" means append, unless CompleteSC is set, which means complete for sc.
	AtlasModes map[string]string
	// SlotKeep forces a slot back to the original font. The id is
	// language.role, such as sc.bold or ru.header.
	SlotKeep          map[string]bool
	ReplaceEmoji      bool
	ReplaceSteelworks bool
	ReplaceIlluminate bool
	ReplaceCyborg     bool
	// LatinChinese appends the Chinese UI characters (every key of the game's
	// Simplified and Traditional Chinese tables) under the three Latin sheets,
	// so Chinese text the server sends to an English UI is drawn instead of
	// '?'. The original Latin slots keep their positions and the sheet keeps
	// its width; it only grows taller. Russian is never changed. Default off.
	LatinChinese bool
	// FillLanguages are the CJK sheets that also get everyday characters of
	// the other languages, for player names and mod texts. Nil means
	// DefaultFillLanguages; an empty list means none.
	FillLanguages []string
	// CompressAtlas uses BC7 for CJK sheets and fills selected ones from the full imported cmaps.
	CompressAtlas bool
	// StripEmptyGlyphs drops cmap entries whose glyph has no outline so the
	// game can fall through to the next font. Default is on.
	StripEmptyGlyphs bool
	// LangFonts overrides the main font for one language. An empty path
	// inherits the main font. The key is a language id such as sc or jp.
	LangFonts map[string]LangFont
	// SlotBind overrides a slot. Empty uses that slot's default weight tier.
	// "keep" leaves the original font. "400", "500" and "700" pick a tier.
	// "face:N" is a legacy language-family extra. "adapt:N" and "raw:N"
	// directly select an imported main-list face (base=0) just for this slot.
	SlotBind map[string]string
}

// LangFont is one language's body/title group. Face pins select a design even
// when adaptation is disabled; the matching switch only changes the drawing.
type LangFont struct {
	Path             string
	FaceIndex        int
	Family           []FontFace
	WeightFaces      map[int]int
	RawWeights       map[int]bool
	Axes             map[string]float32
	SingleFontWeight int
}

// SCTableReport describes one Simplified Chinese UI atlas after completion.
type SCTableReport struct {
	ID               string   `json:"id"`
	Mode             string   `json:"mode"`
	OriginalGlyphs   int      `json:"original_glyphs"`
	AddedGlyphs      int      `json:"added_glyphs"`
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	SourceInk        float64  `json:"source_ink,omitempty"`
	OriginalInk      float64  `json:"original_ink,omitempty"`
	BoldOffsetPixels float64  `json:"bold_offset_pixels,omitempty"`
	Fallbacks        []string `json:"fallbacks,omitempty"`
}

// FontFace names one face of a font file or collection.
type FontFace struct {
	Path      string
	FaceIndex int
}

// MaxWorkers bounds independent build jobs; each job also runs threads of its own.
const MaxWorkers = 8

// DefaultWorkers gives one build job per four logical CPUs, so an 8-thread
// machine keeps the original two jobs. Outputs do not depend on the count.
func DefaultWorkers() int { return max(1, min(MaxWorkers, runtime.NumCPU()/4)) }

func DefaultOptions() Options {
	return Options{Languages: []string{"sc"}, MatchWeights: true, ProcessOutlines: false, FitSize: true, Workers: DefaultWorkers(), ZIPLevel: 1, Name: "HD2 Custom Fonts", StripEmptyGlyphs: true}
}

type SelectionReport struct {
	Group                    string `json:"group"`
	Label                    string `json:"label"`
	Font                     string `json:"font"`
	FontSHA256               string `json:"font_sha256"`
	FaceIndex                int    `json:"face_index"`
	ProcessOutlines          bool   `json:"process_outlines"`
	OriginalCharacters       int    `json:"original_characters"`
	CustomCharacters         int    `json:"custom_characters"`
	EmbeddedCustomCharacters int    `json:"embedded_custom_characters"`
	FallbackCharacters       int    `json:"fallback_characters"`
}

// SlotUse records which custom source a slot was bound to.
type SlotUse struct {
	ID       string `json:"id"`
	Language string `json:"language"`
	Tier     int    `json:"tier"`
	Source   string `json:"source"`
	Kept     bool   `json:"kept"`
	Label    string `json:"label"`
	FontName string `json:"font_name,omitempty"`
	Method   string `json:"method,omitempty"`
}

type StyleReport struct {
	TargetWeight       int                `json:"target_weight"`
	Method             string             `json:"method"`
	Axes               map[string]float32 `json:"axes"`
	Mode               string             `json:"mode"`
	ProcessOutlines    bool               `json:"process_outlines"`
	PixelGrid          bool               `json:"pixel_grid"`
	SourceSHA256       string             `json:"source_sha256"`
	SourceName         string             `json:"source_name"`
	OriginalName       string             `json:"original_name"`
	OriginalSHA256     string             `json:"original_sha256"`
	Group              string             `json:"group"`
	SyntheticFallbacks int                `json:"synthetic_fallbacks,omitempty"`
	// LetterScale and HanziScale are the sizes an oversized font was drawn at
	// to match the game font, left out when it kept its own.
	LetterScale float64 `json:"letter_scale,omitempty"`
	HanziScale  float64 `json:"hanzi_scale,omitempty"`
	// KeptStroke says a reduction was skipped: the strokes are hairlines already.
	KeptStroke bool `json:"kept_stroke,omitempty"`
}

type ResourceReport struct {
	Archive            string `json:"archive"`
	ID                 string `json:"id"`
	Kind               string `json:"kind"`
	OriginalMainSHA256 string `json:"original_main_sha256"`
	MainSHA256         string `json:"main_sha256"`
	StreamSHA256       string `json:"stream_sha256"`
	GPUSHA256          string `json:"gpu_sha256"`
}

type RuntimeReport struct {
	Archive                       string `json:"archive"`
	ID                            string `json:"id"`
	OriginalSlots                 int    `json:"original_slots"`
	OutputSlots                   int    `json:"output_slots"`
	ReplacedSlots                 []int  `json:"replaced_slots"`
	RetainedSelectedOriginalSlots int    `json:"retained_selected_original_slots"`
}

type AtlasReport struct {
	atlas.Report
	Archive      string `json:"archive"`
	Group        string `json:"group"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Glyphs       int    `json:"glyphs"`
	FontID       string `json:"font_id"`
	TextureID    string `json:"texture_id"`
	OriginalFace string `json:"original_face"`
	TargetWeight int    `json:"target_weight"`
	CustomSHA256 string `json:"custom_sha256"`
	// OriginalSlots is set for a sheet redrawn in its shipping layout.
	OriginalSlots *atlas.SlotReport `json:"original_slots,omitempty"`
	// AppendedChinese counts Chinese UI characters appended under a Latin sheet.
	AppendedChinese int    `json:"appended_chinese,omitempty"`
	Format          string `json:"format,omitempty"`
}

type FontVerification struct {
	OriginalSHA256          string `json:"original_sha256"`
	OutputSHA256            string `json:"output_sha256"`
	CustomCharacters        int    `json:"custom_characters"`
	RequiredUnionCharacters int    `json:"required_union_characters"`
	OutputCharacters        int    `json:"output_characters"`
	FullSourceCmapPreserved bool   `json:"full_source_cmap_preserved"`
	FallbackUnionPreserved  bool   `json:"fallback_union_preserved"`
	Format                  string `json:"format"`
	UPM                     uint16 `json:"upm"`
}

type FileReport struct {
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type Report struct {
	Tool          string            `json:"tool"`
	Version       string            `json:"version"`
	EngineProfile string            `json:"engine_profile"`
	CreatedAt     string            `json:"created_at"`
	Name          string            `json:"name"`
	Selections    []SelectionReport `json:"selections"`
	// FontIssues lists, per imported file, what the user should know about it.
	FontIssues                 map[string][]fontcore.Issue `json:"font_issues,omitempty"`
	Coverage                   []inventory.Coverage        `json:"coverage"`
	Resources                  []ResourceReport            `json:"resources"`
	Atlases                    []AtlasReport               `json:"atlases"`
	FullReplacement            bool                        `json:"full_replacement"`
	KeepRuntimeFonts           bool                        `json:"keep_runtime_fonts"`
	RuntimeSlots               []RuntimeReport             `json:"runtime_slots"`
	NoesisFamilyStylePreserved bool                        `json:"noesis_family_style_preserved"`
	StyleAdaptation            []StyleReport               `json:"style_adaptation"`
	FontReadback               []FontVerification          `json:"font_readback"`
	LosslessCompression        map[string]any              `json:"lossless_compression"`
	Performance                map[string]any              `json:"performance"`
	Files                      map[string]FileReport       `json:"files"`
	RuntimeVerified            bool                        `json:"runtime_verified"`
	Installed                  bool                        `json:"installed"`
	OfflineReadbackVerified    bool                        `json:"offline_readback_verified"`
	Note                       string                      `json:"note"`
	Output                     string                      `json:"output,omitempty"`
	ZIPSHA256                  string                      `json:"zip_sha256,omitempty"`
	ZIPBytes                   int64                       `json:"zip_bytes,omitempty"`
	// FamilyFaces names the source and its family faces when Family was used.
	FamilyFaces []string        `json:"family_faces,omitempty"`
	SCTables    []SCTableReport `json:"sc_tables,omitempty"`
	EmptyGlyphs []string        `json:"empty_glyphs,omitempty"`
	ModeSizes   []ModeSize      `json:"mode_sizes,omitempty"`
	SlotUses    []SlotUse       `json:"slot_uses,omitempty"`
}

// ModeSize estimates one CJK atlas. Bytes is an RGBA8 mip chain at the
// original width, using about 1525 px² per glyph.
type ModeSize struct {
	Language string `json:"language"`
	Mode     string `json:"mode"`
	Glyphs   int    `json:"glyphs"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Bytes    int    `json:"bytes"`
}

// The only product implementation is nativeOps. This private boundary lets
// synthetic tests exercise orchestration and readback without native DLLs.
type fontOps interface {
	Prepare(context.Context, []byte, uint32, map[string]float32, bool) ([]byte, error)
	PrepareAtlasFallback(context.Context, []byte, bool) ([]byte, error)
	Style(context.Context, []byte, int, bool, bool) ([]byte, int, error)
	Check([]byte, int) ([]fontcore.Issue, error)
	FitToGame(context.Context, []byte, []byte) ([]byte, fontcore.Fit, error)
	Merge(context.Context, []byte, [][]byte) ([]byte, error)
	Conform(context.Context, []byte, bool, uint16, []byte, bool) ([]byte, [3]float32, error)
	Register([]byte, []byte) ([]byte, error)
	Axes([]byte, int) ([]axis, error)
	Subset(context.Context, []byte, []rune) ([]byte, error)
}

type axis struct {
	Tag               string
	Min, Default, Max float32
}
type atlasGenerator func(context.Context, []atlas.Source, atlas.Options) (*atlas.Result, error)

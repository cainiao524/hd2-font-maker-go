package mygoapp

import (
	"context"
	"image"
)

// Backend runs entirely in native code. Methods run on worker goroutines.
// Implementations must honor cancellation and must not write to GameFolder.
type Backend interface {
	InspectFont(context.Context, string) (FontInfo, error)
	Preview(context.Context, PreviewRequest) (PreviewResult, error)
	Generate(context.Context, BuildRequest, func(Progress)) (BuildResult, error)
}

type FontFace struct {
	Index int        `json:"index"`
	Name  string     `json:"name"`
	Axes  []AxisInfo `json:"axes,omitempty"`
	// Style is the face's family, weight, width and slope for weight matching.
	Style FaceStyle `json:"style"`
	// MadeFor is the language group the face was designed for, read from its
	// contents, or empty for none in particular. Covers are the groups whose
	// everyday characters it has.
	MadeFor string   `json:"made_for,omitempty"`
	Covers  []string `json:"covers,omitempty"`
}

type FaceStyle struct {
	Family    string `json:"family"`
	Subfamily string `json:"subfamily"`
	Weight    int    `json:"weight"`
	Width     int    `json:"width"`
	Italic    bool   `json:"italic"`
}

// FamilyFace is a face of another file that may join the selected face's family.
type FamilyFace struct {
	Path      string    `json:"path"`
	FaceIndex int       `json:"face_index"`
	Name      string    `json:"name"`
	Style     FaceStyle `json:"style"`
}

type AxisInfo struct {
	Tag     string  `json:"tag"`
	Name    string  `json:"name"`
	Min     float32 `json:"min"`
	Default float32 `json:"default"`
	Max     float32 `json:"max"`
	// Step is optional; zero lets the UI select a suitable numeric step.
	Step float32 `json:"step,omitempty"`
}

type FontInfo struct {
	Path  string
	Faces []FontFace
	// Siblings is a legacy field. The UI ignores it: importing a font only
	// discovers faces inside the selected file, never neighboring files.
	Siblings []FamilyFace
	// Issues are what the user should know about the font, to be shown.
	Issues []FontIssue
}

// FontIssue is advice about an imported font; the font is used as it is.
type FontIssue struct {
	Code  string // selects the "issue." message
	Group string // the interface language concerned, empty for all
	Chars string
	Count int
}

type FontSelection struct {
	Path      string `json:"path"`
	FaceIndex int    `json:"face_index"`
	// ImportedGroup marks language groups assembled from the imported faces.
	// Legacy language fonts can also refer to a file outside that selection.
	ImportedGroup bool `json:"imported_group,omitempty"`
	// SelectedFiles records an explicit multi-file import. Older Family entries
	// without this list must not restore directory-discovered files.
	SelectedFiles []string `json:"selected_files,omitempty"`
	// Axes are OpenType design coordinates, shared by preview and generation.
	// Missing values mean the font's own defaults.
	Axes map[string]float32 `json:"axes,omitempty"`
	// Family lists other imported faces. WeightFaces pins each row's source.
	Family      []FamilyFace `json:"family,omitempty"`
	WeightFaces map[int]int  `json:"weight_faces,omitempty"`
	RawWeights  map[int]bool `json:"raw_weights,omitempty"`
	// SingleFontWeight assigns a lone static face to 400, 500, or 700.
	// Zero means Medium (500); family faces and variable axes ignore it.
	SingleFontWeight int `json:"single_font_weight,omitempty"`
}

// AssignedSources distinguishes explicit selections from stale automatically
// discovered siblings in older settings.
func (font FontSelection) AssignedSources() bool {
	return len(font.Family) > 0 && (len(font.SelectedFiles) > 1 || len(font.WeightFaces) > 0)
}

type BuildRequest struct {
	GameFolder string        `json:"game_folder"`
	Font       FontSelection `json:"font"`
	// Languages contains sc, tc, latin, jp, ko. SC+TC is ["sc", "tc"].
	Languages       []string `json:"languages"`
	MatchWeights    bool     `json:"match_weights"`
	ProcessOutlines bool     `json:"process_outlines"`
	// FitSize scales an oversized font down to the size of the game's.
	FitSize        bool   `json:"fit_size"`
	IncludeSymbols bool   `json:"include_symbols"`
	OutputZIP      string `json:"output_zip"`
	// ModName is the package name mod managers show; it also derives the
	// package GUID, so differently named packages can be kept side by side.
	ModName string `json:"mod_name"`
	// CompleteSC fills the Simplified Chinese UI atlases. SCCoverage "gb2312"
	// uses only GB2312; empty uses 通用规范汉字表 plus GB2312.
	CompleteSC bool   `json:"complete_sc,omitempty"`
	SCCoverage string `json:"sc_coverage,omitempty"`
	// AtlasModes is append or complete for sc, tc, jp, and ko. Empty means append.
	AtlasModes map[string]string `json:"atlas_modes,omitempty"`
	// SlotKeep marks language.role slots that stay on the original font.
	SlotKeep map[string]bool `json:"slot_keep,omitempty"`
	// LangFonts is an optional font for one language. An empty path inherits
	// the main font. SlotBind may inherit, keep the original, choose a tier,
	// or directly use an imported face (adapt:N / raw:N; legacy face:N).
	LangFonts         map[string]FontSelection `json:"lang_fonts,omitempty"`
	SlotBind          map[string]string        `json:"slot_bind,omitempty"`
	ReplaceEmoji      bool                     `json:"replace_emoji,omitempty"`
	ReplaceSteelworks bool                     `json:"replace_steelworks,omitempty"`
	ReplaceIlluminate bool                     `json:"replace_illuminate,omitempty"`
	ReplaceCyborg     bool                     `json:"replace_cyborg,omitempty"`
	StripEmptyGlyphs  bool                     `json:"strip_empty_glyphs,omitempty"`
	// Fill is which UI sheets get everyday characters of other languages.
	Fill          string `json:"fill,omitempty"`
	CompressAtlas bool   `json:"compress_atlas,omitempty"`
}

// The choices of BuildRequest.Fill: the four CJK sheets, no sheet, or the Latin
// and Russian ones as well, which take much more video memory.
const (
	FillCJK  = ""
	FillNone = "none"
	FillAll  = "all"
)

type PreviewRequest struct {
	Font            FontSelection
	Text            string
	MatchWeights    bool
	ProcessOutlines bool
	// Weight is the game weight row to preview (400, 500 or 700); zero keeps
	// the bold preview MatchWeights has always shown.
	Weight int
	// SourceIndex is one based, or zero to use a weight row. It is independent
	// of that row's pin and RawWeights mode. AllFamily includes language fallbacks.
	SourceIndex          int
	SourceRaw, AllFamily bool
	Width                int
	Height               int
	// GameFontID selects an original game face for preview only.
	GameFolder string
	GameFontID string
}

type GameFont struct {
	ID     string
	Name   string
	Slots  []string
	Weight int
}

type GameFontBackend interface {
	GameFonts(context.Context, string) ([]GameFont, error)
}

type PreviewResult struct {
	Image             image.Image
	MissingCharacters int
	FaceName          string
}

type Progress struct {
	// Stage is a catalog suffix: source, scan, scope, weights, merge,
	// outlines, convert, register, atlas, package, cache, done, working.
	Stage     string
	Completed int64
	Total     int64
	// Fraction is overall progress in [0,1]; negative means indeterminate.
	Fraction float64
	Detail   string
}

type BuildResult struct {
	OutputZIP      string
	Bytes          int64
	ResourceGroups []string
	Cached         bool
}

// Options configures Run. Backend is required for generation; nil explicitly
// disables it. SettingsPath optionally selects a portable settings file.
type Options struct {
	Backend      Backend
	SettingsPath string
	// SessionOnly disables persistence and suggests a new ZIP beside the executable.
	SessionOnly bool
	Locale      string
	InitialFont string
	Width       int
	Height      int
	// Demo visibly marks an explicit demonstration session. It never enables
	// a backend by itself.
	Demo bool
}

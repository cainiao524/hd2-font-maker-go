//go:build windows && amd64

package fontcore

import (
	"slices"

	"hd2font/native/internal/coverage"
	"hd2font/native/internal/geometry"
)

// Issue is something about an imported font that the user should know. The
// font is used as it is: correcting one is up to its author.
type Issue struct {
	Code string `json:"code"`
	// Group is the interface language concerned, empty for all.
	Group string `json:"group,omitempty"`
	// Chars are examples, at most maxIssueChars.
	Chars string `json:"chars,omitempty"`
	Count int    `json:"count,omitempty"`
}

const (
	// IssueMissing: Group's everyday characters the font lacks; the game's own
	// glyphs stand in.
	IssueMissing = "missing"
	// IssueMisplaced: accented letters are lower than the letter they are made
	// of, so something else is drawn at their code points.
	IssueMisplaced = "misplaced"
	// IssueUneven: Group's letters have much thinner or thicker strokes than
	// the basic Latin ones beside them.
	IssueUneven = "uneven"
	// IssueReversed: outlines run the wrong way. The game draws them inverted
	// unless outline processing is on.
	IssueReversed = "reversed"
	// IssueResized: the glyphs fill the em and are scaled to the game's size.
	IssueResized = "resized"
	// IssueFull: Count glyphs leave little room for the game's fallback ones.
	IssueFull = "full"

	maxIssueChars = 8
)

var requiredLetters = map[string][]rune{
	"latin": []rune("ÄÖÜßäöüÀÂÆÇÈÉÊËÎÏÔŒÙÛàâæçèéêëîïôœùûÁÍÑÓÚ¡¿áíñóúÃÕãõÌÒìòĄĆĘŁŃŚŹŻąćęłńśźż"),
	"ru":    []rune("АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯабвгдеёжзийклмнопрстуфхцчшщъыьэюя"),
}

// Check looks an imported font over without changing it.
func (p *Processor) Check(data []byte, face int) ([]Issue, error) {
	f, data, err := canonicalFont(data, face)
	if err != nil {
		return nil, err
	}
	m, err := fontMetrics(f)
	if err != nil {
		return nil, err
	}
	own, err := p.measure(data)
	if err != nil {
		return nil, err
	}
	hb, err := p.HB.NewFace(data, 0)
	if err != nil {
		return nil, err
	}
	defer hb.Close()
	draw := func(cp rune) geometry.Path {
		gid, ok := own.cmap[cp]
		if !ok {
			return nil
		}
		path, err := hb.Draw(uint32(gid), 0)
		if err != nil {
			return nil
		}
		return path
	}
	var issues []Issue
	add := func(code, group string, chars []rune) {
		if len(chars) > 0 {
			issues = append(issues, Issue{Code: code, Group: group, Chars: string(chars[:min(len(chars), maxIssueChars)]), Count: len(chars)})
		}
	}

	var misplaced []rune
	height := func(cp rune) float64 {
		box, _ := pathBox(draw(cp))
		return box[3] - box[1]
	}
	for _, pair := range []string{"ÄA", "ÉE", "ÖO", "ÜU", "äa", "ée", "öo", "üu", "ñn", "ßx"} {
		letter := []rune(pair)
		if accented, base := height(letter[0]), height(letter[1]); accented > 0 && accented < .75*base {
			misplaced = append(misplaced, letter[0])
		}
	}
	if len(misplaced) > 1 {
		add(IssueMisplaced, "", misplaced)
	}

	stroke := func(sample string) float64 {
		var area, length float64
		for _, cp := range sample {
			path := draw(cp)
			area, length = area+geometry.AbsArea(path), length+perimeter(path)
		}
		if length == 0 {
			return 0
		}
		return 2 * area / length
	}
	for _, c := range []struct{ group, letters, basic string }{{"latin", "ŁłĄąĘę", "LlAaEe"}, {"ru", "НПГТЕШ", "HTEFLM"}} {
		if a, b := stroke(c.letters), stroke(c.basic); a > 0 && b > 0 && (a < .7*b || b < .7*a) {
			add(IssueUneven, c.group, []rune(c.letters))
		}
	}

	var reversed []rune
	for _, cp := range "HELTI" + strokeSample {
		if area := geometry.SignedArea(draw(cp)); area != 0 && (area < 0) != m.ttf {
			reversed = append(reversed, cp)
		}
	}
	add(IssueReversed, "", reversed)

	if own.cap > oversizedCap || own.hasBody && own.body[1]-own.body[0] > oversizedBody {
		issues = append(issues, Issue{Code: IssueResized})
	}
	if m.count > 62000 {
		issues = append(issues, Issue{Code: IssueFull, Count: m.count})
	}
	hanzi := func(set []rune) []rune {
		return slices.DeleteFunc(set, func(cp rune) bool { return cp < 0x4E00 })
	}
	for _, c := range []struct {
		group string
		set   []rune
	}{
		{"latin", slices.Clone(requiredLetters["latin"])}, {"ru", slices.Clone(requiredLetters["ru"])},
		{"sc", coverage.GB2312Hanzi()}, {"tc", hanzi(coverage.Big5Common())},
		{"jp", append(coverage.Kana(), coverage.JISCommonKanji()...)}, {"ko", coverage.Hangul()},
	} {
		add(IssueMissing, c.group, slices.DeleteFunc(c.set, func(cp rune) bool { _, ok := own.cmap[cp]; return ok }))
	}
	return issues, nil
}

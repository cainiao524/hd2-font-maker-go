//go:build windows && amd64

package fontcore

import (
	"maps"
	"testing"
)

func TestCheckReportsFontFaults(t *testing.T) {
	p := processor(t)
	issues := func(boxes map[rune][4]float64) map[string]Issue {
		t.Helper()
		found, err := p.Check(boxFont(t, "Check", boxes), 0)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]Issue{}
		for _, issue := range found {
			key := issue.Code
			if issue.Group != "" {
				key += "/" + issue.Group
			}
			out[key] = issue
		}
		return out
	}
	sound := map[rune][4]float64{}
	for _, set := range requiredLetters {
		for _, cp := range set {
			sound[cp] = [4]float64{64, 0, 576, 720}
		}
	}
	for cp := rune('A'); cp <= 'z'; cp++ {
		sound[cp] = [4]float64{64, 0, 576, 640}
	}
	got := issues(sound)
	for _, code := range []string{"misplaced", "uneven/latin", "uneven/ru", "missing/latin", "missing/ru", "resized", "full"} {
		if issue, ok := got[code]; ok {
			t.Errorf("a sound font was reported: %+v", issue)
		}
	}
	if issue := got["missing/ko"]; issue.Count != 2350 || len([]rune(issue.Chars)) != maxIssueChars {
		t.Errorf("missing Hangul = %+v", issue)
	}

	faulty := maps.Clone(sound)
	delete(faulty, 'ß')
	faulty['Ä'], faulty['ö'] = [4]float64{64, 560, 300, 720}, [4]float64{64, 560, 300, 720} // quotes
	faulty['H'] = [4]float64{64, 0, 576, 900}
	for _, cp := range "НПГТЕШ" {
		faulty[cp] = [4]float64{64, 0, 128, 720}
	}
	got = issues(faulty)
	for code, chars := range map[string]string{"misplaced": "Äö", "uneven/ru": "НПГТЕШ", "missing/latin": "ß", "resized": ""} {
		if issue, ok := got[code]; !ok || issue.Chars != chars {
			t.Errorf("%s = %+v (found %v), want %q", code, issue, ok, chars)
		}
	}
	// boxFont draws its boxes the wrong way round for TrueType.
	if _, ok := got["reversed"]; !ok {
		t.Error("reversed outlines were not reported")
	}
}

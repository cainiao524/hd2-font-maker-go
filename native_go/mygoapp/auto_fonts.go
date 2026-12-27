package mygoapp

import (
	"maps"
	"slices"

	"hd2font/native/internal/inventory"
)

// Each language group takes, unless the user picks otherwise, the imported
// fonts made for it. Only the user's own picks are stored, in LangFonts, so
// that importing or removing a font sorts the rest again.

func (a *application) memberFace(member FamilyFace) FontFace {
	basePath := a.facesPath
	if basePath == "" {
		basePath = a.settings.Font.Path
	}
	for _, info := range append([]FontInfo{{Path: basePath, Faces: a.faces}}, a.importedFonts...) {
		if info.Path != member.Path {
			continue
		}
		for _, face := range info.Faces {
			if face.Index == member.FaceIndex {
				return face
			}
		}
	}
	return FontFace{}
}

// suits ranks a face for a language: made for it, for none in particular, or
// for another one whose font happens to have the characters.
func suits(face FontFace, lang string) int {
	covers := slices.Contains(face.Covers, lang)
	switch {
	case face.MadeFor == lang, covers && lang == "ru" && face.MadeFor == "latin":
		return 3
	case covers && face.MadeFor == "":
		return 2
	case covers:
		return 1
	}
	return 0
}

// autoFont is the selection for a language the user has not set, or a zero one
// where the choice for all languages serves it.
func (a *application) autoFont(lang string) FontSelection {
	if a.settings.Font.Path == "" || lang == "" {
		return FontSelection{}
	}
	members := a.members()
	best := 0
	var picked []FamilyFace
	for _, m := range members {
		rank := suits(a.memberFace(m), lang)
		if rank > best {
			best, picked = rank, nil
		}
		if rank == best {
			picked = append(picked, m)
		}
	}
	if best == 0 || len(picked) == len(members) {
		return FontSelection{}
	}
	weights := make([]uint16, len(picked))
	for i, m := range picked {
		weights[i] = uint16(m.Style.Weight)
	}
	base, _ := inventory.PickWeight(weights, 400)
	f := FontSelection{Path: picked[base].Path, FaceIndex: picked[base].FaceIndex, ImportedGroup: true}
	f.Family = slices.Delete(slices.Clone(picked), base, base+1)
	if familyFaceID(picked[base]) == familyFaceID(members[0]) {
		f.Axes = maps.Clone(a.settings.Font.Axes)
	}
	if len(picked) == 1 && picked[0].Style.Weight > 0 {
		f.SingleFontWeight = inventory.WeightRow(picked[0].Style.Weight)
	}
	// What the user set for all languages goes before what was recognized.
	global := a.settings.Font
	if len(global.WeightFaces) == 0 && len(global.RawWeights) == 0 {
		return f
	}
	rows, all, pinned := a.rowsOf(f), a.rowsOf(global), 0
	for _, tier := range weightTargets {
		row := rows[tier]
		if _, ok := global.WeightFaces[tier]; ok {
			row = all[tier]
			pinned++
		}
		row.raw = row.raw || global.RawWeights[tier]
		rows[tier] = row
	}
	if pinned == len(weightTargets) {
		return FontSelection{}
	}
	return groupFromRows(rows, f)
}

// langFont is the language's own selection, the user's or a recognized one.
func (a *application) langFont(lang string) (FontSelection, bool) {
	f := a.settings.LangFonts[lang]
	if f.Path == "" {
		f = a.autoFont(lang)
	}
	return f, f.Path != ""
}

// buildLangFonts is what the backend needs to draw every exported group.
func (a *application) buildLangFonts() map[string]FontSelection {
	out := maps.Clone(a.settings.LangFonts)
	for _, lang := range a.appliedGroups() {
		if f, ok := a.langFont(lang); ok {
			if out == nil {
				out = map[string]FontSelection{}
			}
			out[lang] = f
		}
	}
	return out
}

// groupUses reports whether a language draws any weight with an imported file.
func (a *application) groupUses(lang, path string) bool {
	for _, row := range a.groupRows(lang) {
		if row.face.Path == path {
			return true
		}
	}
	return false
}

func roleTiers(title bool) []int {
	if title {
		return []int{700}
	}
	return []int{400, 500}
}

func sameRow(a, b groupRow) bool {
	return a.raw == b.raw && familyFaceID(a.face) == familyFaceID(b.face)
}

// automaticRows is what a scope would use had the user not set it.
func (a *application) automaticRows(lang string) map[int]groupRow {
	if lang == "" {
		f := a.settings.Font
		f.WeightFaces, f.RawWeights = nil, nil
		return a.rowsOf(f)
	}
	if f := a.autoFont(lang); f.Path != "" {
		return a.rowsOf(f)
	}
	return a.rowsOf(a.settings.Font)
}

// automatic reports whether the user left a cell of the font table alone.
func (a *application) automatic(lang string, title bool) bool {
	auto, now := a.automaticRows(lang), a.groupRows(lang)
	for _, tier := range roleTiers(title) {
		if lang == "" {
			if _, pinned := a.settings.Font.WeightFaces[tier]; pinned || a.settings.Font.RawWeights[tier] {
				return false
			}
		} else if a.settings.LangFonts[lang].Path != "" && !sameRow(auto[tier], now[tier]) {
			return false
		}
	}
	return true
}

func (a *application) resetGroupRole(lang string, title bool) {
	tiers, preview := roleTiers(title), 500
	if title {
		preview = 700
	}
	if lang == "" {
		for _, tier := range tiers {
			delete(a.settings.Font.WeightFaces, tier)
			delete(a.settings.Font.RawWeights, tier)
		}
	} else {
		old, rows, auto := a.groupFont(lang), a.groupRows(lang), a.automaticRows(lang)
		for _, tier := range tiers {
			rows[tier] = auto[tier]
		}
		delete(a.settings.LangFonts, lang)
		if !maps.EqualFunc(rows, auto, sameRow) {
			a.settings.LangFonts[lang] = groupFromRows(rows, old)
		}
		a.remapLanguageBindings(lang, old, a.groupFont(lang))
	}
	a.previewSlot, a.previewGroup, a.previewWeight = "", lang, preview
	a.changed(true)
}

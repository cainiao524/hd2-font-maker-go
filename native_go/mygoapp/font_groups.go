package mygoapp

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/pipeline"
)

// A language group saves the identities of its actual sources, not indexes
// into a changing global import list. Only those faces supply its fallbacks.
type groupRow struct {
	face FamilyFace
	raw  bool
	// adapted is "synthetic_emphasis" or "synthetic_reduction" when the face is
	// drawn at a weight it does not have.
	adapted string
}

func (a *application) groupFont(lang string) FontSelection {
	if f, ok := a.langFont(lang); ok {
		return f
	}
	return a.settings.Font
}

func (a *application) groupMembers(f FontSelection) []FamilyFace {
	ms := selectionMembers(f)
	library := map[string]FamilyFace{}
	for _, m := range a.members() {
		library[familyFaceID(m)] = m
	}
	for i, m := range ms {
		if found, ok := library[familyFaceID(m)]; ok {
			ms[i] = found
		}
		if ms[i].Name == "" {
			ms[i].Name = filepath.Base(m.Path)
		}
	}
	return ms
}

func (a *application) groupRows(lang string) map[int]groupRow { return a.rowsOf(a.groupFont(lang)) }

func (a *application) rowsOf(f FontSelection) map[int]groupRow {
	ms := a.groupMembers(f)
	rows := map[int]groupRow{}
	if len(ms) == 0 {
		return rows
	}
	ws := make([]uint16, len(ms))
	for i, m := range ms {
		ws[i] = uint16(m.Style.Weight)
	}
	for _, tier := range weightTargets {
		i, _, method := inventory.ResolveWeight(ws, f.WeightFaces, tier, f.SingleFontWeight, a.settings.MatchWeights, f.RawWeights[tier], len(a.memberAxes(ms[0])) > 0)
		raw := f.RawWeights[tier]
		if pin, ok := f.WeightFaces[tier]; ok && len(ms) == 1 && pin == 0 {
			raw = true
		}
		row := groupRow{face: ms[i], raw: raw}
		variable := hasWeightAxis(a.memberAxes(ms[i]))
		if method = strings.TrimPrefix(method, "family_"); !raw && !variable && strings.HasPrefix(method, "synthetic_") {
			row.adapted = method
		}
		rows[tier] = row
	}
	return rows
}

func groupFromRows(rows map[int]groupRow, subsumes FontSelection) FontSelection {
	var ms []FamilyFace
	f := FontSelection{ImportedGroup: true, WeightFaces: map[int]int{}}
	for _, tier := range weightTargets {
		r := rows[tier]
		if r.face.Path == "" {
			continue
		}
		i := slices.IndexFunc(ms, func(x FamilyFace) bool { return familyFaceID(x) == familyFaceID(r.face) })
		if i < 0 {
			i = len(ms)
			ms = append(ms, r.face)
		}
		f.WeightFaces[tier] = i
		if r.raw {
			if f.RawWeights == nil {
				f.RawWeights = map[int]bool{}
			}
			f.RawWeights[tier] = true
		}
	}
	if len(ms) == 0 {
		return FontSelection{}
	}
	f.Path, f.FaceIndex = ms[0].Path, ms[0].FaceIndex
	f.Family = slices.Clone(ms[1:])
	sameBase := familyFaceID(ms[0]) == familyFaceID(FamilyFace{Path: subsumes.Path, FaceIndex: subsumes.FaceIndex})
	if sameBase {
		f.Axes = maps.Clone(subsumes.Axes)
	}
	if len(ms) == 1 {
		f.WeightFaces = nil
		if sameBase && len(subsumes.Family) == 0 {
			f.SingleFontWeight = subsumes.SingleFontWeight
		} else if ms[0].Style.Weight > 0 {
			f.SingleFontWeight = inventory.WeightRow(ms[0].Style.Weight)
		}
	}
	return f
}

func (a *application) setGroupRole(lang string, title bool, member int, raw *bool) {
	if !a.fontReady() {
		return
	}
	tiers, preview := roleTiers(title), 500
	if title {
		preview = 700
	}
	ms := a.members()
	if member >= len(ms) {
		return
	}
	if lang == "" {
		f := &a.settings.Font
		for _, tier := range tiers {
			if member >= 0 {
				if len(ms) == 1 {
					delete(f.WeightFaces, tier)
				} else {
					if f.WeightFaces == nil {
						f.WeightFaces = map[int]int{}
					}
					f.WeightFaces[tier] = member
				}
			}
			if raw != nil {
				if *raw {
					if f.RawWeights == nil {
						f.RawWeights = map[int]bool{}
					}
					f.RawWeights[tier] = true
				} else {
					delete(f.RawWeights, tier)
					if len(ms) == 1 {
						delete(f.WeightFaces, tier)
					}
				}
			}
		}
	} else {
		old := a.groupFont(lang)
		rows := a.groupRows(lang)
		for _, tier := range tiers {
			r := rows[tier]
			if member >= 0 {
				r.face = ms[member]
			}
			if raw != nil {
				r.raw = *raw
			}
			rows[tier] = r
		}
		if a.settings.LangFonts == nil {
			a.settings.LangFonts = map[string]FontSelection{}
		}
		next := groupFromRows(rows, old)
		a.remapLanguageBindings(lang, old, next)
		a.settings.LangFonts[lang] = next
	}
	a.previewSlot, a.previewGroup, a.previewWeight = "", lang, preview
	a.changed(true)
}

func (a *application) remapLanguageBindings(lang string, old, next FontSelection) {
	for slot, v := range a.settings.SlotBind {
		if !strings.HasPrefix(slot, lang+".") || !strings.HasPrefix(v, "face:") {
			continue
		}
		if nv := remapSlotFaces(map[string]string{slot: v}, nil, old, next)[slot]; nv != "" {
			a.settings.SlotBind[slot] = nv
		} else {
			delete(a.settings.SlotBind, slot)
		}
	}
}

// Relocate/reconcile cached sources on reload, removal or replacement. If
// only one role's source was removed, retain the surviving roles in that group.
func reconcileImportedGroups(s *Settings, previous FontSelection) {
	s.LangFonts = maps.Clone(s.LangFonts)
	s.SlotBind = maps.Clone(s.SlotBind)
	oldLib, newLib := selectionMembers(previous), selectionMembers(s.Font)
	index := func(list []FamilyFace, m FamilyFace) int {
		return slices.IndexFunc(list, func(x FamilyFace) bool { return familyFaceID(x) == familyFaceID(m) })
	}
	for lang, f := range s.LangFonts {
		if !f.ImportedGroup {
			continue
		}
		ms := selectionMembers(f)
		if len(ms) == 0 {
			continue
		}
		rows := map[int]groupRow{}
		removed := false
		for _, tier := range weightTargets {
			i := f.WeightFaces[tier]
			if i < 0 || i >= len(ms) {
				i = 0
			}
			m := ms[i]
			if j := index(newLib, m); j >= 0 {
				m.Path = newLib[j].Path
				if newLib[j].Style.Weight > 0 {
					m.Style = newLib[j].Style
				}
				if newLib[j].Name != "" {
					m.Name = newLib[j].Name
				}
			} else if index(oldLib, m) >= 0 {
				removed = true
				continue
			}
			rows[tier] = groupRow{face: m, raw: f.RawWeights[tier]}
		}
		if len(rows) == 0 {
			delete(s.LangFonts, lang)
		} else {
			for _, tier := range weightTargets {
				if _, ok := rows[tier]; ok {
					continue
				}
				for _, near := range []int{500, 400, 700} {
					if r, ok := rows[near]; ok {
						rows[tier] = groupRow{face: r.face}
						break
					}
				}
			}
			next := groupFromRows(rows, f)
			if !removed {
				next.SingleFontWeight = f.SingleFontWeight
			}
			s.LangFonts[lang] = next
		}
		a := application{settings: *s}
		a.remapLanguageBindings(lang, f, a.groupFont(lang))
		s.SlotBind = a.settings.SlotBind
	}
}

func (a *application) reconcileGroups(previous FontSelection) {
	reconcileImportedGroups(&a.settings, previous)
}

// Show the resource groups actually selected by the exporter, including the
// shared Western group implicitly used by Traditional Chinese, JP and KO.
func (a *application) appliedGroups() []string {
	groups, _ := inventory.ResourceGroups(a.settings.Languages)
	return groups
}

// groupEditor is the font table: a row for each exported language group, with
// the font of its body text and of its titles.
func (a *application) groupEditor(c *ui.Context) {
	if !a.fontReady() {
		return
	}
	var scopes []string
	for _, lang := range gameLanguages {
		if slices.Contains(a.appliedGroups(), lang) {
			scopes = append(scopes, lang)
		}
	}
	if len(scopes) != 1 {
		scopes = append([]string{""}, scopes...) // one choice for every language
	}
	languageColumn := float32(110)
	if width, _ := c.Size(); width >= 760 {
		languageColumn = 180 // room for the longest names
	}
	ui.Text(c, a.t("font.apply")).FontWeight(900).FontSize(15)
	ui.Column(c.Key("font-table")).Gap(6).MinWidth(0).Children(func() {
		ui.Row(c.Key("head")).Gap(6).MinWidth(0).Children(func() {
			ui.Box(c).Width(languageColumn).Shrink(0)
			for _, key := range []string{"group.body", "group.title"} {
				muted(c, a.t(key), 12).Grow(1).Basis(0).MinWidth(0)
			}
		})
		for _, lang := range scopes {
			ui.Row(c.Key("row-" + lang)).Gap(6).AlignItems(ui.Start).MinWidth(0).Children(func() {
				name := a.scopeName(lang)
				ui.Box(c).Width(languageColumn).Shrink(0).MinHeight(32).AlignItems(ui.Center).Children(func() {
					link(c, "preview", name).Label(name + " · " + a.t("slot.preview")).Disabled(a.busy).OnClick(func() { a.selectGroupPreview(lang, 500) })
				})
				a.roleCell(c, lang, false)
				a.roleCell(c, lang, true)
			})
		}
	})
	a.advancedSection(c, "weights", a.t("weight.source"), "400 / 500 / 700", &a.openWeightDetails, func() { a.weightSources(c) })
	a.slotSection(c)
}

func (a *application) scopeName(lang string) string {
	if lang == "" {
		return a.t("fill.all")
	}
	return a.t("group." + lang)
}

func (a *application) roleCell(c *ui.Context, lang string, title bool) {
	tier, key, label := 500, "body", a.t("group.body")
	if title {
		tier, key, label = 700, "title", a.t("group.title")
	}
	names, ms := a.memberLabels(), a.members()
	nameOf := func(face FamilyFace) string {
		if i := slices.IndexFunc(ms, func(m FamilyFace) bool { return familyFaceID(m) == familyFaceID(face) }); i >= 0 {
			return names[i]
		}
		return face.Name
	}
	rows := a.groupRows(lang)
	row := rows[tier]
	options := append([]string{nameOf(a.automaticRows(lang)[tier].face) + " · " + a.t("weight.auto")}, names...)
	selected := options[0]
	if !a.automatic(lang, title) {
		selected = nameOf(row.face)
	}
	if !title && !sameRow(rows[400], row) { // set apart in the 400 / 500 / 700 section
		selected = a.t("group.split")
	}
	if !slices.Contains(options, selected) {
		options = append(options, selected)
	}
	modes := len(options)
	if a.settings.MatchWeights {
		mode := a.t("weight.original")
		if row.raw {
			mode = a.t("weight.adapt")
		}
		options = append(options, "→ "+mode)
	}
	ui.Column(c.Key(key)).Grow(1).Basis(0).Gap(2).MinWidth(0).Children(func() {
		if fontOptions(c.Key("source"), &selected, options).FontSize(12).Padding(0, 8).FillWidth().MinWidth(0).Height(32).Label(a.scopeName(lang) + " · " + label).Disabled(a.busy).Changed() {
			switch i := slices.Index(options, selected); {
			case i == 0:
				a.resetGroupRole(lang, title)
			case i > 0 && i <= len(ms):
				a.setGroupRole(lang, title, i-1, nil)
			case i >= modes:
				raw := !row.raw
				a.setGroupRole(lang, title, -1, &raw)
			}
		}
		// A Regular face is also thickened a little for the game's Medium text;
		// that needs no remark.
		if !title && rows[400].adapted == "" {
			row.adapted = ""
		}
		switch {
		case !a.settings.MatchWeights:
		case row.raw:
			muted(c, a.t("weight.original"), 11)
		case row.adapted == "synthetic_emphasis":
			muted(c, a.t("weight.synthetic"), 11)
		case row.adapted == "synthetic_reduction":
			muted(c, a.t("weight.synthetic_thin"), 11)
		}
	})
}

func (a *application) comparableSlot(lang string, tier int) (GameFont, bool) {
	rows := languageSlots(lang)
	for _, row := range rows {
		if f, ok := a.originalSlot(row.id); ok && pipeline.DefaultSlotTier(row.id, f.Weight) == tier {
			return f, true
		}
	}
	return GameFont{}, false
}

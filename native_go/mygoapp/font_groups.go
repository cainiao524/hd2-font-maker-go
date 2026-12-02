package mygoapp

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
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
}

func (a *application) groupFont(lang string) FontSelection {
	if f := a.settings.LangFonts[lang]; lang != "" && f.Path != "" {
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

func (a *application) groupRows(lang string) map[int]groupRow {
	f := a.groupFont(lang)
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
		i, _, _ := inventory.ResolveWeight(ws, f.WeightFaces, tier, f.SingleFontWeight, a.settings.MatchWeights, f.RawWeights[tier], len(a.memberAxes(ms[0])) > 0)
		raw := f.RawWeights[tier]
		if pin, ok := f.WeightFaces[tier]; ok && len(ms) == 1 && pin == 0 {
			raw = true
		}
		rows[tier] = groupRow{ms[i], raw}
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
	tiers := []int{400, 500}
	preview := 500
	if title {
		tiers = []int{700}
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
			rows[tier] = groupRow{m, f.RawWeights[tier]}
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

func (a *application) groupEditor(c *ui.Context) {
	ids, choices := []string{""}, []string{a.t("group.global")}
	groups := a.appliedGroups()
	for _, lang := range gameLanguages {
		if slices.Contains(groups, lang) {
			ids = append(ids, lang)
			choices = append(choices, a.t("group."+lang))
		}
	}
	if !slices.Contains(ids, a.groupScope) {
		a.groupScope = ""
	}
	lang := a.groupScope
	selected := choices[slices.Index(ids, lang)]
	ui.Row(c.Key("group-picker")).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, a.t("group.editor")).FontSize(13).FontWeight(700).Shrink(0)
		if ui.Select(c.Key("group-scope"), &selected, choices).Grow(1).MinWidth(0).Height(32).Label(a.t("group.editor") + " · " + a.t("font.apply")).Disabled(a.busy).Changed() {
			if i := slices.Index(choices, selected); i >= 0 {
				lang = ids[i]
				a.groupScope = lang
				a.openSlots, a.openWeightDetails = false, false
				a.selectGroupPreview(lang, a.previewWeight)
			}
		}
	})
	if lang != "" {
		if a.langPath(lang) == "" {
			muted(c, a.t("group.inherited"), 12)
		} else if link(c, "reset-group", a.t("group.reset")).Disabled(a.busy).Clicked() {
			old := a.groupFont(lang)
			delete(a.settings.LangFonts, lang)
			a.remapLanguageBindings(lang, old, a.settings.Font)
			a.previewSlot, a.previewGroup = "", lang
			a.changed(true)
		}
	}
	if !a.fontReady() {
		return
	}
	rows := a.groupRows(lang)
	opts := a.memberLabels()
	ms := a.members()
	for _, title := range []bool{false, true} {
		tier := 500
		label := a.t("group.body")
		if title {
			tier = 700
			label = a.t("group.title")
		}
		r := rows[tier]
		name := r.face.Name
		if i := slices.IndexFunc(ms, func(m FamilyFace) bool { return familyFaceID(m) == familyFaceID(r.face) }); i >= 0 {
			name = opts[i]
		}
		splitBody := !title && familyFaceID(rows[400].face) != familyFaceID(r.face)
		_, pinned := a.settings.Font.WeightFaces[tier]
		_, pinned400 := a.settings.Font.WeightFaces[400]
		automatic := len(ms) > 1 && (!pinned || !title && !pinned400)
		if splitBody {
			name = a.t("group.split")
		} else if lang != "" && a.langPath(lang) == "" || lang == "" && automatic {
			prefix := a.t("weight.auto")
			if lang != "" {
				prefix = a.t("group.global")
			}
			name = prefix + " · " + name
		}
		ui.Column(c.Key("pair-" + lang + strconv.Itoa(tier))).Gap(3).MinWidth(0).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(600).Grow(1).MinWidth(0)
				if a.settings.MatchWeights {
					modes := []string{a.t("weight.adapt"), a.t("weight.original")}
					mode := modes[0]
					if r.raw {
						mode = modes[1]
					}
					if !title && r.raw != rows[400].raw {
						mode = a.t("group.split")
					}
					if ui.Select(c.Key("mode"), &mode, modes).Width(110).Height(27).Label(label + " · " + a.t("weight.adapt")).Disabled(a.busy).Changed() {
						if i := slices.Index(modes, mode); i >= 0 {
							raw := i == 1
							a.setGroupRole(lang, title, -1, &raw)
						}
					}
				}
			})
			if fontOptions(c.Key("source"), &name, opts).FillWidth().MinWidth(0).Height(32).Label(label + " · " + a.t("font.list")).Disabled(a.busy).Changed() {
				if i := slices.Index(opts, name); i >= 0 {
					a.setGroupRole(lang, title, i, nil)
				}
			}
		})
	}
	if lang == "" {
		a.advancedSection(c, "weights", a.t("weight.source"), "400 / 500 / 700", &a.openWeightDetails, func() { a.weightSources(c) })
	} else {
		a.slotSection(c)
	}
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

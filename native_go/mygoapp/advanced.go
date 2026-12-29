package mygoapp

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/pipeline"
)

type slotRow struct{ id, original string }

func languageSlots(lang string) []slotRow {
	switch lang {
	case "latin":
		return []slotRow{{"latin.header", "Nimbus Bold"}, {"latin.medium", "FSSinclair-Medium"}, {"latin.regular", "FSSinclair"}}
	case "ru":
		return []slotRow{{"ru.header", "Nimbus Bold"}, {"ru.medium", "TT Supermolot Neue Medium"}}
	case "sc":
		return []slotRow{{"sc.bold", "XiangHe SC Bold"}, {"sc.regular", "Ying Hei PRC W5"}}
	case "tc":
		return []slotRow{{"tc.bold", "XiangHe TC Bold"}, {"tc.regular", "MJNgaiHK-Medium"}}
	case "jp":
		return []slotRow{{"jp.bold", "MOT-Folk Pro B"}, {"jp.regular", "MOT-Kakumin Pro R"}}
	case "ko":
		return []slotRow{{"ko.yoon", "Yoon Gothic 730"}, {"ko.coresans", "Core Sans"}}
	default:
		return nil
	}
}

func (a *application) slotTitle(row slotRow) string {
	_, role, _ := strings.Cut(row.id, ".")
	switch role {
	case "header", "bold":
		return a.t("slot.title") + " · " + row.original
	case "regular":
		return a.t("slot.body") + " · " + row.original
	case "medium":
		return a.t("weight.medium") + " · " + row.original
	}
	return row.original // Korean slots are identified by their original face.
}

var atlasModeOrder = []string{"append", "complete"}

func (a *application) effectiveMode(lang string) string {
	mode := ""
	if a.settings.AtlasModes != nil {
		mode = a.settings.AtlasModes[lang]
	}
	if mode == "" && lang == "sc" && a.settings.CompleteSC {
		mode = "complete"
	}
	// A "replace" saved by test3–test6 builds as append.
	if mode != "complete" {
		return "append"
	}
	return mode
}

func (a *application) modePtr(lang string) *int {
	if a.modeChoice == nil {
		a.modeChoice = map[string]*int{}
	}
	if a.modeChoice[lang] == nil {
		n := slices.Index(atlasModeOrder, a.effectiveMode(lang))
		if n < 0 {
			n = 0
		}
		a.modeChoice[lang] = &n
	}
	return a.modeChoice[lang]
}

// usePtr is the slot switch: on means draw this slot with the custom font.
// SlotKeep in the saved settings stays the older meaning, true = keep original,
// so a test2/test3 file still loads the same way.
func (a *application) usePtr(id string) *bool {
	if a.slotFlags == nil {
		a.slotFlags = map[string]*bool{}
	}
	if a.slotFlags[id] == nil {
		use := true
		if a.settings.SlotKeep[id] {
			use = false
		}
		a.slotFlags[id] = &use
	}
	return a.slotFlags[id]
}

func (a *application) rememberUse(id string, use bool) {
	if a.settings.SlotKeep == nil {
		a.settings.SlotKeep = map[string]bool{}
	}
	if use {
		delete(a.settings.SlotKeep, id)
	} else {
		a.settings.SlotKeep[id] = true
	}
}

func (a *application) languageOverridden(lang string) bool {
	if a.settings.LangFonts[lang].Path != "" {
		return true
	}
	for _, row := range languageSlots(lang) {
		switch a.settings.SlotBind[row.id] {
		case "", "auto":
			if a.settings.SlotKeep[row.id] {
				return true
			}
		default:
			return true
		}
	}
	return false
}

func (a *application) slotSummary() string {
	overrides, total, kept := 0, 0, 0
	for _, lang := range gameLanguages {
		if !slices.Contains(a.settings.Languages, lang) {
			continue
		}
		if a.languageOverridden(lang) {
			overrides++
		}
		for _, row := range languageSlots(lang) {
			total++
			if a.slotIsKeep(row.id) {
				kept++
			}
		}
	}
	switch {
	case total == 0:
		return a.t("preset.none")
	case kept == total:
		return a.t("adv.summary.original")
	case overrides == 0:
		return a.t("lang.inherit")
	default:
		return a.t("slot.groups_changed", "count", itoa(overrides))
	}
}

func (a *application) advancedSection(c *ui.Context, key, title, summary string, open *bool, body func()) {
	ui.Column(c.Key("section-" + key)).Gap(0).Children(func() {
		parts := ui.CollapsibleBase(c, open)
		mark := "▸"
		if *open {
			mark = "▾"
		}
		parts.Trigger.FillWidth().MinHeight(34).AlignItems(ui.Center).Gap(8).Label(title).Children(func() {
			ui.Text(c, mark).FontSize(12).TextColor(cMuted).Shrink(0)
			ui.Text(c, title).FontSize(14).FontWeight(700).Shrink(0)
			ui.Spacer(c)
			ui.Text(c, summary).FontSize(12).TextColor(cSoft).SingleLine()
		})
		parts.Panel(body).Padding(8, 0).Gap(8)
	})
}

func (a *application) modeButtons(c *ui.Context, lang string) {
	mode := a.effectiveMode(lang)
	if a.settings.AtlasModes[lang] == "" && mode == "complete" {
		if a.settings.AtlasModes == nil {
			a.settings.AtlasModes = map[string]string{}
		}
		a.settings.AtlasModes[lang] = "complete"
		a.settings.CompleteSC = true
	}
	choice := a.modePtr(lang)
	labels := []string{a.t("mode.short.append"), a.t("mode.short.complete")}
	if a.segments(c, "mode-"+lang, a.t("group."+lang)+" "+a.t("adv.modes"), choice, labels) {
		picked := atlasModeOrder[*choice]
		if a.settings.AtlasModes == nil {
			a.settings.AtlasModes = map[string]string{}
		}
		a.settings.AtlasModes[lang] = picked
		if lang == "sc" {
			a.settings.CompleteSC = picked == "complete"
		}
		a.changed(false)
	}
	ui.Text(c, a.t("mode."+a.effectiveMode(lang))).FontSize(13).TextColor(cText)
	muted(c, a.t("mode.note."+lang), 11)
}

var fillOrder = []string{FillNone, FillCJK, FillAll}

func (a *application) fillLabels() []string {
	return []string{a.t("adv.off"), a.t("fill.cjk"), a.t("fill.all")}
}

// fillButtons choose which UI sheets get the font's everyday characters of
// other languages.
func (a *application) fillButtons(c *ui.Context) {
	a.fillChoice = max(slices.Index(fillOrder, a.settings.Fill), 0)
	if a.segments(c, "fill", a.t("adv.fill"), &a.fillChoice, a.fillLabels()) {
		a.settings.Fill = fillOrder[a.fillChoice]
		a.changed(false)
	}
	muted(c, a.t([]string{"fill.note.none", "fill.note.cjk", "fill.note.all"}[a.fillChoice]), 12)

	title := a.t("bc7.title")
	ui.Text(c, title).FontSize(14).FontWeight(700).TextColor(cText)
	a.compressionChoice = 0
	if a.settings.CompressAtlas {
		a.compressionChoice = 1
	}
	if a.segments(c, "bc7", title, &a.compressionChoice, []string{a.t("adv.off"), a.t("adv.on")}) {
		a.settings.CompressAtlas = a.compressionChoice == 1
		a.changed(false)
	}
	muted(c, a.t([]string{"bc7.note.off", "bc7.note.on"}[a.compressionChoice]), 12)
}

// segments is a row of buttons of which one is picked. It reports a new pick.
func (a *application) segments(c *ui.Context, key, title string, choice *int, labels []string) bool {
	parts := ui.SegmentedBase(c.Key(key), choice, len(labels))
	parts.Track.FillWidth().MinHeight(44).Gap(6).Padding(0).Label(title).Disabled(a.busy).Children(func() {
		for i, label := range labels {
			fill, line, ink, weight := cChip, cFieldLine, cText, 600
			if i == *choice {
				fill, line, ink, weight = cYellow, cYellow, cGround, 800
			}
			parts.Segment(i).Grow(1).MinHeight(44).Padding(8, 10).Background(fill).Border(2, line).Children(func() {
				ui.Text(c, label).FontSize(14).FontWeight(weight).TextColor(ink).SingleLine()
			})
		}
	})
	return parts.Track.Changed()
}

func (a *application) slotSection(c *ui.Context) {
	overrides := 0
	for _, lang := range a.appliedGroups() {
		for _, row := range languageSlots(lang) {
			if v := a.settings.SlotBind[row.id]; a.slotIsKeep(row.id) || v != "" && v != "auto" {
				overrides++
			}
		}
	}
	summary := a.t("lang.inherit")
	if overrides > 0 {
		summary = a.t("adv.summary.custom", "count", itoa(overrides))
	}
	a.advancedSection(c, "slots", a.t("adv.slots"), summary, &a.openSlots, func() {
		for _, row := range languageSlots(a.editorLanguage(c, "slots", gameLanguages, &a.groupScope, nil)) {
			a.slotPicker(c, row)
		}
	})
}

func (a *application) advancedPanels(c *ui.Context) {
	fill := a.fillLabels()[max(slices.Index(fillOrder, a.settings.Fill), 0)]
	a.advancedSection(c, "modes", a.t("adv.fill"), fill, &a.openModes, func() {
		a.fillButtons(c)
		if !slices.ContainsFunc(a.settings.Languages, func(lang string) bool { return lang != "latin" && lang != "ru" }) {
			return
		}
		lang := a.editorLanguage(c, "modes", []string{"sc", "tc", "jp", "ko"}, &a.modeLanguage, nil)
		if lang != "" {
			a.modeButtons(c, lang)
		}
	})
	a.advancedSection(c, "emoji", a.t("adv.emoji"), a.onOff(a.settings.ReplaceEmoji || a.settings.IncludeSymbols), &a.openEmoji, func() {
		on := a.settings.ReplaceEmoji || a.settings.IncludeSymbols
		a.switchRow(c, "symbols", &on, a.t("symbols.toggle"), a.t("emoji.note"), false)
		a.settings.ReplaceEmoji = on
		a.settings.IncludeSymbols = on
	})
	specials := 0
	if a.settings.ReplaceSteelworks {
		specials++
	}
	if a.settings.ReplaceIlluminate {
		specials++
	}
	if a.settings.ReplaceCyborg {
		specials++
	}
	specialSummary := a.t("adv.summary.original")
	if specials > 0 {
		specialSummary = a.t("adv.summary.custom", "count", itoa(specials))
	}
	a.advancedSection(c, "faction", a.t("adv.faction"), specialSummary, &a.openFaction, func() {
		a.switchRow(c, "steelworks", &a.settings.ReplaceSteelworks, "Steelworks", a.t("faction.note"), false)
		a.switchRow(c, "illuminate", &a.settings.ReplaceIlluminate, "IlluminateScript1", a.t("faction.note"), false)
		a.switchRow(c, "cyborg", &a.settings.ReplaceCyborg, "cyborgstyle", a.t("faction.note"), false)
	})
	a.advancedSection(c, "empty", a.t("adv.empty"), a.onOff(a.settings.StripEmptyGlyphs), &a.openEmpty, func() {
		a.switchRow(c, "strip-empty", &a.settings.StripEmptyGlyphs, a.t("empty.toggle"), a.t("empty.note"), false)
	})
}

// Browsing one group's settings never enables/disables that group for export.
func (a *application) editorLanguage(c *ui.Context, section string, candidates []string, focus *string, marked func(string) bool) string {
	var ids, labels []string
	for _, lang := range candidates {
		if !slices.Contains(a.appliedGroups(), lang) {
			continue
		}
		ids = append(ids, lang)
		text := a.t("group." + lang)
		if marked != nil && marked(lang) {
			text += " · " + a.t("weight.manual")
		}
		labels = append(labels, text)
	}
	if len(ids) == 0 {
		*focus = ""
		muted(c, a.t("adv.slots.empty"), 12)
		return ""
	}
	i := slices.Index(ids, *focus)
	if i < 0 {
		// Prefer a group the user chose to one that only comes with it.
		i = max(0, slices.IndexFunc(ids, func(id string) bool { return slices.Contains(a.settings.Languages, id) }))
		*focus = ids[i]
	}
	if len(ids) == 1 {
		ui.Text(c, labels[i]).FontSize(13).FontWeight(700)
		return *focus
	}
	selected := labels[i]
	ui.Row(c.Key("editor-language-" + section)).AlignItems(ui.Center).Gap(8).MinWidth(0).Children(func() {
		muted(c, a.t("panel.language"), 12).Shrink(0)
		if ui.Select(c.Key("language"), &selected, labels).Grow(1).MinWidth(0).Height(32).Label(a.t("adv."+section) + " · " + a.t("panel.language")).Disabled(a.busy).Changed() {
			if i := slices.Index(labels, selected); i >= 0 {
				*focus = ids[i]
			}
		}
	})
	return *focus
}

func (a *application) slotIsKeep(id string) bool {
	_, _, kept := pipeline.SlotChoice(a.settings.SlotBind, a.settings.SlotKeep, id, 0)
	return kept
}

func (a *application) langPath(lang string) string {
	f, _ := a.langFont(lang)
	return f.Path
}

func (a *application) slotSourceLabel(id string) string {
	lang, _, _ := strings.Cut(id, ".")
	own := a.langPath(lang) != ""
	if a.slotIsKeep(id) {
		return a.t("slot.keep")
	}
	if i, raw, ok := pipeline.SlotFontBinding(a.settings.SlotBind[id]); ok && i < len(a.members()) {
		member := a.members()[i]
		if raw || !a.settings.MatchWeights {
			return member.Name + " · " + a.t("weight.original")
		}
		f, read := a.originalSlot(id)
		if lang == "ko" && !read {
			return member.Name + " · " + a.t("slot.game_weight")
		}
		target := pipeline.DefaultSlotTier(id, f.Weight)
		ws := make([]uint16, len(a.members()))
		for n, m := range a.members() {
			ws[n] = uint16(m.Style.Weight)
		}
		_, em, _, _ := inventory.ResolveSlotWeight(ws, nil, target, a.settings.Font.SingleFontWeight, true, false, false, i, false)
		badge := a.t("weight.native")
		if em > 400 {
			badge = a.t("weight.synthetic")
		} else if em > 0 && em < 400 {
			badge = a.t("weight.synthetic_thin")
		}
		for _, axis := range a.memberAxes(member) {
			if axis.Tag == "wght" {
				base := axis.Default
				if v, ok := a.settings.Font.Axes["wght"]; ok && i == 0 {
					base = v
				}
				value := inventory.WeightCoordinate(axis.Min, axis.Default, axis.Max, base, target, len(ws) > 1)
				badge = a.t("weight.variable", "value", strconv.FormatFloat(float64(value), 'f', -1, 32))
				break
			}
		}
		return a.tierName(target) + " · " + member.Name + " · " + badge
	}
	tier, member, _ := pipeline.SlotChoice(a.settings.SlotBind, a.settings.SlotKeep, id, 0)
	if member >= 0 {
		font := a.settings.Font
		if own {
			font, _ = a.langFont(lang)
		}
		name := filepath.Base(font.Path)
		if !own && a.sourceFace.Name != "" {
			name = a.sourceFace.Name
		}
		if member < len(font.Family) {
			f := font.Family[member]
			name = f.Name
			if name == "" {
				name = filepath.Base(f.Path) + " #" + itoa(f.FaceIndex+1)
			}
		}
		return name + " · " + a.t("weight.original")
	}
	if lang == "ko" && (a.settings.SlotBind[id] == "" || a.settings.SlotBind[id] == "auto") && (a.settings.MatchWeights || a.groupFont(lang).AssignedSources()) {
		if f, read := a.originalSlot(id); read {
			tier = pipeline.DefaultSlotTier(id, f.Weight)
		} else {
			return a.t("slot.game_weight")
		}
	}
	if !own && (a.settings.MatchWeights || len(a.members()) > 1) {
		for _, row := range a.weightRows() {
			if row.Target == tier {
				badge := row.Badge
				if a.settings.Font.RawWeights[tier] || !a.settings.MatchWeights {
					badge = a.t("weight.original")
				}
				parts := []string{a.tierName(tier)}
				if row.Source != "" {
					parts = append(parts, row.Source)
				}
				return strings.Join(append(parts, badge), " · ")
			}
		}
	}
	if !a.settings.MatchWeights {
		if own {
			return a.t("slot.use_lang") + " · " + filepath.Base(a.langPath(lang))
		}
		return a.t("slot.use")
	}
	if own {
		if f, _ := a.langFont(lang); f.ImportedGroup {
			r := a.groupRows(lang)[tier]
			return a.tierName(tier) + " · " + r.face.Name
		}
		return a.t("slot.fromlang", "tier", a.tierName(tier)) + " · " + filepath.Base(a.langPath(lang))
	}
	// An unrecognized tier cannot be resolved to one of the three preview rows.
	return a.t("slot.authored", "tier", a.tierName(tier))
}

func (a *application) tierName(tier int) string {
	switch tier {
	case 700:
		return a.t("slot.tier.700")
	case 400:
		return a.t("slot.tier.400")
	default:
		return a.t("slot.tier.500")
	}
}

func (a *application) slotPicker(c *ui.Context, row slotRow) {
	id := row.id
	lang, _, _ := strings.Cut(id, ".")
	showTiers := a.settings.MatchWeights || a.groupFont(lang).AssignedSources() || len(a.members()) > 1 && a.langPath(lang) == ""
	current := a.settings.SlotBind[id]
	if a.slotIsKeep(id) {
		current = "keep"
	}
	values, labels := []string{""}, []string{a.t("weight.auto")}
	for _, n := range weightTargets {
		v := strconv.Itoa(n)
		if showTiers || current == v {
			values = append(values, v)
			labels = append(labels, a.tierName(n))
		}
	}
	values, labels = append(values, "keep"), append(labels, a.t("slot.keep"))
	if strings.HasPrefix(current, "face:") { // keep a legacy direct binding visible until explicitly changed
		values, labels = append(values, current), append(labels, a.slotSourceLabel(id))
	}
	if a.fontReady() {
		for i, name := range a.memberLabels() {
			code := "adapt:" + itoa(i)
			if cur, raw, ok := pipeline.SlotFontBinding(current); ok && cur == i && raw {
				code = "raw:" + itoa(i)
			}
			values = append(values, code)
			labels = append(labels, "↳ "+name)
		}
	}
	if _, _, ok := pipeline.SlotFontBinding(current); ok && !slices.Contains(values, current) {
		values = append(values, current)
		labels = append(labels, a.t("font.list")+" · "+current)
	}
	selected := labels[max(0, slices.Index(values, current))]
	title := a.slotTitle(row)
	ui.Column(c.Key(id)).Gap(3).MinWidth(0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(600).Grow(1).MinWidth(0)
			link(c, "preview", a.t("slot.preview")).Label(title + " · " + a.t("slot.preview")).Disabled(a.busy).OnClick(func() { a.selectSlotPreview(id) })
		})
		if fontOptions(c.Key("binding"), &selected, labels).FillWidth().MinWidth(0).Height(30).Label(title + " · " + a.t("adv.slots")).Disabled(a.busy).Changed() {
			if i := slices.Index(labels, selected); i >= 0 {
				a.setSlotBind(id, values[i])
				current = values[i]
			}
		}
		if i, raw, ok := pipeline.SlotFontBinding(current); ok && a.settings.MatchWeights {
			modes := []string{a.t("weight.adapt"), a.t("weight.original")}
			mode := modes[0]
			if raw {
				mode = modes[1]
			}
			if ui.Select(c.Key("slot-mode"), &mode, modes).FillWidth().Height(28).Label(title + " · " + a.t("weight.adapt")).Disabled(a.busy).Changed() {
				prefix := "adapt:"
				if mode == modes[1] {
					prefix = "raw:"
				}
				a.setSlotBind(id, prefix+itoa(i))
			}
		}
		if current != "keep" && !strings.HasPrefix(current, "face:") {
			muted(c, a.slotSourceLabel(id), 12)
		}
	})
}

func (a *application) setSlotBind(id, bind string) {
	if a.settings.SlotBind == nil {
		a.settings.SlotBind = map[string]string{}
	}
	if a.settings.SlotKeep == nil {
		a.settings.SlotKeep = map[string]bool{}
	}
	switch bind {
	case "", "auto":
		delete(a.settings.SlotBind, id)
		delete(a.settings.SlotKeep, id)
	case "keep":
		a.settings.SlotBind[id] = "keep"
		a.settings.SlotKeep[id] = true
	default:
		a.settings.SlotBind[id] = bind
		delete(a.settings.SlotKeep, id)
	}
	a.previewSlot, a.previewGroup = id, ""
	a.changed(true)
}

func (a *application) onOff(on bool) string {
	if on {
		return a.t("adv.on")
	}
	return a.t("adv.off")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

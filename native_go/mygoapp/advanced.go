package mygoapp

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"hd2font/native/internal/pipeline"
)

type slotRow struct {
	id, title string
}

func languageSlots(lang string) []slotRow {
	switch lang {
	case "latin":
		return []slotRow{{"latin.header", "Header · Nimbus Bold"}, {"latin.medium", "Medium · FSSinclair-Medium"}, {"latin.regular", "Regular · FSSinclair"}}
	case "ru":
		return []slotRow{{"ru.header", "Header · Nimbus Bold"}, {"ru.medium", "Medium · TT Supermolot Neue Medium"}}
	case "sc":
		return []slotRow{{"sc.bold", "粗体 · XiangHe SC Bold"}, {"sc.regular", "常规 · Ying Hei PRC W5"}}
	case "tc":
		return []slotRow{{"tc.bold", "粗体 · XiangHe TC Bold"}, {"tc.regular", "常规 · MJNgaiHK-Medium"}}
	case "jp":
		return []slotRow{{"jp.bold", "粗体 · MOT-Folk Pro B"}, {"jp.regular", "常规 · MOT-Kakumin Pro R"}}
	case "ko":
		return []slotRow{{"ko.yoon", "Yoon Gothic 730"}, {"ko.coresans", "Core Sans"}}
	default:
		return nil
	}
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

func (a *application) slotSummary() string {
	n := 0
	for _, lang := range gameLanguages {
		if !slices.Contains(a.settings.Languages, lang) {
			continue
		}
		for _, row := range languageSlots(lang) {
			if !a.settings.SlotKeep[row.id] {
				n++
			}
		}
	}
	if n == 0 {
		return a.t("adv.summary.original")
	}
	return a.t("adv.summary.custom", "count", itoa(n))
}

func (a *application) modeSummary() string {
	var modes []string
	for _, lang := range []string{"sc", "tc", "jp", "ko"} {
		if slices.Contains(a.settings.Languages, lang) {
			modes = append(modes, a.effectiveMode(lang))
		}
	}
	if len(modes) == 0 {
		return a.t("adv.off")
	}
	same := true
	for _, mode := range modes[1:] {
		if mode != modes[0] {
			same = false
		}
	}
	if same {
		return a.t("mode.short." + modes[0])
	}
	n := 0
	for _, mode := range modes {
		if mode == "complete" {
			n++
		}
	}
	return a.t("adv.summary.custom", "count", itoa(n))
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
	parts := ui.SegmentedBase(c.Key("mode-"+lang), choice, len(labels))
	parts.Track.FillWidth().MinHeight(44).Gap(6).Padding(0).Label(a.t("group."+lang) + " " + a.t("adv.modes")).Disabled(a.busy).Children(func() {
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
	if parts.Track.Changed() {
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

func (a *application) advancedPanels(c *ui.Context) {
	a.advancedSection(c, "slots", a.t("adv.slots"), a.slotSummary(), &a.openSlots, func() {
		shown := false
		for _, lang := range gameLanguages {
			if !slices.Contains(a.settings.Languages, lang) {
				continue
			}
			shown = true
			ui.Text(c, a.t("group."+lang)).FontSize(13).FontWeight(700)
			a.languageFontRow(c, lang)
			if !a.settings.MatchWeights && len(a.members()) <= 1 {
				muted(c, a.t("slot.sameface"), 12)
			}
			for _, row := range languageSlots(lang) {
				ui.Text(c, row.title).FontSize(13).FontWeight(600)
				ui.Text(c, a.slotSourceLabel(row.id)).FontSize(12).TextColor(cSoft)
				a.slotBindButtons(c, row.id)
			}
		}
		if !shown {
			muted(c, a.t("adv.slots.empty"), 12)
		}
	})
	a.advancedSection(c, "modes", a.t("adv.modes"), a.modeSummary(), &a.openModes, func() {
		shown := false
		for _, lang := range []string{"sc", "tc", "jp", "ko"} {
			if !slices.Contains(a.settings.Languages, lang) {
				continue
			}
			shown = true
			ui.Text(c, a.t("group."+lang)).FontSize(13).FontWeight(700)
			a.modeButtons(c, lang)
		}
		if !shown {
			muted(c, a.t("adv.slots.empty"), 12)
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

func (a *application) languageFontRow(c *ui.Context, lang string) {
	path := ""
	if a.settings.LangFonts != nil {
		path = a.settings.LangFonts[lang].Path
	}
	label := a.t("lang.inherit")
	if path != "" {
		label = filepath.Base(path)
	}
	ui.Row(c.Key("lang-font-" + lang)).AlignItems(ui.Center).Gap(8).MinWidth(0).Children(func() {
		ui.Text(c, a.t("lang.font")).FontSize(12).FontWeight(700).Shrink(0)
		ui.Text(c, label).FontSize(12).TextColor(cText).SingleLine().Grow(1).MinWidth(0)
		if ui.Button(c.Key("choose-lang-"+lang), a.t("lang.pick")).Height(30).Padding(0, 10).Disabled(a.busy).Clicked() {
			a.chooseLanguageFont(lang)
		}
		if path != "" && ui.Button(c.Key("clear-lang-"+lang), a.t("lang.clear")).Height(30).Padding(0, 10).Disabled(a.busy).Clicked() {
			delete(a.settings.LangFonts, lang)
			a.changed(false)
		}
	})
}

func (a *application) slotIsKeep(id string) bool {
	_, _, kept := pipeline.SlotChoice(a.settings.SlotBind, a.settings.SlotKeep, id, 0)
	return kept
}

func (a *application) slotTier(id string) int {
	tier, _, kept := pipeline.SlotChoice(a.settings.SlotBind, a.settings.SlotKeep, id, 0)
	if kept {
		return 0
	}
	return tier
}

func (a *application) langPath(lang string) string {
	if a.settings.LangFonts == nil {
		return ""
	}
	return a.settings.LangFonts[lang].Path
}

func (a *application) slotSourceLabel(id string) string {
	lang := id
	if dot := stringsLast(id); dot >= 0 {
		lang = id[:dot]
	}
	own := a.langPath(lang) != ""
	if a.slotIsKeep(id) {
		return a.t("slot.keep")
	}
	if !own && len(a.members()) > 1 {
		tier, member, _ := pipeline.SlotChoice(a.settings.SlotBind, a.settings.SlotKeep, id, 0)
		if member >= 0 {
			index := 0
			if member < len(a.members())-1 {
				index = member + 1
			}
			return a.members()[index].Name + " · " + a.t("weight.original")
		}
		if lang == "ko" && a.settings.SlotBind[id] == "" {
			return a.t("weight.auto") + " · " + a.t("weight.toggle")
		}
		for _, row := range a.weightRows() {
			if row.Target == tier {
				return a.tierName(tier) + " · " + row.Source + " · " + row.Badge
			}
		}
	}
	if !a.settings.MatchWeights {
		if own {
			return a.t("slot.use_lang") + " · " + filepath.Base(a.langPath(lang))
		}
		return a.t("slot.use")
	}
	tier := a.slotTier(id)
	if own {
		return a.t("slot.fromlang", "tier", a.tierName(tier)) + " · " + filepath.Base(a.langPath(lang))
	}
	for _, row := range a.weightRows() {
		if row.Target != tier {
			continue
		}
		switch row.Kind {
		case "synthetic":
			return a.t("slot.synthbold", "tier", strconv.Itoa(tier))
		case "reduction":
			return a.t("slot.synththin", "tier", strconv.Itoa(tier))
		case "variable":
			return a.tierName(tier) + " · " + row.Badge
		}
	}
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

func (a *application) slotBindButtons(c *ui.Context, id string) {
	type choice struct{ id, label string }
	var choices []choice
	showTiers := a.settings.MatchWeights || len(a.members()) > 1 && a.langPath(strings.SplitN(id, ".", 2)[0]) == ""
	if showTiers {
		choices = []choice{{"", a.t("weight.auto")}, {"400", a.t("slot.tier.400")}, {"500", a.t("slot.tier.500")}, {"700", a.t("slot.tier.700")}, {"keep", a.t("slot.keep")}}
	} else {
		choices = []choice{{"", a.t("slot.use")}, {"keep", a.t("slot.keep")}}
	}
	current := a.settings.SlotBind[id]
	if a.settings.SlotKeep[id] {
		current = "keep"
	}
	ui.Row(c.Key("bind-" + id)).Gap(6).Wrap().Children(func() {
		for _, item := range choices {
			on := current == item.id
			fill, line, ink := cChip, cFieldLine, cText
			if on {
				fill, line, ink = cYellow, cYellow, cGround
			}
			picked := item.id
			if ui.Button(c.Key("bind-"+id+"-"+picked), item.label).MinHeight(32).Padding(4, 8).Background(fill).Border(1, line).TextColor(ink).Disabled(a.busy).Clicked() && !on {
				a.setSlotBind(id, picked)
			}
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
	a.changed(false)
}

func stringsLast(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '.' {
			return i
		}
	}
	return -1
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

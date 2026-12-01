package mygoapp

import (
	"slices"

	"github.com/egoist/mygo/ui"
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

var atlasModeOrder = []string{"replace", "append", "complete"}

func (a *application) effectiveMode(lang string) string {
	mode := ""
	if a.settings.AtlasModes != nil {
		mode = a.settings.AtlasModes[lang]
	}
	if mode == "" && lang == "sc" && a.settings.CompleteSC {
		mode = "complete"
	}
	if mode == "" {
		return "replace"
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
		if mode != "replace" {
			n++
		}
	}
	if n == 0 {
		return a.t("mode.short.replace")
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
	labels := []string{a.t("mode.short.replace"), a.t("mode.short.append"), a.t("mode.short.complete")}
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
			for _, row := range languageSlots(lang) {
				use := a.usePtr(row.id)
				note := a.t("slot.keep")
				if *use {
					note = a.t("slot.use")
				}
				a.switchRow(c, "use-"+row.id, use, row.title, note, false)
				a.rememberUse(row.id, *use)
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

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

func (a *application) keepPtr(id string) *bool {
	if a.slotFlags == nil {
		a.slotFlags = map[string]*bool{}
	}
	if a.slotFlags[id] == nil {
		value := false
		if a.settings.SlotKeep != nil {
			value = a.settings.SlotKeep[id]
		}
		a.slotFlags[id] = &value
	}
	return a.slotFlags[id]
}

func (a *application) rememberKeep(id string, keep bool) {
	if a.settings.SlotKeep == nil {
		a.settings.SlotKeep = map[string]bool{}
	}
	if keep {
		a.settings.SlotKeep[id] = true
	} else {
		delete(a.settings.SlotKeep, id)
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
	custom := 0
	for _, lang := range []string{"sc", "tc", "jp", "ko"} {
		if !slices.Contains(a.settings.Languages, lang) {
			continue
		}
		mode := a.settings.AtlasModes[lang]
		if lang == "sc" && mode == "" && a.settings.CompleteSC {
			mode = "complete"
		}
		if mode != "" && mode != "replace" {
			custom++
		}
	}
	if custom == 0 {
		return a.t("mode.replace")
	}
	return a.t("adv.summary.custom", "count", itoa(custom))
}

func (a *application) advancedPanels(c *ui.Context) {
	muted(c, a.slotSummary(), 12)
	ui.Collapsible(c, a.t("adv.slots"), &a.openSlots, func() {
		shown := false
		for _, lang := range gameLanguages {
			if !slices.Contains(a.settings.Languages, lang) {
				continue
			}
			shown = true
			ui.Text(c, a.t("group."+lang)).FontSize(13).FontWeight(700)
			for _, row := range languageSlots(lang) {
				keep := a.keepPtr(row.id)
				a.switchRow(c, "keep-"+row.id, keep, row.title, a.t("slot.keep"), false)
				a.rememberKeep(row.id, *keep)
			}
		}
		if !shown {
			muted(c, a.t("adv.slots.empty"), 12)
		}
	})
	muted(c, a.modeSummary(), 12)
	ui.Collapsible(c, a.t("adv.modes"), &a.openModes, func() {
		for _, lang := range []string{"sc", "tc", "jp", "ko"} {
			if !slices.Contains(a.settings.Languages, lang) {
				continue
			}
			ui.Text(c, a.t("group."+lang)).FontSize(13).FontWeight(700)
			mode := a.settings.AtlasModes[lang]
			if lang == "sc" && mode == "" && a.settings.CompleteSC {
				mode = "complete"
			}
			if mode == "" {
				mode = "replace"
			}
			for _, choice := range []struct{ id, key string }{{"replace", "mode.replace"}, {"append", "mode.append"}, {"complete", "mode.complete"}} {
				selected := mode == choice.id
				if ui.ToggleBase(c.Key("mode-"+lang+"-"+choice.id), &selected).MinHeight(36).Label(a.t(choice.key)).Disabled(a.busy).Children(func() {
					ui.Text(c, a.t(choice.key)).FontSize(13)
				}).Changed() && selected {
					if a.settings.AtlasModes == nil {
						a.settings.AtlasModes = map[string]string{}
					}
					a.settings.AtlasModes[lang] = choice.id
					if lang == "sc" {
						a.settings.CompleteSC = choice.id == "complete"
					}
					a.changed(false)
				}
			}
			muted(c, a.t("mode.note."+lang), 11)
		}
	})
	muted(c, a.onOff(a.settings.ReplaceEmoji || a.settings.IncludeSymbols), 12)
	ui.Collapsible(c, a.t("adv.emoji"), &a.openEmoji, func() {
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
	muted(c, specialSummary, 12)
	ui.Collapsible(c, a.t("adv.faction"), &a.openFaction, func() {
		a.switchRow(c, "steelworks", &a.settings.ReplaceSteelworks, "Steelworks", a.t("faction.note"), false)
		a.switchRow(c, "illuminate", &a.settings.ReplaceIlluminate, "IlluminateScript1", a.t("faction.note"), false)
		a.switchRow(c, "cyborg", &a.settings.ReplaceCyborg, "cyborgstyle", a.t("faction.note"), false)
	})
	muted(c, a.onOff(a.settings.StripEmptyGlyphs), 12)
	ui.Collapsible(c, a.t("adv.empty"), &a.openEmpty, func() {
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

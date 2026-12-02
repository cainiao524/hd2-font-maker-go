package mygoapp

import (
	"slices"
	"strings"

	"hd2font/native/internal/pipeline"
)

func (a *application) originalSlot(id string) (GameFont, bool) {
	for _, f := range a.gameFonts {
		if slices.Contains(f.Slots, id) {
			return f, true
		}
	}
	return GameFont{}, false
}

func (a *application) previewTextPage() string {
	pages := samplePages(a.settings.PreviewText)
	a.samplePage = max(0, min(a.samplePage, len(pages)-1))
	return pages[a.samplePage]
}

func (a *application) previewForSelection() (PreviewRequest, bool) {
	a.previewHint = ""
	req := PreviewRequest{Font: a.settings.Font, Text: a.previewTextPage(), Weight: a.previewWeight, MatchWeights: a.settings.MatchWeights, ProcessOutlines: a.settings.ProcessOutlines, Width: 1000, Height: 480}
	if a.previewGroup != "" {
		req.Font = a.groupFont(a.previewGroup)
		req.AllFamily = a.langPath(a.previewGroup) != ""
		return req, req.Font.Path != "" && (req.AllFamily || a.fontReady())
	}
	if id := a.previewSlot; id != "" {
		lang, _, _ := strings.Cut(id, ".")
		f, read := a.originalSlot(id)
		_, _, fromMain := pipeline.SlotFontBinding(a.settings.SlotBind[id])
		own := !fromMain && a.langPath(lang) != ""
		if own {
			req.Font = a.settings.LangFonts[lang]
			req.AllFamily = true
		}
		target, idx, raw, kept := pipeline.ResolveSlot(a.settings.SlotBind, a.settings.SlotKeep, id, f.Weight, own, req.Font.AssignedSources(), 1+len(req.Font.Family))
		// Korean slots have no fixed title/body tier. A direct raw face or an
		// explicitly rebound tier needs no original; adapting or resolving a
		// pinned group from the game's weight does.
		bind := a.settings.SlotBind[id]
		needsKoreanWeight := lang == "ko" && ((bind == "" || bind == "auto") && (a.settings.MatchWeights || req.Font.AssignedSources()) || fromMain && !raw && a.settings.MatchWeights)
		if kept || needsKoreanWeight {
			if !read {
				if len(a.gameFonts) == 0 {
					a.previewHint = "preview.need_original"
				} else {
					a.previewHint = "preview.no_original"
				}
				return req, false
			}
		}
		if kept {
			req.GameFolder, req.GameFontID = a.settings.GameFolder, f.ID
			return req, true
		}
		req.Weight, req.SourceIndex, req.SourceRaw = target, idx+1, raw
		if own {
			return req, req.Font.Path != ""
		}
	}
	return req, a.fontReady()
}

func (a *application) previewSlotTitle() string {
	lang, _, _ := strings.Cut(a.previewSlot, ".")
	for _, row := range languageSlots(lang) {
		if row.id == a.previewSlot {
			return a.t("group."+lang) + " · " + a.slotTitle(row)
		}
	}
	return ""
}

func (a *application) selectSlotPreview(id string) {
	a.previewSlot, a.previewGroup = id, ""
	a.done = false
	a.requestPreview()
}

func (a *application) selectGlobalPreview(tier int) {
	a.selectGroupPreview("", tier)
}

func (a *application) selectGroupPreview(lang string, tier int) {
	a.previewSlot, a.previewGroup, a.previewWeight = "", lang, tier
	a.done = false
	a.requestPreview()
}

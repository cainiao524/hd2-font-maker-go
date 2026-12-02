package mygoapp

import (
	"hd2font/native/internal/pipeline"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Selection indexes address faces, but the user removes a whole source file.
func fileIdentity(path string) string { return familyFaceID(FamilyFace{Path: path}) }

func selectionMembers(f FontSelection) []FamilyFace {
	if f.Path == "" {
		return nil
	}
	return append([]FamilyFace{{Path: f.Path, FaceIndex: f.FaceIndex}}, f.Family...)
}

func withoutFont(old FontSelection, path string) (FontSelection, bool) {
	paths := savedFontPaths(old)
	count := len(paths)
	id := fileIdentity(path)
	paths = slices.DeleteFunc(paths, func(p string) bool { return fileIdentity(p) == id })
	if len(paths) == count {
		return old, false
	}
	if len(paths) == 0 {
		return FontSelection{}, true
	}
	retained := map[string]string{}
	for _, p := range paths {
		retained[fileIdentity(p)] = p
	}
	next := FontSelection{Path: paths[0]}
	if len(paths) > 1 {
		next.SelectedFiles = paths
	}
	var foundBase bool
	for _, face := range selectionMembers(old) {
		p, ok := retained[fileIdentity(face.Path)]
		if !ok {
			continue
		}
		if p == next.Path && !foundBase {
			next.FaceIndex, foundBase = face.FaceIndex, true
			continue
		}
		face.Path = p
		next.Family = append(next.Family, face)
	}
	sameBase := fileIdentity(next.Path) == fileIdentity(old.Path) && next.FaceIndex == old.FaceIndex
	if sameBase {
		next.Axes, next.SingleFontWeight = maps.Clone(old.Axes), old.SingleFontWeight
	}
	next.WeightFaces = remapWeightFaces(old, selectionMembers(next))
	for tier, index := range next.WeightFaces {
		if index == -1 && !sameBase { // synthetic override was relative to the previous base
			delete(next.WeightFaces, tier)
		}
	}
	if len(next.WeightFaces) == 0 {
		next.WeightFaces = nil
	}
	for tier, raw := range old.RawWeights {
		_, pinned := old.WeightFaces[tier]
		_, survived := next.WeightFaces[tier]
		if raw && (!pinned || survived) {
			if next.RawWeights == nil {
				next.RawWeights = map[int]bool{}
			}
			next.RawWeights[tier] = true
		}
	}
	if len(next.Family) == 0 {
		next.WeightFaces = singleFacePins(old, next.WeightFaces)
	}
	return next, true
}

// test8's face:N bindings index extra faces, with out-of-range N selecting
// the primary. Keep surviving identities across reordering; release removed
// faces to the automatic language slot. Per-language fonts have their own list.
func remapSlotFaces(bind map[string]string, own map[string]FontSelection, old, next FontSelection) map[string]string {
	if len(bind) == 0 || old.Path == "" {
		return bind
	}
	result := maps.Clone(bind)
	oldMembers, newMembers := selectionMembers(old), selectionMembers(next)
	for slot, value := range bind {
		lang, _, _ := strings.Cut(slot, ".")
		if index, raw, ok := pipeline.SlotFontBinding(value); ok {
			if index >= len(oldMembers) {
				delete(result, slot)
				continue
			}
			id := familyFaceID(oldMembers[index])
			i := slices.IndexFunc(newMembers, func(face FamilyFace) bool { return familyFaceID(face) == id })
			if i < 0 {
				delete(result, slot)
			} else {
				prefix := "adapt:"
				if raw {
					prefix = "raw:"
				}
				result[slot] = prefix + strconv.Itoa(i)
			}
			continue
		}
		number, direct := strings.CutPrefix(value, "face:")
		if !direct || own[lang].Path != "" {
			continue
		}
		n, err := strconv.Atoi(number)
		if err != nil || n < 0 {
			n = 0
		}
		index := 0
		if n < len(old.Family) {
			index = n + 1
		}
		id := familyFaceID(oldMembers[index])
		i := slices.IndexFunc(newMembers, func(f FamilyFace) bool { return familyFaceID(f) == id })
		switch {
		case i < 0:
			delete(result, slot)
		case i == 0:
			result[slot] = "face:" + strconv.Itoa(len(next.Family))
		default:
			result[slot] = "face:" + strconv.Itoa(i-1)
		}
	}
	return result
}

func (a *application) removeFontFile(path string) {
	if a.busy {
		return
	}
	previous := a.settings.Font
	next, removed := withoutFont(previous, path)
	if !removed {
		return
	}
	settings := a.settings
	settings.Font = next
	settings.SlotBind = remapSlotFaces(settings.SlotBind, settings.LangFonts, previous, next)
	reconcileImportedGroups(&settings, previous)
	if next.Path == "" && settings.ModName == a.lastAutoMod {
		settings.ModName = ""
	}
	// Persist the user's removal even if a different, still-selected file
	// is missing on reload. Cache files and source files are never unlinked.
	if err := SaveSettings(a.settingsPath, settings); err != nil {
		a.setError("error.failed", err)
		return
	}
	if f, ok := a.backend.(interface{ ForgetFont(string) }); ok {
		f.ForgetFont(path)
	}
	a.settings, a.fontDraft = settings, next.Path
	a.importedFonts = slices.DeleteFunc(a.importedFonts, func(info FontInfo) bool { return fileIdentity(info.Path) == fileIdentity(path) })
	a.faces, a.facesPath, a.faceName, a.sourceFace = nil, "", "", FamilyFace{}
	a.errorKey, a.errorDetail, a.statusKey = "", "", "status.initial"
	a.done, a.manualWeights = false, false
	a.dirtyAt = time.Time{}
	if next.Path == "" {
		a.importedFonts, a.lastAutoMod = nil, ""
	} else if len(a.importedFonts) == len(savedFontPaths(next)) {
		for _, info := range a.importedFonts {
			if info.Path != next.Path {
				continue
			}
			for _, face := range info.Faces {
				if face.Index == next.FaceIndex {
					a.sourceFace = candidate(info.Path, face)
					a.syncSourceView()
					a.settings.Font.Axes = axisValues(face, next.Axes)
					a.updateModName()
					a.statusKey = "status.imported"
					a.changed(true)
					return
				}
			}
		}
	}
	a.requestPreview() // cancel and invalidate any queued preview of the removed font
	if next.Path != "" {
		a.inspectFont(next.Path)
	}
}

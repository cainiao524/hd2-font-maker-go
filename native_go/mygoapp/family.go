package mygoapp

import (
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"hd2font/native/internal/inventory"
)

// weightTargets are the rows shown for weight sources; game weights map onto
// them with inventory.WeightRow.
var weightTargets = []int{400, 500, 700}

func styleOf(s FaceStyle) inventory.Style {
	return inventory.Style{Family: s.Family, Subfamily: s.Subfamily, Weight: uint16(s.Weight), Width: uint16(s.Width), Italic: s.Italic}
}

// candidate returns face of the file at path as a family member.
func candidate(path string, face FontFace) FamilyFace {
	return FamilyFace{Path: path, FaceIndex: face.Index, Name: faceStyleName(face.Style, face.Name), Style: face.Style}
}

func faceStyleName(s FaceStyle, fallback string) string {
	if name := strings.TrimSpace(s.Family + " " + s.Subfamily); name != "" {
		return name
	}
	return fallback
}

// familyOf collects every face in explicitly imported files. Family, width,
// slope and variable axes do not restrict manual weight assignments.
func familyOf(path string, faces []FontFace, selected FontFace, extra ...FontInfo) []FamilyFace {
	members := []FamilyFace{candidate(path, selected)}
	// Faces of equal weight all stay: they may cover different characters.
	id := familyFaceID
	seen := map[string]bool{id(members[0]): true}
	add := func(m FamilyFace) {
		if !seen[id(m)] {
			seen[id(m)] = true
			members = append(members, m)
		}
	}
	for _, face := range faces {
		if face.Index != selected.Index {
			add(candidate(path, face))
		}
	}
	for _, info := range extra {
		for _, face := range info.Faces {
			add(candidate(info.Path, face))
		}
	}
	return members
}

// syncSourceView follows the chosen base when another selected file supplies it.
func (a *application) syncSourceView() {
	for _, info := range a.importedFonts {
		if info.Path == a.settings.Font.Path {
			a.faces, a.facesPath = info.Faces, info.Path
			break
		}
	}
	for _, face := range a.faces {
		if a.isSource(face) {
			a.faceName = faceLabel(face)
		}
	}
}

// applyFamily anchors matched weights at the member closest to 400. Without
// weight matching, the explicitly selected first member stays the source.
func (a *application) applyFamily(members []FamilyFace) {
	if len(members) == 0 {
		return
	}
	primary := 0
	compatible := true
	for _, member := range members {
		compatible = compatible && inventory.SameFamily(styleOf(members[0].Style), styleOf(member.Style))
	}
	if a.settings.MatchWeights && compatible {
		weights := make([]uint16, len(members))
		for i, m := range members {
			weights[i] = uint16(m.Style.Weight)
		}
		primary, _ = inventory.PickWeight(weights, 400)
	}
	source := members[primary]
	a.settings.Font.Path, a.settings.Font.FaceIndex = source.Path, source.FaceIndex
	a.settings.Font.Family = nil
	for i, m := range members {
		if i != primary {
			a.settings.Font.Family = append(a.settings.Font.Family, m)
		}
	}
	a.settings.Font.WeightFaces = nil
	a.settings.Font.RawWeights = nil
	// Independent body and title fonts initially follow their import order.
	if !compatible && len(members) == 2 && members[0].Path != members[1].Path {
		a.settings.Font.WeightFaces = map[int]int{400: 0, 500: 0, 700: 1}
	}
	a.settings.Font.SingleFontWeight = 0
	a.sourceFace = source
}

// members returns the source followed by its Family, as the pipeline indexes them.
func (a *application) members() []FamilyFace {
	return append([]FamilyFace{a.sourceFace}, a.settings.Font.Family...)
}

// Imported files are stored in Fonts/<sha256>/<original filename>. A renamed
// copy in that same content-addressed store is still the same face. This also
// recognizes duplicate entries in settings saved by older versions, without
// reading large font files on the UI thread.
func familyFaceID(face FamilyFace) string {
	path := filepath.Clean(face.Path)
	dir := filepath.Dir(path)
	hash := filepath.Base(dir)
	if len(hash) == 64 && strings.EqualFold(filepath.Base(filepath.Dir(dir)), "Fonts") {
		if _, err := hex.DecodeString(hash); err == nil {
			path = "sha256:" + strings.ToLower(hash)
		}
	}
	return fmt.Sprintf("%s#%d", path, face.FaceIndex)
}

// remapWeightFaces keeps manual choices attached to the same stored face when
// rediscovery changes the member order. Removed faces return to automatic.
func remapWeightFaces(previous FontSelection, members []FamilyFace) map[int]int {
	old := append([]FamilyFace{{Path: previous.Path, FaceIndex: previous.FaceIndex}}, previous.Family...)
	var pins map[int]int
	for target, index := range previous.WeightFaces {
		mapped := -2
		if index == -1 {
			mapped = -1 // synthetic emphasis always refers to the current base
		} else if index >= 0 && index < len(old) {
			for i, member := range members {
				if familyFaceID(member) == familyFaceID(old[index]) {
					mapped = i
					break
				}
			}
		}
		if mapped >= -1 {
			if pins == nil {
				pins = make(map[int]int)
			}
			pins[target] = mapped
		}
	}
	return pins
}

type weightRow struct {
	Target int
	Source string
	Badge  string
	Kind   string // native, synthetic or variable
}

// weightRows describes what each weight row will be drawn with, using the
// same choice the pipeline makes.
func (a *application) weightRows() []weightRow {
	var rows []weightRow
	members := a.members()
	variableBase := len(a.memberAxes(members[0])) != 0
	weights := make([]uint16, len(members))
	for i, member := range members {
		weights[i] = uint16(member.Style.Weight)
	}
	for _, target := range weightTargets {
		asDrawn := a.settings.Font.RawWeights[target]
		index, _, method := inventory.ResolveWeight(weights, a.settings.Font.WeightFaces, target, a.settings.Font.SingleFontWeight, a.settings.MatchWeights, asDrawn, variableBase)
		row := weightRow{target, members[index].Name, a.t("weight.native"), "native"}
		if !a.settings.MatchWeights || asDrawn {
			rows = append(rows, row)
			continue
		}
		switch method {
		case "synthetic_reduction", "family_synthetic_reduction":
			row.Badge, row.Kind = a.t("weight.synthetic_thin"), "reduction"
		case "synthetic_emphasis", "family_synthetic_emphasis":
			row.Badge, row.Kind = a.t("weight.synthetic"), "synthetic"
		}
		for _, axis := range a.memberAxes(members[index]) {
			if axis.Tag != "wght" {
				continue
			}
			base := axis.Default
			if value, ok := a.settings.Font.Axes["wght"]; index == 0 && ok {
				base = value
			}
			value := inventory.WeightCoordinate(axis.Min, axis.Default, axis.Max, base, target, len(members) > 1)
			row.Badge, row.Kind = a.t("weight.variable", "value", fmt.Sprint(value)), "variable"
			break
		}
		rows = append(rows, row)
	}
	return rows
}

func (a *application) memberAxes(member FamilyFace) []AxisInfo {
	basePath := a.facesPath
	if basePath == "" {
		basePath = a.settings.Font.Path
	}
	infos := append([]FontInfo{{Path: basePath, Faces: a.faces}}, a.importedFonts...)
	for _, info := range infos {
		if info.Path != member.Path {
			continue
		}
		for _, face := range info.Faces {
			if face.Index == member.FaceIndex {
				return face.Axes
			}
		}
	}
	return nil
}

// familyLine summarizes where the faces came from for the font card.
func (a *application) familyLine() string {
	members := a.members()
	if len(members) == 1 {
		return filepath.Base(members[0].Path)
	}
	files := map[string]bool{}
	var styles []string
	for _, m := range members {
		files[m.Path] = true
		styles = append(styles, m.Name)
	}
	return a.t("font.family_files", "count", fmt.Sprint(len(files)), "styles", a.list(styles))
}

// autoModName names the package after the font family unless the user named it.
func (a *application) autoModName() string {
	family := strings.TrimSpace(a.sourceFace.Style.Family)
	if family == "" {
		family = strings.TrimSuffix(filepath.Base(a.sourceFace.Path), filepath.Ext(a.sourceFace.Path))
	}
	return a.t("output.mod_default", "family", family)
}

// isSource reports whether face, of the imported file, is the selection's source.
func (a *application) isSource(face FontFace) bool {
	path := a.facesPath
	if path == "" {
		path = a.settings.Font.Path
	}
	return a.settings.Font.Path == path && a.settings.Font.FaceIndex == face.Index
}

// updateModName follows the font with the automatic name unless the user named
// the package.
func (a *application) updateModName() {
	auto := a.autoModName()
	if a.settings.ModName == "" || a.settings.ModName == a.lastAutoMod {
		a.settings.ModName = auto
	}
	a.lastAutoMod = auto
}

// memberLabels names each family member for the manual weight menu, adding the
// file and face when two members share a name.
func (a *application) memberLabels() []string {
	members := a.members()
	count := map[string]int{}
	for _, m := range members {
		count[m.Name]++
	}
	labels := make([]string, len(members))
	for i, m := range members {
		labels[i] = m.Name
		if count[m.Name] > 1 {
			labels[i] = fmt.Sprintf("%s (%s #%d)", m.Name, filepath.Base(m.Path), m.FaceIndex+1)
		}
	}
	return labels
}

// hasOtherFaces enables choosing a different primary face of a collection.
func (a *application) hasOtherFaces() bool {
	return len(a.faces) > 1
}

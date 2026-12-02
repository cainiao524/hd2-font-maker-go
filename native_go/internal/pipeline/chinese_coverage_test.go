package pipeline

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"hd2font/native/internal/archiveio"
	"hd2font/native/internal/atlas"
	"hd2font/native/internal/inventory"
)

func v13ScopeFixture(t *testing.T) (*inventory.Inventory, Options) {
	t.Helper()
	inv, options := pipelineFixture(t)
	// Use the complete original cmap for SC/TC baked tables. This is the only
	// Chinese UI source used by 1.3; custom-only and full-Han characters remain
	// outside the atlas key set.
	for _, r := range inv.Resources {
		group, known := inventory.AtlasGroup(r.Archive)
		if !known || r.Kind != "font" || (group != "sc" && group != "tc") {
			continue
		}
		keys := map[uint32]bool{0: true}
		for _, face := range inv.Groups[group] {
			for cp := range face.Chars {
				keys[uint32(cp)] = true
			}
		}
		r.Payload = bakedFixture(sortedKeys(keys))
		r.Entry.MainSize = uint32(len(r.Payload))
	}
	for _, item := range []struct {
		archive, name, group string
		cp                   rune
		baked                bool
	}{
		{"f7b9c03fff72ffd3", "FolkPro Synthetic", "jp", 0x3042, true},
		{"9212d7034dc5d55a", "Yoon Synthetic", "ko", 0xac00, true},
		{"a000000000000001", "Noto Sans Arabic Synthetic", "arabic", 0x0645, false},
		{"a000000000000002", "Noto Sans Bengali Synthetic", "bengali", 0x09ac, false},
		{"a000000000000003", "Noto Sans Devanagari Synthetic", "devanagari", 0x0915, false},
		{"a000000000000004", "Noto Sans Thai Synthetic", "thai", 0x0e01, false},
		{"1111111111111111", "Emoji Synthetic", "emoji", 0x1f601, false},
		{"2222222222222222", "Steelworks Synthetic", "special", 0xe001, false},
	} {
		face := faceFixture(t, item.name, 400, '?', 'A', item.cp)
		inv.Faces[face.Digest] = face
		inv.FaceOrder = append(inv.FaceOrder, face.Digest)
		inv.Groups[face.Group] = append(inv.Groups[face.Group], face)
		inv.Resources = append(inv.Resources, resourceFixture(item.archive, "ttf", 4, wrappedFont(face), face))
		if item.baked {
			inv.Resources = append(inv.Resources,
				resourceFixture(item.archive, "font", 5, bakedFixture([]uint32{0, '?', 'A', uint32(item.cp)})),
				resourceFixture(item.archive, "texture", 6, textureFixture()))
		}
	}

	var faces []*inventory.Face
	var parts []archiveio.RuntimePart
	for _, group := range []string{"latin", "sc", "tc", "jp", "ko", "arabic", "bengali", "devanagari", "thai", "emoji", "special"} {
		face := inv.Groups[group][0]
		faces = append(faces, face)
		parts = append(parts, archiveio.RuntimePart{Data: face.Data, Metrics: [3]float32{1, 2, 3}})
	}
	runtime, err := archiveio.MakeRuntime(make([]byte, 40), parts)
	if err != nil {
		t.Fatal(err)
	}
	inv.Resources = append(inv.Resources, resourceFixture("3333333333333333", "runtime_font", 9, runtime, faces...))
	return inv, options
}

func coverageByGroup(report *Report) map[string]inventory.Coverage {
	rows := make(map[string]inventory.Coverage, len(report.Coverage))
	for _, row := range report.Coverage {
		rows[row.Group] = row
	}
	return rows
}

func TestV13LanguagePlanDoesNotExpandSupplementalGroups(t *testing.T) {
	inv, options := v13ScopeFixture(t)
	raw, err := inventory.InspectFace(mustReadFile(t, options.FontPath))
	if err != nil {
		t.Fatal(err)
	}
	selected, coverage, err := inventory.LanguagePlan(inv, raw, options.FontPath, 0, []string{"sc"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 1 || selected["sc"].Path == "" || selected["latin"].Path != "" {
		t.Fatalf("SC scope = %v, want sc only", selected)
	}
	latinRow := coverageIndex(coverage, "latin")
	if latinRow.Selected || latinRow.Reason != "outside_language_scope" {
		t.Fatalf("SC selected Latin: %+v", latinRow)
	}
	for _, group := range []string{"tc", "jp", "ko", "arabic", "bengali", "devanagari", "thai", "emoji", "special"} {
		row := coverageIndex(coverage, group)
		if row.Selected || row.Reason != "outside_language_scope" {
			t.Errorf("unselected %s expanded scope: %+v", group, row)
		}
	}
}

func coverageIndex(rows []inventory.Coverage, group string) inventory.Coverage {
	for _, row := range rows {
		if row.Group == group {
			return row
		}
	}
	return inventory.Coverage{Group: group}
}

func TestV13BuildUsesExactScopeAndFallbackSources(t *testing.T) {
	inv, options := v13ScopeFixture(t)
	options.Languages = []string{"sc"}
	generator := &fakeAtlas{}
	report, err := build(context.Background(), inv, &fakeOps{}, options, nil, generator.generate)
	if err != nil {
		t.Fatal(err)
	}
	if report.Version != "2.2.8-preview.1" || report.EngineProfile != "python-1.3.7-parity-v1" {
		t.Fatalf("wrong product profile: %s / %s", report.Version, report.EngineProfile)
	}
	coverage := coverageByGroup(report)
	if !coverage["sc"].Selected {
		t.Error("required group sc was not selected")
	}
	for _, group := range []string{"latin", "tc", "jp", "ko", "arabic", "bengali", "devanagari", "thai", "emoji", "special"} {
		if coverage[group].Selected {
			t.Errorf("outside-scope group %s was selected", group)
		}
	}

	atlasGroups := make(map[string]bool)
	for _, row := range report.Atlases {
		atlasGroups[row.Group] = true
	}
	if !slices.Equal(func() []string {
		var groups []string
		for group := range atlasGroups {
			groups = append(groups, group)
		}
		slices.Sort(groups)
		return groups
	}(), []string{"sc"}) {
		t.Fatalf("atlas groups = %v, want sc", atlasGroups)
	}

	files := zipContents(t, options.OutputZIP)
	for _, archive := range []string{"0de4b81e19a79aa8", "41c8eff8188e4862", "c0b7644cc5c4aaa8", "f7b9c03fff72ffd3", "9212d7034dc5d55a", "a000000000000001"} {
		if _, ok := files["Fonts/"+archive+".patch_0"]; ok {
			t.Errorf("outside-scope archive %s was emitted", archive)
		}
	}
	_, scPayload, _, _ := savedResource(t, files, "09caa46bc556e38f", 4)
	sc, err := inventory.InspectFace(scPayload[16:])
	if err != nil {
		t.Fatal(err)
	}
	for _, cp := range []rune{'?', 'A', 0x4e2d, 0x4e8c, 0x1f600} {
		if _, ok := sc.Chars[cp]; !ok {
			t.Errorf("SC output lost complete custom source U+%04X", cp)
		}
	}
	for _, cp := range []rune{0x4e09, 0x570b, 0x5708} {
		if _, ok := sc.Chars[cp]; !ok {
			t.Errorf("SC output lost its SC/TC fallback U+%04X", cp)
		}
	}
	_, runtime, _, _ := savedResource(t, files, "3333333333333333", 9)
	parts, err := archiveio.RuntimeParts(runtime)
	if err != nil {
		t.Fatal(err)
	}
	var originalRuntime *inventory.Resource
	for _, r := range inv.Resources {
		if r.Kind == "runtime_font" {
			originalRuntime = r
		}
	}
	old, err := archiveio.RuntimeParts(originalRuntime.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(parts[0].Data, old[0].Data) {
		t.Fatal("SC-only replaced the Latin runtime slot")
	}
	if bytes.Equal(parts[1].Data, old[1].Data) {
		t.Fatal("SC-only left the selected SC runtime slot unchanged")
	}
}

func TestV13FallbackSetsGroupOnlyByStyledDigest(t *testing.T) {
	inv, options := v13ScopeFixture(t)
	options.Languages = []string{"latin", "sc", "tc", "jp", "ko"}
	options.MatchWeights = false
	generator := &fakeAtlas{}
	if _, err := build(context.Background(), inv, &fakeOps{}, options, nil, generator.generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, options.OutputZIP)
	_, payload, _, _ := savedResource(t, files, "41c8eff8188e4862", 4)
	face, err := inventory.InspectFace(payload[16:])
	if err != nil {
		t.Fatal(err)
	}
	// 1.3 keys fallback_sets by styled face digest. These source weights all
	// resolve to the same styled digest, so even Latin receives the selected
	// SC/TC/JP/KO original repertoires.
	for _, cp := range []rune{'?', 'A', 0x4e2d, 0x4e8c, 0x4e09, 0x570b, 0x5708, 0x3042, 0xac00, 0x1f600} {
		if _, ok := face.Chars[cp]; !ok {
			t.Errorf("shared styled fallback set lost U+%04X", cp)
		}
	}
	for _, cp := range []rune{0x0645, 0x09ac, 0x0915, 0x0e01, 0x1f601} {
		if _, ok := face.Chars[cp]; ok {
			t.Errorf("out-of-scope auxiliary glyph U+%04X entered shared font", cp)
		}
	}
}

func TestV13AtlasKeysAndSourcesFollowReference(t *testing.T) {
	inv, options := v13ScopeFixture(t)
	options.Languages = []string{"latin", "sc", "tc", "jp", "ko"}
	generator := &fakeAtlas{}
	report, err := build(context.Background(), inv, &fakeOps{}, options, nil, generator.generate)
	if err != nil {
		t.Fatal(err)
	}
	if report.Version != "2.2.8-preview.1" || report.EngineProfile != "python-1.3.7-parity-v1" {
		t.Fatalf("wrong 1.3 product profile: %s / %s", report.Version, report.EngineProfile)
	}
	files := zipContents(t, options.OutputZIP)
	customFace, err := inventory.InspectFace(mustReadFile(t, options.FontPath))
	if err != nil {
		t.Fatal(err)
	}
	customChars := customFace.Chars
	// Every sheet keeps its own baked keys: no Simplified/Traditional union is
	// copied into Latin or between languages.
	expectations := map[string]string{
		"41c8eff8188e4862": "latin",
		"09caa46bc556e38f": "sc",
		"c0b7644cc5c4aaa8": "tc",
		"f7b9c03fff72ffd3": "jp",
		"9212d7034dc5d55a": "ko",
	}
	for archive, group := range expectations {
		var baked []*inventory.Resource
		for _, r := range inv.Resources {
			if r.Archive == archive && r.Kind == "font" {
				baked = append(baked, r)
			}
		}
		want, err := archiveKeys(baked, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, payload, _, _ := savedResource(t, files, archive, 5)
		got, err := atlas.GlyphKeys(payload)
		if err != nil {
			t.Fatal(err)
		}
		// Append mode adds only characters the custom font draws; Latin adds none.
		for _, cp := range want {
			if !slices.Contains(got, cp) {
				t.Errorf("%s lost baked key U+%04X", group, cp)
			}
		}
		for _, cp := range got {
			if slices.Contains(want, cp) {
				continue
			}
			if _, custom := customChars[rune(cp)]; group == "latin" || !custom {
				t.Errorf("%s keys = %U gained U+%04X, want %U plus custom characters", group, got, cp, want)
			}
		}
		if group != "tc" && slices.Contains(got, uint32(0x570b)) {
			t.Errorf("%s atlas received the Traditional UI key U+570B", group)
		}
	}
	for _, cp := range []uint32{0x3400, 0x20000} {
		for archive := range expectations {
			_, payload, _, _ := savedResource(t, files, archive, 5)
			keys, err := atlas.GlyphKeys(payload)
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(keys, cp) {
				t.Errorf("%s fabricated full-font key U+%04X", archive, cp)
			}
		}
	}

	// Each Chinese sheet puts the styled custom face first and fills its own
	// baked keys from that language's original: U+4E09 from Ying Hei in SC,
	// U+570B and U+5708 from MJNgai in TC. No source may claim a key twice.
	matched := map[string]bool{}
	for _, sources := range generator.calls {
		if len(sources) < 2 || !sources[0].Custom {
			continue
		}
		owner := map[rune]string{}
		for _, source := range sources {
			for _, cp := range source.Charset {
				if _, dup := owner[cp]; dup {
					t.Errorf("duplicate atlas source owner for U+%04X", cp)
				}
				owner[cp] = source.Name
				if cp == 0x4e2d && !source.Custom {
					t.Error("an original shadowed the custom U+4E2D glyph")
				}
			}
		}
		switch {
		case strings.Contains(sources[1].Name, "Ying Hei"):
			if !strings.Contains(owner[0x4e09], "Ying Hei") {
				t.Fatalf("SC sources = %v, want Ying Hei for U+4E09", sources)
			}
			if _, ok := owner[0x570b]; ok {
				t.Fatalf("SC sheet requested the TC-only U+570B: %v", sources)
			}
			matched["sc"] = true
		case strings.Contains(sources[1].Name, "MJNgai"):
			if !strings.Contains(owner[0x570b], "MJNgai") || !strings.Contains(owner[0x5708], "MJNgai") {
				t.Fatalf("TC sources = %v, want MJNgai for U+570B and U+5708", sources)
			}
			matched["tc"] = true
		}
	}
	if !matched["sc"] || !matched["tc"] {
		t.Fatalf("Chinese atlas calls missing: %v", matched)
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

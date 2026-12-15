package fontmeta

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tdewolff/font"
	"hd2font/native/internal/cffconv"
	"hd2font/native/internal/geometry"
	"hd2font/native/internal/sfntio"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testfixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func parse(t *testing.T, data []byte) *sfntio.Font {
	t.Helper()
	f, err := sfntio.Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func encoded(t *testing.T, f *sfntio.Font) []byte {
	t.Helper()
	data, err := f.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func generatedCFF(t *testing.T) []byte {
	t.Helper()
	f := parse(t, fixture(t, "base.otf"))
	var charstrings [][]byte
	for gid := 0; gid < 4; gid++ {
		var path geometry.Path
		if gid > 0 {
			path.MoveTo(20, 0)
			path.CubeTo(100, 700, 400, 700, float64(500+gid), 0)
			path.Close()
		}
		cs, err := cffconv.Encode(path, 600, false)
		if err != nil {
			t.Fatal(err)
		}
		charstrings = append(charstrings, cs)
	}
	var err error
	f.Tables["CFF "], err = cffconv.Table("HD2Custom", charstrings, [4]int16{-10, -20, 600, 700}, 2048)
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint16(f.Tables["OS/2"][62:], 0x1c0)
	binary.BigEndian.PutUint16(f.Tables["head"][44:], 0x1c)
	return encoded(t, f)
}

func TestRegisterPreservesTablesAndCopiesNames(t *testing.T) {
	for _, source := range [][]byte{fixture(t, "donor.ttf"), generatedCFF(t)} {
		for _, name := range []string{"template-ttf.ttf", "template-cff.otf", "template-cid.otf"} {
			t.Run(fmt.Sprintf("%x-%s", source[:4], name), func(t *testing.T) {
				template := read(t, filepath.Join("testdata", name))
				before := append([]byte(nil), source...)
				original := append([]byte(nil), template...)
				out, err := Register(source, template)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(source, before) || !bytes.Equal(template, original) {
					t.Fatal("mutated input")
				}
				a, b := parse(t, source), parse(t, out)
				for tag, table := range a.Tables {
					if tag != "name" && tag != "OS/2" && tag != "head" && tag != "CFF " && !bytes.Equal(table, b.Tables[tag]) {
						t.Fatalf("changed %s", tag)
					}
				}
				names, err := readNames(b.Tables["name"])
				if err != nil {
					t.Fatal(err)
				}
				hash, refHash := sha256.Sum256(source), sha256.Sum256(template)
				if got, want := debugName(names, 3), fmt.Sprintf("HD2Custom-%x-%x", hash[:8], refHash[:6]); got != want {
					t.Fatalf("unique ID %q != %q", got, want)
				}
				if a.Tables["CFF "] != nil {
					x, e := parseCFF(a.Tables["CFF "])
					if e != nil {
						t.Fatal(e)
					}
					y, e := parseCFF(b.Tables["CFF "])
					if e != nil {
						t.Fatal(e)
					}
					if !bytes.Equal(a.Tables["CFF "][x.body:], b.Tables["CFF "][y.body:]) {
						t.Fatal("CFF body bytes changed")
					}
				}
			})
		}
	}
}

func TestAxes(t *testing.T) {
	got, err := Axes(fixture(t, "variable.ttf"), 0)
	want := []Axis{{"wght", 100, 400, 900}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("axes %v %v", got, err)
	}
	got, err = Axes(read(t, filepath.Join("..", "harfbuzz", "testdata", "two-axis.ttf")), 0)
	if err != nil || !reflect.DeepEqual(got, []Axis{{"wght", 100, 400, 900}, {"wdth", 75, 100, 125}}) {
		t.Fatalf("two axes %v %v", got, err)
	}
	if got, err = Axes(fixture(t, "base.ttf"), 0); err != nil || len(got) != 0 {
		t.Fatalf("static axes %v %v", got, err)
	}
	if got, err = Axes(read(t, filepath.Join("..", "harfbuzz", "testdata", "collection.ttc")), 1); err != nil || len(got) != 0 {
		t.Fatalf("collection axes %v %v", got, err)
	}
	for _, index := range []int{-1, 1} {
		if _, err := Axes(fixture(t, "base.ttf"), index); err == nil {
			t.Fatal("accepted invalid face index")
		}
	}
	f := parse(t, fixture(t, "variable.ttf"))
	binary.BigEndian.PutUint16(f.Tables["fvar"][10:], 19)
	if _, err := Axes(encoded(t, f), 0); err == nil {
		t.Fatal("accepted short fvar axis record")
	}
}

func TestNameLanguageTags(t *testing.T) {
	records := []nameRecord{{platform: 0, encoding: 4, language: 0x8000, id: 1, value: encodeUnicode("Family"), languageTag: encodeUnicode("zh-Hant")},
		{platform: 3, encoding: 1, language: 0x409, id: 6, value: encodeUnicode("FamilyPS")}}
	b, err := writeNames(records)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readNames(b)
	if err != nil || !reflect.DeepEqual(got, records) {
		t.Fatalf("language tags %v %v", got, err)
	}
}

func TestRegisterRejectsUnsupportedOutputAndMalformedTables(t *testing.T) {
	ref := fixture(t, "base.ttf")
	if _, err := Register([]byte("bad"), ref); err == nil {
		t.Fatal("accepted malformed SFNT")
	}
	if _, err := Register(read(t, filepath.Join("..", "harfbuzz", "testdata", "cid.otf")), ref); err != nil {
		t.Fatalf("rejected supported CID output: %v", err)
	}
	// Reject global subroutines.
	withGlobal := parse(t, generatedCFF(t))
	cff := withGlobal.Tables["CFF "]
	h, err := parseCFF(cff)
	if err != nil {
		t.Fatal(err)
	}
	badGlobal := append([]byte(nil), cff[:h.globalStart]...)
	badGlobal = append(badGlobal, 0, 1, 1, 1, 2, 11) // 1 global subr: return
	badGlobal = append(badGlobal, cff[h.body:]...)
	withGlobal.Tables["CFF "] = badGlobal
	if _, err := Register(encoded(t, withGlobal), ref); err == nil {
		t.Fatal("accepted CFF with global subroutines")
	}
	// Reject local subroutines (op 19 inside Private DICT).
	withLocal := parse(t, generatedCFF(t))
	cffLocal := append([]byte(nil), withLocal.Tables["CFF "]...)
	cffLocal[len(cffLocal)-1] = 19
	withLocal.Tables["CFF "] = cffLocal
	if _, err := Register(encoded(t, withLocal), ref); err == nil {
		t.Fatal("accepted CFF with local subroutines")
	}
	// Reject partial CID Top DICT (ROS without FDArray/FDSelect).
	badCIDName, _ := makeIndex([][]byte{[]byte("BadCID")})
	badCIDTop, _ := makeIndex([][]byte{{248, 27, 248, 28, 139, 12, 30, 139, 17}}) // ROS(391,392,0), CharStrings 0
	badCIDStrs, _ := makeIndex([][]byte{[]byte("Adobe"), []byte("Identity")})
	badCID := append([]byte{1, 0, 4, 4}, badCIDName...)
	badCID = append(badCID, badCIDTop...)
	badCID = append(badCID, badCIDStrs...)
	badCID = append(badCID, 0, 0)
	partialCID := parse(t, generatedCFF(t))
	partialCID.Tables["CFF "] = badCID
	if _, err := Register(encoded(t, partialCID), ref); err == nil {
		t.Fatal("accepted partial CID Top DICT")
	}
	f := parse(t, ref)
	f.Tables["name"] = []byte{0, 0}
	if _, err := Register(encoded(t, f), ref); err == nil {
		t.Fatal("accepted truncated name table")
	}
	for _, b := range [][]byte{{1, 0, 4, 4}, {1, 0, 4, 4, 0, 1, 0}, {1, 0, 4, 4, 0, 1, 4, 255, 255, 255, 255}} {
		if _, err := parseCFF(b); err == nil {
			t.Fatal("accepted malformed CFF")
		}
	}
	if len(standardStrings) != 391 || standardStrings[0] != ".notdef" || standardStrings[390] != "Semibold" {
		t.Fatal("CFF standard string data")
	}
}

func TestValidateFDSelect(t *testing.T) {
	// Four glyphs, two Font DICTs. Bytes after the mapping are allowed.
	for _, data := range [][]byte{{0, 0, 0, 1, 1, 255}, {3, 0, 2, 0, 0, 0, 0, 2, 1, 0, 4, 255}} {
		if err := validateFDSelect(data, 4, 2); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < len(data)-1; i++ {
			if err := validateFDSelect(data[:i], 4, 2); err == nil {
				t.Errorf("accepted truncated mapping %v", data[:i])
			}
		}
	}
	for name, data := range map[string][]byte{
		"unsupported format":  {4, 0, 0, 0, 0},
		"missing FD format 0": {0, 0, 0, 1, 2},
		"no ranges":           {3, 0, 0, 0, 4},
		"missing first glyph": {3, 0, 1, 0, 1, 0, 0, 4},
		"duplicate range":     {3, 0, 2, 0, 0, 0, 0, 0, 1, 0, 4},
		"unordered ranges":    {3, 0, 3, 0, 0, 0, 0, 3, 1, 0, 2, 0, 0, 4},
		"past last glyph":     {3, 0, 2, 0, 0, 0, 0, 4, 1, 0, 4},
		"missing FD format 3": {3, 0, 2, 0, 0, 0, 0, 2, 2, 0, 4},
		"wrong sentinel":      {3, 0, 1, 0, 0, 0, 0, 3},
	} {
		if err := validateFDSelect(data, 4, 2); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestRegisterLargeCIDKeyedCFF(t *testing.T) {
	emptyCS, err := cffconv.Encode(nil, 600, false)
	if err != nil {
		t.Fatal(err)
	}
	var path geometry.Path
	path.MoveTo(20, 0)
	path.CubeTo(100, 700, 400, 700, 500, 0)
	path.Close()
	drawnCS, err := cffconv.Encode(path, 600, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{65378, 65535} {
		f := parse(t, fixture(t, "base.otf"))
		charstrings := make([][]byte, count)
		for i := range charstrings {
			charstrings[i] = emptyCS
		}
		charstrings[1] = drawnCS
		charstrings[count-1] = drawnCS
		f.Tables["CFF "], err = cffconv.Table("HD2Native", charstrings, [4]int16{0, 0, 600, 700}, 1024)
		if err != nil {
			t.Fatalf("count=%d: %v", count, err)
		}
		f.Tables["maxp"] = []byte{0, 0, 0x50, 0, byte(count >> 8), byte(count)}
		binary.BigEndian.PutUint16(f.Tables["hhea"][34:], 1)
		hmtx := make([]byte, 4+2*(count-1))
		binary.BigEndian.PutUint16(hmtx, 600)
		f.Tables["hmtx"] = hmtx
		f.Tables["cmap"] = sfntio.UnicodeCmap(map[rune]uint16{'A': 1, 'B': uint16(count - 1)})
		source := encoded(t, f)
		t.Run(fmt.Sprintf("%d-missing-font-dict", count), func(t *testing.T) {
			bad := parse(t, source)
			table := bad.Tables["CFF "]
			h, err := parseCFF(table)
			if err != nil {
				t.Fatal(err)
			}
			off, err := integer(find(h.top, 0x0c25).args[0])
			if err != nil || table[off] != 3 {
				t.Fatal("expected format 3 FDSelect")
			}
			table[off+5] = 1 // The only Font DICT is at index 0.
			_, err = Register(encoded(t, bad), read(t, filepath.Join("testdata", "template-cid.otf")))
			if err == nil || !strings.Contains(err.Error(), "FDSelect") {
				t.Fatalf("expected FDSelect error, got %v", err)
			}
		})
		for _, tmpl := range []string{"template-ttf.ttf", "template-cff.otf", "template-cid.otf"} {
			t.Run(fmt.Sprintf("%d-%s", count, tmpl), func(t *testing.T) {
				out, err := Register(source, read(t, filepath.Join("testdata", tmpl)))
				if err != nil {
					t.Fatal(err)
				}
				reg := parse(t, out)
				hdr, err := parseCFF(reg.Tables["CFF "])
				if err != nil {
					t.Fatal(err)
				}
				if len(hdr.top) == 0 || hdr.top[0].op != 0x0c1e {
					t.Fatalf("ROS is not first Top DICT operator: %v", hdr.top)
				}
				parsed, err := font.ParseSFNT(out, 0)
				if err != nil {
					t.Fatalf("tdewolff/font ParseSFNT failed: %v", err)
				}
				if !parsed.IsCFF || int(parsed.NumGlyphs()) != count {
					t.Fatalf("parsed IsCFF=%v NumGlyphs=%d want %d", parsed.IsCFF, parsed.NumGlyphs(), count)
				}
			})
		}
	}
}

func TestOriginalFontToolsRegistrationOracle(t *testing.T) {
	python := os.Getenv("HD2_FONTTOOLS_PYTHON")
	if python == "" {
		t.Skip("set HD2_FONTTOOLS_PYTHON for the independent original implementation oracle")
	}
	type oracleCase struct {
		Name                     string
		Source, Template, Native []byte
	}
	var cases []oracleCase
	for _, kind := range []string{"ttf", "cff"} {
		source := fixture(t, "donor.ttf")
		if kind == "cff" {
			source = generatedCFF(t)
		}
		for _, name := range []string{"template-ttf.ttf", "template-cff.otf", "template-cid.otf"} {
			template := read(t, filepath.Join("testdata", name))
			out, err := Register(source, template)
			if err != nil {
				t.Fatal(err)
			}
			cases = append(cases, oracleCase{kind + "-" + name, source, template, out})
		}
	}
	data, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "oracle.py", "verify")
	cmd.Stdin = bytes.NewReader(data)
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("FontTools oracle: %v\n%s\n%s", err, output, diagnostics.Bytes())
	}
	if path := os.Getenv("HD2_FONTMETA_ORACLE_REPORT"); path != "" {
		if err := os.WriteFile(path, output, 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("original fonts.register_font matches in %d TTF/CFF/template combinations", len(cases))
}

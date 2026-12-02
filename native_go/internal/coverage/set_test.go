package coverage

import "testing"

func TestStandardSets(t *testing.T) {
	if got := len(Tongyong()); got != 8105 {
		t.Fatalf("通用规范汉字表 = %d, want 8105", got)
	}
	if got := len(GB2312Hanzi()); got != 6763 {
		t.Fatalf("GB2312 hanzi = %d, want 6763", got)
	}
	if len(GB2312Symbols()) < 600 {
		t.Fatalf("GB2312 symbols = %d, want the non-hanzi repertoire", len(GB2312Symbols()))
	}
	union := GeneralAndGB2312()
	if len(union) < 8105 || len(union) > 9000 {
		t.Fatalf("union = %d, want roughly 8800", len(union))
	}
	if len(Set("gb2312")) != len(GB2312()) || len(Set("")) != len(union) {
		t.Fatal("set selector mismatch")
	}
	t.Logf("tongyong=%d gb2312=%d symbols=%d union=%d", len(Tongyong()), len(GB2312()), len(GB2312Symbols()), len(union))
	for i := 1; i < len(union); i++ {
		if union[i] <= union[i-1] {
			t.Fatal("union is not strictly sorted")
		}
	}
}

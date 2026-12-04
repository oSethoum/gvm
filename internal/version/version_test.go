package version

import "testing"

func TestNormalizeDist(t *testing.T) {
	cases := map[string]string{
		"win7@1.27.4-1":        "win7-1.27.4-1",
		"legacy-win7@1.27.4-1": "win7-1.27.4-1",
		"win7-1.27.4-1":        "win7-1.27.4-1",
		"go1.27.4":             "1.27.4",
		"1.27.4":               "1.27.4",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Fatalf("Normalize(%q)=%q want %q", in, got, want)
		}
	}
}

func TestDistOf(t *testing.T) {
	if DistOf("win7-1.27.4-1") != "win7" {
		t.Fatal("expected win7")
	}
	if DistOf("1.27.4") != "go" {
		t.Fatal("expected go")
	}
}

func TestCompareDist(t *testing.T) {
	if Compare("win7-1.27.4-2", "win7-1.27.4-1") <= 0 {
		t.Fatal("expected -2 > -1")
	}
	if Compare("win7-1.27.4-1", "1.27.4") <= 0 {
		t.Fatal("dist should sort after go by string? got unexpected")
	}
}

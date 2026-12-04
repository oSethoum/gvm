package install

import "testing"

func TestStrip(t *testing.T) {
	cases := map[string]string{
		"go/bin/go":             "bin/go",
		"go-legacy-win7/bin/go": "bin/go",
		"go-legacy-win7/src/x":  "src/x",
		"something/bin/go":      "something/bin/go",
	}
	for in, want := range cases {
		if got := strip(in); got != want {
			t.Fatalf("strip(%q)=%q want %q", in, got, want)
		}
	}
}

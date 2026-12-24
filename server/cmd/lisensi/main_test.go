package main

import (
	"slices"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	const sbom = `{"components": [
		{"name": "a", "version": "1", "purl": "pkg:npm/a@1",
		 "licenses": [{"license": {"id": "MIT"}}]},
		{"name": "a", "version": "1", "purl": "pkg:npm/a@1",
		 "licenses": [{"license": {"id": "MIT"}}]},
		{"name": "b", "version": "2", "purl": "pkg:npm/b@2",
		 "licenses": [{"expression": "(MIT OR GPL-3.0-only)"}]},
		{"name": "c", "version": "3", "purl": "pkg:npm/c@3",
		 "licenses": [{"license": {"id": "MIT"}},
		              {"license": {"id": "GPL-3.0-only"}}]},
		{"name": "d", "version": "4", "purl": "pkg:npm/d@4"},
		{"name": "e", "version": "5", "purl": "pkg:npm/e@5"}]}`
	var b BOM
	if err := load(strings.NewReader(sbom), &b); err != nil {
		t.Fatal(err)
	}
	count, bad := Check(b, Policy{Allow: []string{"MIT"},
		Reviewed: map[string]string{"e": "MPL-2.0"}})
	want := []string{"c 3: MIT AND GPL-3.0-only",
		"d 4: tidak diketahui"}
	if !slices.Equal(bad, want) {
		t.Errorf("ditolak: %q; ingin %q", bad, want)
	}
	if count["MIT"] != 1 || count["MPL-2.0"] != 1 {
		t.Errorf("a harus dihitung sekali, e disetujui: %v", count)
	}
}

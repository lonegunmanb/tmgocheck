package layerdag

import (
	"strings"
	"testing"
)

func TestLayerForMatching(t *testing.T) {
	compiled, err := compileConfig(Config{
		Layers: [][]string{
			{"internal/actor/operator*", "example.com/other/**"},
			{"nib/actor/registry"},
		},
	})
	if err != nil {
		t.Fatalf("compileConfig: %v", err)
	}

	cases := []struct {
		importPath string
		modulePath string
		wantLayer  int
		wantOK     bool
	}{
		{importPath: "example.com/app/internal/actor/operator", modulePath: "example.com/app", wantLayer: 0, wantOK: true},
		{importPath: "example.com/app/internal/actor/operator/sub", modulePath: "example.com/app", wantLayer: 0, wantOK: true},
		{importPath: "example.com/app/internal/actor/operators", modulePath: "example.com/app", wantLayer: 0, wantOK: true},
		{importPath: "example.com/other/a/b", modulePath: "example.com/app", wantLayer: 0, wantOK: true},
		{importPath: "example.com/app/nib/actor/registry/child", modulePath: "example.com/app", wantLayer: 1, wantOK: true},
		{importPath: "github.com/org/repo/internal/actor/operator", modulePath: "", wantLayer: 0, wantOK: true},
		{importPath: "example.com/app/cmd/tool", modulePath: "example.com/app", wantLayer: 0, wantOK: false},
	}

	for _, testCase := range cases {
		layer, ok := compiled.layerFor(testCase.importPath, testCase.modulePath)
		if ok != testCase.wantOK || layer != testCase.wantLayer {
			t.Errorf("layerFor(%q, %q) = (%d, %v), want (%d, %v)", testCase.importPath, testCase.modulePath, layer, ok, testCase.wantLayer, testCase.wantOK)
		}
	}
}

func TestClassifySuffixLayerConflict(t *testing.T) {
	compiled, err := compileConfigWithModule(Config{
		Layers: [][]string{
			{"example.com/app/internal/identity/api", "payments/api"},
			{"services/payments/api"},
		},
	}, "example.com/app")
	if err != nil {
		t.Fatalf("compileConfigWithModule: %v", err)
	}

	layer, ok, err := compiled.classify(
		"example.com/app/internal/services/payments/api",
		"example.com/app",
	)
	if err == nil || !strings.Contains(err.Error(), "suffix-fallback") || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("classify() = (%d, %v, %v), want suffix-fallback config conflict", layer, ok, err)
	}
}

func TestClassifySuffixDisjointAndAnchoredPrecedence(t *testing.T) {
	disjoint, err := compileConfigWithModule(Config{
		Layers: [][]string{
			{"payments/api"},
			{"services/orders/api"},
		},
	}, "example.com/app")
	if err != nil {
		t.Fatalf("compileConfigWithModule disjoint: %v", err)
	}
	layer, ok, err := disjoint.classify("example.com/app/internal/services/payments/api", "example.com/app")
	if err != nil || !ok || layer != 0 {
		t.Fatalf("disjoint classify() = (%d, %v, %v), want (0, true, nil)", layer, ok, err)
	}

	anchored, err := compileConfigWithModule(Config{
		Layers: [][]string{
			{"internal/services/payments/api"},
			{"payments/api"},
		},
	}, "example.com/app")
	if err != nil {
		t.Fatalf("compileConfigWithModule anchored: %v", err)
	}
	layer, ok, err = anchored.classify("example.com/app/internal/services/payments/api", "example.com/app")
	if err != nil || !ok || layer != 0 {
		t.Fatalf("anchored classify() = (%d, %v, %v), want (0, true, nil)", layer, ok, err)
	}
	_, _, err = anchored.classify("example.com/app/other/internal/services/payments/api", "example.com/app")
	if err == nil || !strings.Contains(err.Error(), "suffix-fallback") {
		t.Fatalf("deeper suffix classify() error = %v, want suffix-fallback config conflict", err)
	}
}

func TestPatternMatchingEdgeCases(t *testing.T) {
	patterns := []struct {
		pattern string
		path    string
		module  string
		want    bool
	}{
		{pattern: "pkg/...", path: "example.com/mod/pkg/a/b", module: "example.com/mod", want: true},
		{pattern: "pkg/**/leaf", path: "pkg/a/b/leaf", want: true},
		{pattern: "pkg/[ab]x", path: "pkg/ax", want: true},
		{pattern: "pkg/[!ab]x", path: "pkg/cx", want: true},
		{pattern: "pkg/[!ab]x", path: "pkg/ax", want: false},
		{pattern: "pkg/?x", path: "pkg/ax", want: true},
		{pattern: "pkg/?x", path: "pkg/abx", want: false},
		{pattern: "pkg/a", path: "other/pkg/a/child", module: "example.com/mod", want: true},
	}
	for _, testCase := range patterns {
		compiled, err := compilePackagePattern(testCase.pattern)
		if err != nil {
			t.Fatalf("compilePackagePattern(%q): %v", testCase.pattern, err)
		}
		if got := compiled.matchesImport(testCase.path, testCase.module); got != testCase.want {
			t.Errorf("pattern %q on %q = %v, want %v", testCase.pattern, testCase.path, got, testCase.want)
		}
	}
}

func TestExemptSymbolMatching(t *testing.T) {
	compiled, err := compileConfig(Config{
		Layers: [][]string{{"internal/high"}, {"internal/low"}},
		ExemptSymbols: []string{
			"internal/high.Async*",
			"internal/high.Publish",
			"internal/high.Client.Publish",
			"Notify",
			"internal/high.NotifyÉquipe",
		},
	})
	if err != nil {
		t.Fatalf("compileConfig: %v", err)
	}

	cases := []struct {
		name string
		path string
		syms []string
		want bool
	}{
		{name: "glob function", path: "example.com/app/internal/high", syms: []string{"AsyncNotify"}, want: true},
		{name: "qualified method", path: "example.com/app/internal/high", syms: []string{"Publish", "Client.Publish"}, want: true},
		{name: "qualified function pattern does not exempt method", path: "example.com/app/internal/high", syms: []string{"Publish", "WebhookClient.Publish"}, want: false},
		{name: "bare symbol", path: "example.com/app/internal/high", syms: []string{"Notify"}, want: true},
		{name: "unicode literal", path: "example.com/app/internal/high", syms: []string{"NotifyÉquipe"}, want: true},
		{name: "not exempt", path: "example.com/app/internal/high", syms: []string{"Sync"}, want: false},
		{name: "wrong package", path: "example.com/app/internal/other", syms: []string{"AsyncNotify"}, want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := compiled.isExemptSymbol(testCase.path, "example.com/app", testCase.syms); got != testCase.want {
				t.Fatalf("isExemptSymbol = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestLegacyUnqualifiedMethodPattern(t *testing.T) {
	compiled, err := compileConfig(Config{
		Layers:        [][]string{{"internal/high"}, {"internal/low"}},
		ExemptSymbols: []string{"Publish"},
	})
	if err != nil {
		t.Fatalf("compileConfig: %v", err)
	}
	if !compiled.isExemptSymbol("example.com/app/internal/high", "example.com/app", []string{"Publish", "WebhookClient.Publish"}) {
		t.Fatal("legacy unqualified method-name pattern should still exempt methods")
	}
}

func TestParseCSVListRespectsCharacterClasses(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []string
	}{
		{name: "plain", value: "a, b,,c", want: []string{"a", "b", "c"}},
		{name: "comma in class", value: "internal/run.PublishV[1,2],internal/run.Other", want: []string{"internal/run.PublishV[1,2]", "internal/run.Other"}},
		{name: "multiple classes", value: "pkg/v[1,2],pkg/w[3,4]", want: []string{"pkg/v[1,2]", "pkg/w[3,4]"}},
		{name: "unclosed class preserves remainder", value: "pkg/v[1,2,other", want: []string{"pkg/v[1,2,other"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseCSVList(tt.value)
			if len(got) != len(tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			for index := range got {
				if got[index] != tt.want[index] {
					t.Fatalf("got %q, want %q", got, tt.want)
				}
			}
		})
	}
}

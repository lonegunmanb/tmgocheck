package test_setenv_tmpdir_portable

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestFilenameExcludesWindows(t *testing.T) {
	cases := []struct {
		filename string
		want     bool
	}{
		{filename: "integration_linux_test.go", want: true},
		{filename: "integration_linux_amd64_test.go", want: true},
		{filename: "integration_amd64_linux_test.go", want: true},
		{filename: "integration_unix.go", want: true},
		{filename: "integration_unix_test.go", want: true},
		{filename: "integration_darwin.go", want: true},
		{filename: "integration_darwin_test.go", want: true},
		{filename: "integration_freebsd.go", want: true},
		{filename: "integration_openbsd.go", want: true},
		{filename: "integration_netbsd.go", want: true},
		{filename: "integration_solaris.go", want: true},
		{filename: "integration_aix.go", want: true},
		{filename: "integration_dragonfly.go", want: true},
		{filename: "integration_windows.go", want: false},
		{filename: "integration_windows_test.go", want: false},
		{filename: "integration_windows_amd64.go", want: false},
		{filename: "integration_windows_amd64_test.go", want: false},
		{filename: "integration_windows_arm64.go", want: false},
		{filename: "integration_amd64.go", want: false},
		{filename: "integration_amd64_test.go", want: false},
		{filename: "integration_386.go", want: false},
		{filename: "integration_arm64.go", want: false},
		{filename: "integration_arm.go", want: true},
		{filename: "integration_windows_arm_test.go", want: true},
		{filename: "integration_test.go", want: false},
		{filename: "linux_test.go", want: false},
		{filename: "foo_linux.go", want: true},
		{filename: "foo_windows.go", want: false},
		{filename: "foo_unix.go", want: true},
		{filename: "foo_unix_amd64.go", want: false},
	}
	for _, tc := range cases {
		if got := filenameExcludesWindows(tc.filename); got != tc.want {
			t.Errorf("filenameExcludesWindows(%q) = %v, want %v", tc.filename, got, tc.want)
		}
	}
}

func TestSourceBuildableOnWindows(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		src      string
		want     bool
	}{
		{
			name:     "modern linux excludes",
			filename: "sample_test.go",
			src:      "//go:build linux\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "utf8 bom modern linux excludes",
			filename: "sample_test.go",
			src:      "\xef\xbb\xbf//go:build linux\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "utf8 bom linux or windows includes",
			filename: "sample_test.go",
			src:      "\xef\xbb\xbf//go:build linux || windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "utf8 bom legacy linux excludes",
			filename: "sample_test.go",
			src:      "\xef\xbb\xbf// +build linux\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern unix excludes",
			filename: "sample_test.go",
			src:      "//go:build unix\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern darwin excludes",
			filename: "sample_test.go",
			src:      "//go:build darwin\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern linux or darwin excludes",
			filename: "sample_test.go",
			src:      "//go:build linux || darwin\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern not windows excludes",
			filename: "sample_test.go",
			src:      "//go:build !windows\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern windows includes",
			filename: "sample_test.go",
			src:      "//go:build windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern linux or windows includes",
			filename: "sample_test.go",
			src:      "//go:build linux || windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern not linux includes",
			filename: "sample_test.go",
			src:      "//go:build !linux\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern not unix includes",
			filename: "sample_test.go",
			src:      "//go:build !unix\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "custom integration includes",
			filename: "sample_test.go",
			src:      "//go:build integration\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "custom integration not windows excludes",
			filename: "sample_test.go",
			src:      "//go:build integration && !windows\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "custom integration and windows includes",
			filename: "sample_test.go",
			src:      "//go:build integration && windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "correlated custom tags exclude windows",
			filename: "sample_test.go",
			src:      "//go:build (linux || integration) && (unix || !integration)\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "correlated legacy custom tags exclude windows",
			filename: "sample_test.go",
			src:      "// +build linux integration\n// +build unix !integration\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "correlated custom tag control includes windows",
			filename: "sample_test.go",
			src:      "//go:build linux || integration\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "contradictory custom tag excludes windows",
			filename: "sample_test.go",
			src:      "//go:build integration && !integration\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "goexperiment tag is configurable for windows",
			filename: "sample_test.go",
			src:      "//go:build goexperiment.arenas\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "contradictory goexperiment tag excludes windows",
			filename: "sample_test.go",
			src:      "//go:build goexperiment.arenas && !goexperiment.arenas\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "boringcrypto alias shares goexperiment assignment",
			filename: "sample_test.go",
			src:      "//go:build boringcrypto && !goexperiment.boringcrypto\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "asan excludes windows",
			filename: "sample_test.go",
			src:      "//go:build asan\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "asan or windows includes windows",
			filename: "sample_test.go",
			src:      "//go:build asan || windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "msan excludes windows",
			filename: "sample_test.go",
			src:      "//go:build msan\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "race includes windows amd64",
			filename: "sample_test.go",
			src:      "//go:build race && windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "race-only includes windows amd64",
			filename: "sample_amd64_test.go",
			src:      "//go:build race\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "race excludes windows arm64",
			filename: "sample_test.go",
			src:      "//go:build race && windows && arm64\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "race-only excludes windows arm64",
			filename: "sample_arm64_test.go",
			src:      "//go:build race\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "race excludes windows without cgo",
			filename: "sample_test.go",
			src:      "//go:build race && windows && !cgo\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "race-only excludes windows without cgo",
			filename: "sample_amd64_test.go",
			src:      "//go:build race && !cgo\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "cgo and not race includes windows amd64",
			filename: "sample_amd64_test.go",
			src:      "//go:build cgo && !race\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows amd64 v1 includes",
			filename: "sample_test.go",
			src:      "//go:build windows && amd64 && amd64.v1\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows amd64 and not amd64 v1 excludes",
			filename: "sample_test.go",
			src:      "//go:build windows && amd64 && !amd64.v1\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "windows arm64 v8 0 includes",
			filename: "sample_test.go",
			src:      "//go:build windows && arm64 && arm64.v8.0\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows arm excludes",
			filename: "sample_test.go",
			src:      "//go:build windows && arm\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "linux or windows arm64 includes",
			filename: "sample_test.go",
			src:      "//go:build linux || (windows && arm64)\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "linux or windows arm excludes",
			filename: "sample_test.go",
			src:      "//go:build linux || (windows && arm)\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "legacy linux excludes",
			filename: "sample_test.go",
			src:      "// +build linux\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "legacy not windows excludes",
			filename: "sample_test.go",
			src:      "// +build !windows\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "legacy windows includes",
			filename: "sample_test.go",
			src:      "// +build windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "legacy windows linux includes",
			filename: "sample_test.go",
			src:      "// +build windows linux\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "legacy attached to package is ignored",
			filename: "sample_test.go",
			src:      "// +build !windows\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern windows or linux with stale legacy linux",
			filename: "sample_test.go",
			src:      "//go:build windows || linux\n// +build linux\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern linux with stale legacy windows",
			filename: "sample_test.go",
			src:      "//go:build linux\n// +build windows\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "amd64 filename with windows 386 tag mismatches",
			filename: "combined_amd64_test.go",
			src:      "//go:build windows && 386\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "amd64 filename with linux or windows amd64 has target",
			filename: "combined_amd64_test.go",
			src:      "//go:build linux || (windows && amd64)\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "amd64 filename with linux or windows arm64 has no target",
			filename: "combined_amd64_test.go",
			src:      "//go:build linux || (windows && arm64)\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "multiple go build comments are permissive",
			filename: "sample_test.go",
			src:      "//go:build linux\n//go:build windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "go build inside block comment is ignored",
			filename: "sample_test.go",
			src:      "/*\n//go:build linux\n*/\n\npackage sample\n",
			want:     true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sourceBuildableOnWindows([]byte(tc.src), tc.filename); got != tc.want {
				t.Fatalf("sourceBuildableOnWindows(%q, %q) = %v, want %v", tc.src, tc.filename, got, tc.want)
			}
		})
	}
}

func TestSourceBuildableOnWindowsCustomTags(t *testing.T) {
	cases := []struct {
		name    string
		goflags string
		src     string
		want    bool
	}{
		{
			name:    "enabled integration tag is windows compatible",
			goflags: "-tags=integration",
			src:     "//go:build integration\n\npackage sample\n",
			want:    true,
		},
		{
			name:    "enabled integration with not windows excludes",
			goflags: "-tags=integration",
			src:     "//go:build integration && !windows\n\npackage sample\n",
			want:    false,
		},
		{
			name:    "unknown custom tag remains possibly enabled",
			goflags: "",
			src:     "//go:build integration\n\npackage sample\n",
			want:    true,
		},
		{
			name:    "custom tag cannot override linux target mismatch",
			goflags: "-tags=integration",
			src:     "//go:build integration && linux\n\npackage sample\n",
			want:    false,
		},
		{
			name:    "enabled integration with windows includes",
			goflags: "-tags=integration",
			src:     "//go:build integration && windows\n\npackage sample\n",
			want:    true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOFLAGS", tc.goflags)
			if got := sourceBuildableOnWindows([]byte(tc.src), "sample_test.go"); got != tc.want {
				t.Fatalf("sourceBuildableOnWindows(%q) with GOFLAGS=%q = %v, want %v", tc.src, tc.goflags, got, tc.want)
			}
		})
	}
}

func TestASTFileBuildableOnWindowsUsesSameTarget(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		src      string
		want     bool
	}{
		{
			name:     "amd64 filename with arm64 windows tag excludes",
			filename: "case_amd64_test.go",
			src:      "//go:build linux || (windows && arm64)\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "amd64 filename with amd64 windows tag includes",
			filename: "case_amd64_test.go",
			src:      "//go:build linux || (windows && amd64)\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "arm64 filename with arm64 windows tag includes",
			filename: "case_arm64_test.go",
			src:      "//go:build windows && arm64\n\npackage sample\n",
			want:     true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, tc.filename, tc.src, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse source: %v", err)
			}
			if got := astFileBuildableOnWindows(file, tc.filename, fset); got != tc.want {
				t.Fatalf("astFileBuildableOnWindows(%q, %q) = %v, want %v", tc.src, tc.filename, got, tc.want)
			}
		})
	}
}

func TestWindowsBuildTagsInstrumentation(t *testing.T) {
	for _, config := range windowsBuildConfigs {
		cgo := config.tags["cgo"] == tagTrue
		if config.tags["asan"] != tagFalse {
			t.Errorf("windows/%s cgo=%v asan = %v, want false", config.goarch, cgo, config.tags["asan"])
		}
		if config.tags["msan"] != tagFalse {
			t.Errorf("windows/%s cgo=%v msan = %v, want false", config.goarch, cgo, config.tags["msan"])
		}
		wantRace := tagFalse
		if config.goarch == "amd64" && cgo {
			wantRace = tagUnknown
		}
		if got := tagStatusFor("race", config.tags); got != wantRace {
			t.Errorf("windows/%s cgo=%v race = %v, want %v", config.goarch, cgo, got, wantRace)
		}
	}
}

func TestWindowsBuildTagsDoNotForceHostExperiments(t *testing.T) {
	for _, config := range windowsBuildConfigs {
		if _, ok := config.tags["goexperiment.arenas"]; ok {
			t.Fatalf("windows/%s config forced goexperiment.arenas", config.goarch)
		}
	}
}

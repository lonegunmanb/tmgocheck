package readonly_file_mode

import "testing"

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
		{filename: "integration_freebsd.go", want: true},
		{filename: "integration_openbsd.go", want: true},
		{filename: "integration_netbsd.go", want: true},
		{filename: "integration_solaris.go", want: true},
		{filename: "integration_aix.go", want: true},
		{filename: "integration_dragonfly.go", want: true},
		{filename: "integration_windows.go", want: false},
		{filename: "integration_windows_amd64.go", want: false},
		{filename: "integration_windows_arm64.go", want: false},
		{filename: "integration_amd64.go", want: false},
		{filename: "integration_386.go", want: false},
		{filename: "integration_arm64.go", want: false},
		{filename: "integration_arm.go", want: true},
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
			filename: "sample.go",
			src:      "//go:build linux\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "utf8 bom modern linux excludes",
			filename: "sample.go",
			src:      "\xef\xbb\xbf//go:build linux\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "utf8 bom modern linux or windows includes",
			filename: "sample.go",
			src:      "\xef\xbb\xbf//go:build linux || windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "utf8 bom legacy linux excludes",
			filename: "sample.go",
			src:      "\xef\xbb\xbf// +build linux\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern unix excludes",
			filename: "sample.go",
			src:      "//go:build unix\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern darwin excludes",
			filename: "sample.go",
			src:      "//go:build darwin\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern freebsd excludes",
			filename: "sample.go",
			src:      "//go:build freebsd\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern openbsd excludes",
			filename: "sample.go",
			src:      "//go:build openbsd\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern netbsd excludes",
			filename: "sample.go",
			src:      "//go:build netbsd\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern solaris excludes",
			filename: "sample.go",
			src:      "//go:build solaris\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern aix excludes",
			filename: "sample.go",
			src:      "//go:build aix\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern dragonfly excludes",
			filename: "sample.go",
			src:      "//go:build dragonfly\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern linux or darwin excludes",
			filename: "sample.go",
			src:      "//go:build linux || darwin\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern linux and amd64 excludes",
			filename: "sample.go",
			src:      "//go:build linux && amd64\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern not windows excludes",
			filename: "sample.go",
			src:      "//go:build !windows\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern windows includes",
			filename: "sample.go",
			src:      "//go:build windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern windows or linux includes",
			filename: "sample.go",
			src:      "//go:build windows || linux\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern linux or windows includes",
			filename: "sample.go",
			src:      "//go:build linux || windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern not linux includes",
			filename: "sample.go",
			src:      "//go:build !linux\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "linux or not amd64 v1 includes on windows arm64",
			filename: "sample.go",
			src:      "//go:build linux || !amd64.v1\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows amd64 and not amd64 v1 excludes",
			filename: "sample.go",
			src:      "//go:build windows && amd64 && !amd64.v1\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "windows amd64 and amd64 v1 includes",
			filename: "sample.go",
			src:      "//go:build windows && amd64 && amd64.v1\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows amd64 and amd64 v4 includes",
			filename: "sample.go",
			src:      "//go:build windows && amd64 && amd64.v4\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows amd64 v2 and not v1 excludes",
			filename: "sample.go",
			src:      "//go:build windows && amd64.v2 && !amd64.v1\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "windows arm64 and amd64 v1 excludes",
			filename: "sample.go",
			src:      "//go:build windows && arm64 && amd64.v1\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "windows arm64 and not amd64 v1 includes",
			filename: "sample.go",
			src:      "//go:build windows && arm64 && !amd64.v1\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows arm64 and arm64 v8 0 includes",
			filename: "sample.go",
			src:      "//go:build windows && arm64 && arm64.v8.0\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows arm64 and not arm64 v8 0 excludes",
			filename: "sample.go",
			src:      "//go:build windows && arm64 && !arm64.v8.0\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "windows arm64 v9 1 and v8 6 includes",
			filename: "sample.go",
			src:      "//go:build windows && arm64.v9.1 && arm64.v8.6\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows arm64 v9 5 and not v8 0 excludes",
			filename: "sample.go",
			src:      "//go:build windows && arm64.v9.5 && !arm64.v8.0\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "windows amd64 and arm64 v8 0 excludes",
			filename: "sample.go",
			src:      "//go:build windows && amd64 && arm64.v8.0\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "windows 386 softfloat includes",
			filename: "sample.go",
			src:      "//go:build windows && 386 && 386.softfloat\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows amd64 and 386 sse2 excludes",
			filename: "sample.go",
			src:      "//go:build windows && amd64 && 386.sse2\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "modern not unix includes",
			filename: "sample.go",
			src:      "//go:build !unix\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern not darwin includes",
			filename: "sample.go",
			src:      "//go:build !darwin\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "custom integration includes",
			filename: "sample.go",
			src:      "//go:build integration\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "custom integration not windows excludes",
			filename: "sample.go",
			src:      "//go:build integration && !windows\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "custom integration and windows includes",
			filename: "sample.go",
			src:      "//go:build integration && windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows 386 includes",
			filename: "sample.go",
			src:      "//go:build windows && 386\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows arm excludes",
			filename: "sample.go",
			src:      "//go:build windows && arm\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "arm or riscv64 excludes",
			filename: "sample.go",
			src:      "//go:build arm || riscv64\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "linux or windows arm64 includes",
			filename: "sample.go",
			src:      "//go:build linux || (windows && arm64)\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "legacy linux excludes",
			filename: "sample.go",
			src:      "// +build linux\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "legacy not windows excludes",
			filename: "sample.go",
			src:      "// +build !windows\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "legacy windows includes",
			filename: "sample.go",
			src:      "// +build windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "legacy attached to package is ignored",
			filename: "sample.go",
			src:      "// +build !windows\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern windows or linux with stale legacy linux",
			filename: "sample.go",
			src:      "//go:build windows || linux\n// +build linux\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "modern linux with stale legacy windows",
			filename: "sample.go",
			src:      "//go:build linux\n// +build windows\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "amd64 filename with windows 386 tag mismatches",
			filename: "combined_amd64.go",
			src:      "//go:build windows && 386\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "386 filename with windows amd64 tag mismatches",
			filename: "combined_386.go",
			src:      "//go:build windows && amd64\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "amd64 filename with linux or windows arm64 has no target",
			filename: "combined_amd64.go",
			src:      "//go:build linux || (windows && arm64)\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "amd64 filename with linux or windows amd64 has target",
			filename: "combined_amd64.go",
			src:      "//go:build linux || (windows && amd64)\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "multiple go build comments are permissive",
			filename: "sample.go",
			src:      "//go:build linux\n//go:build windows\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "go build inside block comment is ignored",
			filename: "sample.go",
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
			name:    "enabled integration negated remains possibly enabled",
			goflags: "-tags=integration",
			src:     "//go:build !integration\n\npackage sample\n",
			want:    true,
		},
		{
			name:    "enabled integration does not exclude linux or not integration",
			goflags: "-tags=integration",
			src:     "//go:build linux || !integration\n\npackage sample\n",
			want:    true,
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
		{
			name:    "multiple enabled tags match",
			goflags: "-tags=integration,foo",
			src:     "//go:build foo && integration\n\npackage sample\n",
			want:    true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOFLAGS", tc.goflags)
			if got := sourceBuildableOnWindows([]byte(tc.src), "sample.go"); got != tc.want {
				t.Fatalf("sourceBuildableOnWindows(%q) with GOFLAGS=%q = %v, want %v", tc.src, tc.goflags, got, tc.want)
			}
		})
	}
}

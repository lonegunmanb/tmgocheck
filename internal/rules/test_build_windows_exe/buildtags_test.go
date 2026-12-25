package test_build_windows_exe

import "testing"

func TestFileBuildableOnWindowsHeaders(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{
			name: "modern windows or linux with stale legacy linux",
			src:  "//go:build windows || linux\n// +build linux\n\npackage sample\n",
			want: true,
		},
		{
			name: "legacy directly attached to package is ignored",
			src:  "// +build !windows\npackage sample\n",
			want: true,
		},
		{
			name: "separated legacy not windows excludes",
			src:  "// +build !windows\n\npackage sample\n",
			want: false,
		},
		{
			name: "modern linux excludes",
			src:  "//go:build linux\n\npackage sample\n",
			want: false,
		},
		{
			name: "modern not windows excludes",
			src:  "//go:build !windows\n\npackage sample\n",
			want: false,
		},
		{
			name: "modern unix excludes",
			src:  "//go:build unix\n\npackage sample\n",
			want: false,
		},
		{
			name: "modern windows includes",
			src:  "//go:build windows\n\npackage sample\n",
			want: true,
		},
		{
			name: "modern linux or darwin excludes",
			src:  "//go:build linux || darwin\n\npackage sample\n",
			want: false,
		},
		{
			name: "legacy multiple directives must all match",
			src:  "// +build windows\n// +build amd64\n\npackage sample\n",
			want: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileBuildableOnWindows([]byte(tc.src), "sample_test.go"); got != tc.want {
				t.Fatalf("fileBuildableOnWindows(%q) = %v, want %v", tc.src, got, tc.want)
			}
		})
	}
}

func TestFileBuildableOnWindowsArchTargets(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		src      string
		want     bool
	}{
		{
			name:     "arm or riscv64 has no supported windows target",
			filename: "tagged_test.go",
			src:      "//go:build arm || riscv64\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "amd64 filename with unix or windows 386 has no target",
			filename: "combined_amd64_test.go",
			src:      "//go:build unix || (windows && 386)\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "portable filename with windows arm64 has target",
			filename: "portable_test.go",
			src:      "//go:build linux || (windows && arm64)\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "windows arm filename is not supported",
			filename: "foo_windows_arm_test.go",
			src:      "package sample\n",
			want:     false,
		},
		{
			name:     "linux filename excludes all windows targets",
			filename: "foo_linux_test.go",
			src:      "package sample\n",
			want:     false,
		},
		{
			name:     "windows amd64 filename includes amd64 target",
			filename: "foo_windows_amd64_test.go",
			src:      "package sample\n",
			want:     true,
		},
		{
			name:     "amd64 filename alone includes amd64 target",
			filename: "foo_amd64_test.go",
			src:      "package sample\n",
			want:     true,
		},
		{
			name:     "386 tag on portable filename includes 386 target",
			filename: "portable_test.go",
			src:      "//go:build windows && 386\n\npackage sample\n",
			want:     true,
		},
		{
			name:     "arm tag on portable filename has no windows target",
			filename: "portable_test.go",
			src:      "//go:build windows && arm\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "amd64 filename with windows 386 tag mismatches target",
			filename: "combined_amd64_test.go",
			src:      "//go:build windows && 386\n\npackage sample\n",
			want:     false,
		},
		{
			name:     "386 filename with windows amd64 tag mismatches target",
			filename: "combined_386_test.go",
			src:      "//go:build windows && amd64\n\npackage sample\n",
			want:     false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileBuildableOnWindows([]byte(tc.src), tc.filename); got != tc.want {
				t.Fatalf("fileBuildableOnWindows(%q, %q) = %v, want %v", tc.src, tc.filename, got, tc.want)
			}
		})
	}
}

func TestFileBuildableOnWindowsCustomTags(t *testing.T) {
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
			name:    "enabled integration tag with not windows excludes",
			goflags: "-tags=integration",
			src:     "//go:build integration && !windows\n\npackage sample\n",
			want:    false,
		},
		{
			name:    "enabled integration tag negated excludes",
			goflags: "-tags=integration",
			src:     "//go:build !integration\n\npackage sample\n",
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
			name:    "enabled integration tag with windows includes",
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
			if got := fileBuildableOnWindows([]byte(tc.src), "sample_test.go"); got != tc.want {
				t.Fatalf("fileBuildableOnWindows(%q) with GOFLAGS=%q = %v, want %v", tc.src, tc.goflags, got, tc.want)
			}
		})
	}
}

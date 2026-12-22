package testportability

import "testing"

func TestFilenameExcludesWindows(t *testing.T) {
	cases := []struct {
		filename string
		want     bool
	}{
		{filename: "integration_linux_test.go", want: true},
		{filename: "integration_linux_amd64_test.go", want: true},
		{filename: "integration_amd64_linux_test.go", want: true},
		{filename: "integration_plan9_test.go", want: true},
		{filename: "integration_mips_test.go", want: true},
		{filename: "integration_arm_test.go", want: true},
		{filename: "integration_windows_arm_test.go", want: true},
		{filename: "integration_windows_test.go", want: false},
		{filename: "integration_windows_amd64_test.go", want: false},
		{filename: "integration_windows_arm64_test.go", want: false},
		{filename: "integration_amd64_test.go", want: false},
		{filename: "integration_test.go", want: false},
		{filename: "linux_test.go", want: false},
	}
	for _, tc := range cases {
		if got := filenameExcludesWindows(tc.filename); got != tc.want {
			t.Errorf("filenameExcludesWindows(%q) = %v, want %v", tc.filename, got, tc.want)
		}
	}
}

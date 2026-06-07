// Package hardware detects host hardware context for benchmark runs.
package hardware

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// Info captures hardware context at benchmark time.
type Info struct {
	Model string `json:"model"`  // Mac model ID, e.g. "Mac14,3"
	Chip  string `json:"chip"`   // SoC or CPU, e.g. "Apple M2"
	MemGB int    `json:"mem_gb"` // total RAM in GB
	OS    string `json:"os"`     // e.g. "macOS 15.5"
	Arch  string `json:"arch"`   // "arm64" | "amd64"
}

// Detect returns hardware info for the current machine.
// Empty/zero fields mean detection failed; never panics.
func Detect() Info {
	return Info{
		Model: sysctl("hw.model"),
		Chip:  chip(),
		MemGB: memGB(),
		OS:    osVersion(),
		Arch:  runtime.GOARCH,
	}
}

func sysctl(key string) string {
	out, err := exec.Command("sysctl", "-n", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func chip() string {
	return sysctl("machdep.cpu.brand_string")
}

func memGB() int {
	n, _ := strconv.ParseInt(sysctl("hw.memsize"), 10, 64)
	if n == 0 {
		return 0
	}
	return int(n >> 30)
}

func osVersion() string {
	if runtime.GOOS != "darwin" {
		return runtime.GOOS
	}
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return runtime.GOOS
	}
	return "macOS " + strings.TrimSpace(string(out))
}

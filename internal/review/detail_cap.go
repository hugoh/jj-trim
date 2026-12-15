package review

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	maxDetailLines     = 2000
	maxDetailLineWidth = 500
)

// capDetail bounds what reaches the detail viewport: a commit that touches
// a generated file (e.g. a tfstate) makes `jj show` emit megabytes, often
// on a single line, which stalls the UI thread when the viewport lays it out.
func capDetail(content string) string {
	lines := strings.Split(content, "\n")

	truncated := len(lines) > maxDetailLines
	if truncated {
		lines = lines[:maxDetailLines]
	}

	for i, line := range lines {
		lines[i] = ansi.Truncate(line, maxDetailLineWidth, "…")
	}

	if truncated {
		lines = append(lines, "… output truncated")
	}

	return strings.Join(lines, "\n")
}

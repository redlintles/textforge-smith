package pipeline

import (
	"fmt"
	"strconv"
	"strings"
)

// ReadMode is how txf feeds the input to the pipeline. The values are those of the
// --read-mode option of txf: all, line or chunk-N.
type ReadMode string

const (
	ReadAll  ReadMode = "all"
	ReadLine ReadMode = "line"
)

// Validate accepts all, line and chunk-N with N >= 1.
func (m ReadMode) Validate() error {
	if m == ReadAll || m == ReadLine {
		return nil
	}
	if _, ok := m.chunkSize(); ok {
		return nil
	}
	return fmt.Errorf("invalid read_mode %q: use all, line or chunk-N (e.g. chunk-4096)", string(m))
}

func (m ReadMode) chunkSize() (uint64, bool) {
	digits, ok := strings.CutPrefix(string(m), "chunk-")
	if !ok {
		return 0, false
	}
	size, err := strconv.ParseUint(digits, 10, 64)
	return size, err == nil && size > 0
}

// Describe explains the mode to a person.
func (m ReadMode) Describe() string {
	switch {
	case m == "":
		return "not specified"
	case m == ReadAll:
		return "all (the whole file at once)"
	case m == ReadLine:
		return "line (one run per line)"
	}
	if size, ok := m.chunkSize(); ok {
		return fmt.Sprintf("%s (one run every %d characters)", string(m), size)
	}
	return string(m) + " (invalid)"
}

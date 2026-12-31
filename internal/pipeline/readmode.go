package pipeline

import (
	"fmt"
	"strconv"
	"strings"
)

// ReadMode é a forma como o txf entrega a entrada ao pipeline. Os valores são
// os mesmos da opção --read-mode do txf: all, line ou chunk-N.
type ReadMode string

const (
	ReadAll  ReadMode = "all"
	ReadLine ReadMode = "line"
)

// Validate aceita all, line e chunk-N com N >= 1.
func (m ReadMode) Validate() error {
	if m == ReadAll || m == ReadLine {
		return nil
	}
	if _, ok := m.chunkSize(); ok {
		return nil
	}
	return fmt.Errorf("read_mode %q inválido: use all, line ou chunk-N (ex.: chunk-4096)", string(m))
}

func (m ReadMode) chunkSize() (uint64, bool) {
	digits, ok := strings.CutPrefix(string(m), "chunk-")
	if !ok {
		return 0, false
	}
	size, err := strconv.ParseUint(digits, 10, 64)
	return size, err == nil && size > 0
}

// Describe explica o modo para uma pessoa.
func (m ReadMode) Describe() string {
	switch {
	case m == "":
		return "não informado"
	case m == ReadAll:
		return "all (arquivo inteiro de uma vez)"
	case m == ReadLine:
		return "line (uma execução por linha)"
	}
	if size, ok := m.chunkSize(); ok {
		return fmt.Sprintf("%s (uma execução a cada %d caracteres)", string(m), size)
	}
	return string(m) + " (inválido)"
}

package pipeline

import (
	"path"
	"strings"
)

// Joins returns the paths used by the ppjn instructions of a text pipeline,
// nested ones included (iter 2 times ppjn x;).
//
// Only an unquoted ppjn counts. If the word "ppjn" is an ordinary parameter,
// quote it, or it is read here as an instruction.
func Joins(source string) []string {
	var paths []string
	for _, words := range splitInstructions(source) {
		for i := 0; i+1 < len(words); i++ {
			if words[i].text == "ppjn" && !words[i].quoted {
				paths = append(paths, words[i+1].text)
			}
		}
	}
	return paths
}

// JoinTarget turns the path of a ppjn into a pipeline name. Since ppjn starts from
// the folder of the file that contains it, a neighbor is always
// ../<name>/pipeline.tfb (or .tft), both in the index and in the local folder.
func JoinTarget(joinPath string) (name string, ok bool) {
	parts := strings.Split(path.Clean(joinPath), "/")
	if len(parts) != 3 || parts[0] != ".." {
		return "", false
	}
	if parts[2] != BytecodeFile && parts[2] != TextFile {
		return "", false
	}
	return parts[1], ValidateName(parts[1]) == nil
}

type word struct {
	text   string
	quoted bool
}

// splitInstructions follows the rules of TextForge's docs/text-syntax.md: literal
// single quotes, escapes with \, ; at the end of an instruction, and comments
// with // (at the start of an instruction) or # (at the start of a word).
func splitInstructions(source string) [][]word {
	source = strings.TrimPrefix(source, "\ufeff")

	var (
		instructions [][]word
		words        []word
		current      strings.Builder
		inWord       bool
		quoted       bool
		quote        rune // 0 outside quotes
	)
	endWord := func() {
		if inWord {
			words = append(words, word{current.String(), quoted})
		}
		current.Reset()
		inWord, quoted = false, false
	}
	endInstruction := func() {
		endWord()
		if len(words) > 0 {
			instructions = append(instructions, words)
		}
		words = nil
	}

	runes := []rune(source)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote != 0 {
			switch {
			case r == quote:
				quote = 0
			case r == '\\' && quote == '"' && i+1 < len(runes) && strings.ContainsRune("\\\"$`", runes[i+1]):
				i++
				current.WriteRune(runes[i])
			default:
				current.WriteRune(r)
			}
			continue
		}

		atInstructionStart := !inWord && len(words) == 0
		slashes := r == '/' && i+1 < len(runes) && runes[i+1] == '/'
		switch {
		case (r == '#' && !inWord) || (slashes && atInstructionStart):
			for i+1 < len(runes) && runes[i+1] != '\n' {
				i++
			}
		case r == ';' || r == '\n':
			endInstruction()
		case r == ' ' || r == '\t' || r == '\r':
			endWord()
		case r == '\'' || r == '"':
			quote, inWord, quoted = r, true, true
		case r == '\\' && i+1 < len(runes):
			i++
			current.WriteRune(runes[i])
			inWord = true
		default:
			current.WriteRune(r)
			inWord = true
		}
	}
	endInstruction()
	return instructions
}

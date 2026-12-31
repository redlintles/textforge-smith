package pipeline

import (
	"path"
	"strings"
)

// Joins devolve os caminhos usados pelas instruções ppjn de um pipeline em
// texto, inclusive as aninhadas (iter 2 times ppjn x;).
//
// Só um ppjn fora de aspas conta. Se a palavra "ppjn" for um parâmetro comum,
// escreva-a entre aspas, senão ela é lida aqui como instrução.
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

// JoinTarget traduz o caminho de um ppjn para o nome do pipeline. Como o ppjn
// parte da pasta do arquivo que o contém, no índice e na pasta pipelines local
// um vizinho é sempre ../<nome>/pipeline.tfb (ou .tft).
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

// splitInstructions segue as regras de docs/text-syntax.md do TextForge:
// aspas simples literais, escapes com \, ; no fim da instrução e comentários
// com // (no começo da instrução) ou # (no começo de uma palavra).
func splitInstructions(source string) [][]word {
	source = strings.TrimPrefix(source, "\ufeff")

	var (
		instructions [][]word
		words        []word
		current      strings.Builder
		inWord       bool
		quoted       bool
		quote        rune // 0 fora de aspas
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

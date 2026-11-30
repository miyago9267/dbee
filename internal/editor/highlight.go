package editor

import "github.com/alecthomas/chroma/v2"

const (
	clsPlain byte = iota
	clsKeyword
	clsString
	clsNumber
	clsComment
	clsOperator
	numClasses
)

func classOf(t chroma.TokenType) byte {
	switch {
	case t.InCategory(chroma.Keyword):
		return clsKeyword
	case t.InSubCategory(chroma.LiteralString):
		return clsString
	case t.InSubCategory(chroma.LiteralNumber):
		return clsNumber
	case t.InCategory(chroma.Comment):
		return clsComment
	case t.InCategory(chroma.Operator):
		return clsOperator
	}
	return clsPlain
}

// tokenize 回傳與 lines 對齊的每個字元的語法類別。
func tokenize(lx chroma.Lexer, text string, lines [][]rune) [][]byte {
	out := make([][]byte, len(lines))
	for i, l := range lines {
		out[i] = make([]byte, len(l))
	}
	if lx == nil {
		return out
	}
	it, err := lx.Tokenise(nil, text)
	if err != nil {
		return out
	}
	r, c := 0, 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		cls := classOf(tok.Type)
		for _, ch := range tok.Value {
			if ch == '\n' {
				r, c = r+1, 0
				continue
			}
			if r < len(out) && c < len(out[r]) {
				out[r][c] = cls
			}
			c++
		}
	}
	return out
}

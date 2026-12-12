// Package apex is a parser for Apex class files, generated with ANTLR from
// apex-dev-tools/apex-parser's grammar in grammar/.
package apex

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// SyntaxError is where a class file fails to parse.
type SyntaxError struct {
	Line, Column int
	Msg          string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Msg) }

type listener struct {
	*antlr.DefaultErrorListener
	err *SyntaxError
}

func (l *listener) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if l.err == nil {
		l.err = &SyntaxError{Line: line, Column: column + 1, Msg: msg}
	}
}

// File is a parsed class file.
type File struct {
	Unit   ICompilationUnitContext
	tokens *antlr.CommonTokenStream
}

// Parse parses one class file, returning the first syntax error.
func Parse(src string) (*File, error) {
	l := &listener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lex := NewApexLexer(antlr.NewInputStream(src))
	lex.RemoveErrorListeners()
	lex.AddErrorListener(l)
	tokens := antlr.NewCommonTokenStream(lex, antlr.TokenDefaultChannel)
	p := NewApexParser(tokens)
	p.RemoveErrorListeners()
	p.AddErrorListener(l)
	unit := p.CompilationUnit()
	if l.err != nil {
		return nil, l.err
	}
	return &File{Unit: unit, tokens: tokens}, nil
}

// Doc is the text of the /** */ comment just before ctx, or "".
func (f *File) Doc(ctx antlr.ParserRuleContext) string {
	hidden := f.tokens.GetHiddenTokensToLeft(ctx.GetStart().GetTokenIndex(), ApexLexerCOMMENT_CHANNEL)
	if n := len(hidden); n > 0 && strings.HasPrefix(hidden[n-1].GetText(), "/**") {
		return hidden[n-1].GetText()
	}
	return ""
}

// DocLines is the text of a /** */ comment's lines, without the leading
// stars or the blank lines at either end.
func DocLines(comment string) []string {
	var lines []string
	for _, l := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(comment, "/**"), "*/"), "\n") {
		lines = append(lines, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "*")))
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

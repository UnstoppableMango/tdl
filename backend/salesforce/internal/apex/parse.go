// Package apex is a parser for Apex class files, generated with ANTLR from
// apex-dev-tools/apex-parser's grammar in grammar/.
package apex

import (
	"fmt"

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

// Parse parses one class file, returning the first syntax error.
func Parse(src string) (ICompilationUnitContext, error) {
	l := &listener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lex := NewApexLexer(antlr.NewInputStream(src))
	lex.RemoveErrorListeners()
	lex.AddErrorListener(l)
	p := NewApexParser(antlr.NewCommonTokenStream(lex, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(l)
	unit := p.CompilationUnit()
	if l.err != nil {
		return nil, l.err
	}
	return unit, nil
}

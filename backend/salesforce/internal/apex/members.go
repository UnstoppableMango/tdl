package apex

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// The parser grammar's actions call these, ported from apex-parser's Java
// members.

func (p *ApexParser) isStandaloneQuery() bool {
	for t := antlr.Tree(p.GetParserRuleContext()); t != nil; t = t.GetParent() {
		if c, ok := t.(antlr.RuleContext); ok && c.GetRuleIndex() == ApexParserRULE_soqlLiteral {
			return false
		}
	}
	return true
}

func (p *ApexParser) reportInvalidString(t antlr.Token) {
	p.NotifyErrorListeners("invalid string literal "+t.GetText(), t, nil)
}

func (p *ApexParser) reportLikeEscapeString(t antlr.Token) {
	if prev := p.GetTokenStream().LT(-2); prev != nil && prev.GetTokenType() == ApexLexerLIKE {
		return
	}
	p.reportInvalidString(t)
}

func (p *ApexParser) reportMultilineStringInQuery(t antlr.Token) {
	p.NotifyErrorListeners("multiline string literal is not allowed in SOQL or SOSL", t, nil)
}

func (p *ApexParser) reportLineBreakString(t antlr.Token) {
	p.NotifyErrorListeners("line breaks are not allowed in string literals", t, nil)
}

func (p *ApexParser) reportFindLineBreak(t antlr.Token) {
	text := t.GetText()
	if strings.ContainsAny(text[max(strings.IndexByte(text, '\''), 0):], "\r\n") {
		p.reportLineBreakString(t)
	}
}

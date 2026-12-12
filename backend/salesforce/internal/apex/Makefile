# grammar/ is apex-dev-tools/apex-parser's at c75622fb, its Base grammars
# as published and its ApexLexer.g4 and ApexParser.g4 without the Java
# members. Go has no `this`, and the Go target names the newExpression
# alternative's context NewExpressionContext, the expression rule's
# constructor, so a copy renames both before ANTLR reads it. ANTLR writes
# into the copy, so a failed run leaves the committed files alone.
apex_lexer.go apex_parser.go &: $(wildcard grammar/*.g4) Makefile
	rm -f -r .grammar
	cp -r grammar .grammar
	sed -i 's/this\./p./g; s/# newExpression$$/# newInstanceExpression/' .grammar/BaseApexParser.g4
	cd .grammar && antlr4 -Dlanguage=Go -package apex -no-listener -no-visitor -o out ApexLexer.g4 ApexParser.g4
	mv .grammar/out/apex_lexer.go .grammar/out/apex_parser.go .
	rm -f -r .grammar

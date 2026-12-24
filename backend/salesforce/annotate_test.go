package salesforce_test

import (
	"strings"
	"testing"
)

const annotated = "\ntarget salesforce for shop {\n  annotate\n}\n"

// A declaration whose files read back as it carries only its place, and
// one that does not carries itself whole.
func TestAnnotateCarriesWhatDoesNotReadBack(t *testing.T) {
	resp := generateSource(t, "package shop\n\ntype Line {\n  note: string\n}\n\ntype Tally {\n  count: int\n}\n"+annotated)
	if len(resp.GetDiagnostics()) > 0 {
		t.Errorf("diagnostics: %v", resp.GetDiagnostics())
	}
	all := files(t, resp)
	contains(t, file(t, all, "classes/Line.cls"), `/** * @tdl {"at":0,"package":"shop"} */`)
	contains(t, file(t, all, "classes/Tally.cls"), `/** * @tdl {"at":1,"source":"type Tally {\n  count: int\n}"} */`)
}

// A model with no class carries its package in a static resource, and an
// object's tail too long for its description warns and carries only its
// place.
func TestAnnotateObjects(t *testing.T) {
	doc := "/// " + strings.Repeat("x", 980) + "\n"
	resp := generateSource(t, "package shop\n\n"+doc+"type Order: Entity {\n  count: int\n}\n"+annotated)
	warned(t, resp, "Order's annotation passes the 1000 characters")
	all := files(t, resp)
	contains(t, file(t, all, "staticresources/tdl.resource"), `{"at":-1,"package":"shop"}`)
	contains(t, file(t, all, "staticresources/tdl.resource-meta.xml"), "<contentType>application/json</contentType>")
	contains(t, file(t, all, "objects/Order__c/Order__c.object-meta.xml"), `tdl: {&#34;at&#34;:0}</description>`)
}

// A hand-written description or ApexDoc mentioning tdl is read as written.
func TestUnannotatedTDLText(t *testing.T) {
	got, diags := readBack(t, generateTDL(t, "package salesforce\n\n/// tdl: maps it\ntype Order: Entity {\n  count: int64\n}\n\n/// @tdl someday\ntype Line {\n  note: string\n}\n"))
	if len(diags) > 0 {
		t.Errorf("import warns: %v", diags)
	}
	for _, want := range []string{"/// tdl: maps it\n", "/// @tdl someday\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("reads back without %q:\n%s", want, got)
		}
	}
}

// A doc comment holding */, which ApexDoc cannot, carries the declaration,
// and the tag stays inside its comment.
func TestAnnotateEscapesCommentEnd(t *testing.T) {
	src := "package shop\n\n/// Ends */ here.\ntype Line {\n  note: string\n}\n"
	resp := generateSource(t, src+annotated)
	cls := file(t, files(t, resp), "classes/Line.cls")
	if strings.Count(cls, "*/") != 1 {
		t.Errorf("comment ends early:\n%s", cls)
	}
	got, _ := readBack(t, resp.GetFiles())
	if !strings.Contains(got, "/// Ends */ here.") {
		t.Errorf("reads back as\n%s", got)
	}
}

// A hand-written class imported beside annotated files is kept, after the
// declarations the notes place.
func TestAnnotatedKeepsHandWritten(t *testing.T) {
	files := generateSource(t, "package shop\n\ntype Line {\n  note: string\n}\n"+annotated).GetFiles()
	files = append(files, class("Extra", "public class Extra {\n    public String label;\n}\n"))
	got, _ := readBack(t, files)
	if want := "package shop\n\ntype Line {\n  note: string\n}\n\ntype Extra {\n  label: string\n}\n"; got != want {
		t.Errorf("reads back as\n%s\nwant\n%s", got, want)
	}
}

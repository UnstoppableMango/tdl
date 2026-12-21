package java_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/backend/internal/irtest"
	"github.com/unstoppablemango/tdl/backend/java"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

func generate(t *testing.T, model *irtest.Builder) *plugin.Response {
	t.Helper()
	resp, err := (java.Backend{}).Generate(context.Background(), &plugin.Request{
		Target: java.Name,
		Model:  model.Model,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return resp
}

func sourceFiles(t *testing.T, resp *plugin.Response) map[string]string {
	t.Helper()
	out := make(map[string]string, len(resp.GetFiles()))
	for _, file := range resp.GetFiles() {
		out[file.GetPath()] = string(file.GetContent())
	}
	return out
}

func TestDescribe(t *testing.T) {
	desc := (java.Backend{}).Describe()
	if desc.Name != java.Name || !desc.Reuse || desc.Reverse {
		t.Fatalf("description = %+v", desc)
	}
}

func TestRecordsTypesAndEnums(t *testing.T) {
	m := irtest.New("shop.billing")
	m.Own(structure("Receipt",
		irtest.Field("contents", m.Named("bytes")),
		irtest.Field("optional", m.Named("Option", m.Named("int"))),
		irtest.Field("nested", m.Named("Option", m.Named("Option", m.Named("int")))),
		irtest.Field("nullable", m.Named("Nullable", m.Named("date"))),
		irtest.Field("items", m.Named("List", m.Named("string"))),
		irtest.Field("optionalItems", m.Named("List", m.Named("Option", m.Named("int")))),
		irtest.Field("nullableItems", m.Named("List", m.Named("Nullable", m.Named("int")))),
		irtest.Field("u32", m.Named("uint32")),
		irtest.Field("u64", m.Named("uint64")),
		irtest.Field("i32", m.Named("int32")),
		irtest.Field("i64", m.Named("int64")),
		irtest.Field("f32", m.Named("float32")),
	))
	m.Own(&ir.Decl{
		Meta: &ir.Meta{Name: "ReceiptLabelBase"},
		Node: &ir.Decl_Alias{Alias: &ir.Alias{Target: m.Named("string")}},
	})
	m.Own(&ir.Decl{
		Meta: &ir.Meta{Name: "ReceiptLabel"},
		Node: &ir.Decl_Alias{Alias: &ir.Alias{Target: m.Named("ReceiptLabelBase")}},
	})
	m.Own(&ir.Decl{
		Meta: &ir.Meta{Name: "ReceiptId"},
		Node: &ir.Decl_Newtype{Newtype: &ir.Newtype{Base: m.Named("string")}},
	})
	m.Own(structure("Order",
		irtest.Field("receipt", m.Named("Receipt")),
		irtest.Field("receipts", m.Named("List", m.Named("Receipt"))),
		irtest.Field("label", m.Named("ReceiptLabel")),
		irtest.Field("id", m.Named("ReceiptId")),
	))
	m.Own(structureKind("Customer", ir.StructKind_STRUCT_KIND_ENTITY,
		irtest.Field("id", m.Named("string"))))
	m.Own(structureKind("AuditFields", ir.StructKind_STRUCT_KIND_MIXIN,
		irtest.Field("createdAt", m.Named("instant"))))
	m.Own(structure("Empty"))
	m.Own(&ir.Decl{
		Meta: &ir.Meta{Name: "Status"},
		Node: &ir.Decl_Enumeration{Enumeration: &ir.Enum{Variants: []*ir.Variant{
			{Meta: &ir.Meta{Name: "Draft"}},
			{Meta: &ir.Meta{Name: "InProgress"}},
		}}},
	})
	m.Own(&ir.Decl{
		Meta: &ir.Meta{Name: "Payment"},
		Node: &ir.Decl_Enumeration{Enumeration: &ir.Enum{Variants: []*ir.Variant{
			{Meta: &ir.Meta{Name: "Card"}, Fields: []*ir.Field{irtest.Field("last4", m.Named("string"))}},
			{Meta: &ir.Meta{Name: "Cash"}},
		}}},
	})
	resp := generate(t, m)
	if len(resp.GetDiagnostics()) != 0 {
		t.Fatalf("diagnostics = %+v", resp.GetDiagnostics())
	}
	files := sourceFiles(t, resp)
	got := files["shop/billing/Receipt.java"]
	if !has(got, "public record Receipt(") ||
		!has(got, "byte[] contents") ||
		!has(got, "Optional<Long> optional") ||
		!has(got, "Optional<Optional<Long>> nested") ||
		!has(got, "@org.jspecify.annotations.Nullable LocalDate nullable") ||
		!has(got, "List<String> items") ||
		!has(got, "List<Optional<Long>> optionalItems") ||
		!has(got, "List<@org.jspecify.annotations.Nullable Long> nullableItems") ||
		!has(got, "long u32") ||
		!has(got, "BigInteger u64") ||
		!has(got, "int i32") ||
		!has(got, "long i64") ||
		!has(got, "float f32") ||
		!has(got, "contents.clone()") {
		t.Errorf("Receipt.java does not contain expected record mapping:\n%s", got)
	}
	if strings.Contains(got, "nested Option") {
		t.Errorf("representable nested optionals should not report loss:\n%s", got)
	}
	if !strings.Contains(got, "import java.math.BigInteger;") {
		t.Errorf("uint64 mapping did not import BigInteger:\n%s", got)
	}
	if got := files["shop/billing/Payment.java"]; !has(got, "public sealed interface Payment") ||
		!has(got, "record Card(String last4) implements Payment") ||
		!has(got, "record Cash() implements Payment") {
		t.Errorf("Payment.java does not contain sealed variants:\n%s", got)
	}
	if got := files["shop/billing/Status.java"]; !has(got, "Draft,") ||
		!has(got, "InProgress") {
		t.Errorf("Status.java does not contain enum constants:\n%s", got)
	}
	if got := files["shop/billing/ReceiptId.java"]; !has(got, "public record ReceiptId(String value)") {
		t.Errorf("ReceiptId.java =\n%s", got)
	}
	if _, ok := files["shop/billing/ReceiptLabel.java"]; ok {
		t.Error("an alias should be expanded, not emitted")
	}
	if _, ok := files["shop/billing/ReceiptLabelBase.java"]; ok {
		t.Error("a nested alias should be expanded, not emitted")
	}
	if got := files["shop/billing/Order.java"]; !has(got, "String label") ||
		!has(got, "ReceiptId id") {
		t.Errorf("alias was not expanded at use:\n%s", got)
	}
	if got := files["shop/billing/Customer.java"]; !has(got, "public record Customer(") {
		t.Errorf("entity structure was not generated as a record:\n%s", got)
	}
	if got := files["shop/billing/AuditFields.java"]; !has(got, "public record AuditFields(") {
		t.Errorf("mixin structure was not generated as a record:\n%s", got)
	}
	if got := files["shop/billing/Empty.java"]; !has(got, "public record Empty()") {
		t.Errorf("empty structure was not generated as an empty record:\n%s", got)
	}
	if _, ok := files["shop/billing/package-info.java"]; !ok {
		t.Error("package-info.java was not generated")
	}
}

func TestNamesNullnessAndPackage(t *testing.T) {
	m := irtest.New("shop.default")
	m.Own(structure("Order", irtest.Field("class", m.Named("string"))))
	m.Model.Targets = []*ir.TargetBlock{{
		Meta: &ir.Meta{Name: java.Name},
		Directives: []*ir.Directive{{
			Name:   "nullness",
			Target: java.Name,
			Args:   []*ir.Literal{irtest.Text("none")},
		}},
	}}

	files := sourceFiles(t, generate(t, m))
	if _, ok := files["shop/default_/Order.java"]; !ok {
		t.Fatal("package keyword was not escaped")
	}
	if got := files["shop/default_/Order.java"]; !strings.Contains(got, "String class_") ||
		strings.Contains(got, "org.jspecify") {
		t.Errorf("name or nullness handling is wrong:\n%s", got)
	}
	if strings.Contains(files["shop/default_/package-info.java"], "NullMarked") {
		t.Error("nullness(none) must omit @NullMarked")
	}
}

func TestMissingPackageIsError(t *testing.T) {
	m := irtest.New("")
	m.Own(structure("Value"))
	resp := generate(t, m)
	if len(resp.GetFiles()) != 0 || len(resp.GetDiagnostics()) != 1 ||
		resp.GetDiagnostics()[0].GetSeverity() != plugin.Severity_SEVERITY_ERROR {
		t.Fatalf("response = %+v", resp)
	}
}

func TestGeneratedJavaCompilesAndPreservesValueSemantics(t *testing.T) {
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("javac is not on PATH")
	}
	m := irtest.New("shop.billing")
	m.Own(structure("Receipt", irtest.Field("contents", m.Named("bytes"))))
	m.Own(structure("Order", irtest.Field("receipts", m.Named("List", m.Named("Receipt")))))
	m.Own(structure("ReceiptArchive",
		irtest.Field("byName", m.Named("Map", m.Named("string"), m.Named("List", m.Named("bytes")))),
		irtest.Field("receipts", m.Named("Set", m.Named("Receipt"))),
	))
	m.Own(&ir.Decl{
		Meta: &ir.Meta{Name: "Payment"},
		Node: &ir.Decl_Enumeration{Enumeration: &ir.Enum{Variants: []*ir.Variant{
			{Meta: &ir.Meta{Name: "Card"}, Fields: []*ir.Field{irtest.Field("last4", m.Named("string"))}},
			{Meta: &ir.Meta{Name: "Cash"}},
		}}},
	})

	dir := t.TempDir()
	files := sourceFiles(t, generate(t, m))
	for path, content := range files {
		writeSource(t, dir, path, content)
	}
	writeSource(t, dir, "org/jspecify/annotations/Nullable.java", `package org.jspecify.annotations;
@java.lang.annotation.Target(java.lang.annotation.ElementType.TYPE_USE)
@java.lang.annotation.Retention(java.lang.annotation.RetentionPolicy.RUNTIME)
public @interface Nullable {}
`)
	writeSource(t, dir, "org/jspecify/annotations/NullMarked.java", `package org.jspecify.annotations;
@java.lang.annotation.Target(java.lang.annotation.ElementType.PACKAGE)
@java.lang.annotation.Retention(java.lang.annotation.RetentionPolicy.RUNTIME)
public @interface NullMarked {}
`)
	writeSource(t, dir, "shop/billing/Checks.java", `package shop.billing;
final class Checks {
  static String label(Payment payment) {
    return switch (payment) {
      case Payment.Card(var last4) -> last4;
      case Payment.Cash() -> "cash";
    };
  }
  public static void main(String[] args) {
    byte[] original = {1, 2, 3};
    Receipt first = new Receipt(original);
    original[0] = 9;
    if (first.contents()[0] != 1) throw new AssertionError("constructor did not copy bytes");
    byte[] read = first.contents();
    read[0] = 8;
    if (first.contents()[0] != 1) throw new AssertionError("accessor exposed bytes");
    Receipt second = new Receipt(new byte[] {1, 2, 3});
    if (!first.equals(second) || first.hashCode() != second.hashCode()) {
      throw new AssertionError("byte arrays do not have value equality");
    }
    Order a = new Order(java.util.List.of(first));
    Order b = new Order(java.util.List.of(second));
    if (!a.equals(b)) throw new AssertionError("nested record values do not compare equal");
    ReceiptArchive archiveA = new ReceiptArchive(
        java.util.Map.of("one", java.util.List.of(new byte[] {1, 2})),
        java.util.Set.of(first));
    ReceiptArchive archiveB = new ReceiptArchive(
        java.util.Map.of("one", java.util.List.of(new byte[] {1, 2})),
        java.util.Set.of(second));
    if (!archiveA.equals(archiveB) || archiveA.hashCode() != archiveB.hashCode()) {
      throw new AssertionError("nested map or set byte arrays do not have value equality");
    }
    if (!label(new Payment.Cash()).equals("cash")) throw new AssertionError("enum switch failed");
  }
}
`)

	var sources []string
	err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".java") {
			sources = append(sources, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	classes := filepath.Join(dir, "classes")
	if err := os.MkdirAll(classes, 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"--release", "21", "-Xlint:all", "-Werror", "-d", classes}
	args = append(args, sources...)
	if output, err := exec.Command(javac, args...).CombinedOutput(); err != nil {
		t.Fatalf("javac failed: %v\n%s", err, output)
	}

	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java is not on PATH")
	}
	if output, err := exec.Command(java, "-cp", classes, "shop.billing.Checks").CombinedOutput(); err != nil {
		t.Fatalf("generated code did not preserve value semantics: %v\n%s", err, output)
	}

	writeSource(t, dir, "shop/billing/Incomplete.java", `package shop.billing;
final class Incomplete {
  static String label(Payment payment) {
    return switch (payment) {
      case Payment.Card(var last4) -> last4;
    };
  }
}
`)
	badArgs := append(args[:len(args)-len(sources)], "-cp", classes, filepath.Join(dir, "shop/billing/Incomplete.java"))
	if output, err := exec.Command(javac, badArgs...).CombinedOutput(); err == nil {
		t.Fatalf("switch missing a sealed variant unexpectedly compiled:\n%s", output)
	}
}

func writeSource(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func has(source, snippet string) bool {
	return strings.Contains(strings.Join(strings.Fields(source), " "), strings.Join(strings.Fields(snippet), " "))
}

func structure(name string, fields ...*ir.Field) *ir.Decl {
	return structureKind(name, ir.StructKind_STRUCT_KIND_VALUE, fields...)
}

func structureKind(name string, kind ir.StructKind, fields ...*ir.Field) *ir.Decl {
	return &ir.Decl{
		Meta: &ir.Meta{Name: name},
		Node: &ir.Decl_Structure{Structure: &ir.Struct{
			Kind:   kind,
			Fields: fields,
		}},
	}
}

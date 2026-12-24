package salesforce_test

import "testing"

// A Text name field and an auto-number format read back as the source.
func TestNameFieldReadsBack(t *testing.T) {
	comesBack(t, `package salesforce

type Product: Entity {
  /// What the product is called.
  productName: string
  sku: string
}

type Order: Entity { }

type Invoice: Entity {
  name: string
}

target salesforce for salesforce {
  Product => nameField(productName)
  Order => autoNumber("ORD-{000000}")
  Invoice => nameField(name)
  Invoice.name => label("Title of the invoice")
}
`)
}

// What a name field is written as.
func TestNameField(t *testing.T) {
	resp := generateSource(t, `package shop

type Product: Entity {
  title: string
  sku: string
}

target salesforce for shop {
  Product => nameField(title)
}
`)
	all := files(t, resp)
	obj := file(t, all, "objects/Product__c/Product__c.object-meta.xml")
	contains(t, obj, "<nameField> <label>Title</label> <type>Text</type> </nameField>")
	absent(t, obj, "displayFormat")
	if _, ok := all["objects/Product__c/fields/Title__c.field-meta.xml"]; ok {
		t.Error("the name field is also a custom field")
	}
}

// A name field or format that cannot be one warns and the object keeps its
// auto number.
func TestNameFieldRefused(t *testing.T) {
	resp := generateSource(t, `package shop

type A: Entity {
  note: string?
}

type B: Entity {
  count: int64
}

type C: Entity {
  title: string
}

type D: Entity { }

type E: Entity { }

type F: Entity {
  title: string = "x"
}

target salesforce for shop {
  A => nameField(note)
  B => nameField(count)
  C => nameField(missing)
  D => autoNumber("D-1")
  E => standard("Account")
  E => autoNumber("E-{0}")
  F => nameField(title)
}
`)
	for _, want := range []string{
		"A's name field is note, which is not a required string",
		"B's name field is count, which is not a required string",
		"C's name field is missing, which is not one of its fields",
		`autoNumber("D-1") needs a {0} placeholder`,
		"Account is a standard object, which keeps its own autoNumber",
		"F's name field is title, which is not a required string with no fieldType, length, or default",
	} {
		warned(t, resp, want)
	}
	if n := len(resp.GetDiagnostics()); n != 6 {
		t.Errorf("%d diagnostics: %v", n, resp.GetDiagnostics())
	}
	contains(t, file(t, files(t, resp), "objects/A__c/A__c.object-meta.xml"), "<displayFormat>A-{0000}</displayFormat>")
}

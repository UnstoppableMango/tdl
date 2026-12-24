package salesforce_test

import (
	"testing"

	"github.com/unstoppablemango/tdl/plugin"
)

// Checkbox, Number, Text, and picklist defaults read back as the source.
func TestDefaultsReadBack(t *testing.T) {
	comesBack(t, `package salesforce

type Order: Entity {
  paid: bool = true
  units: int64 = 3
  total: decimal = 9.99
  fee: decimal = -2
  note: string = "say \"hi\"\n"
  status: Status = Open
}

enum Status { Open Closed }

target salesforce for salesforce {
  Order.fee => fieldType("Currency")
}
`)
}

// A default no field type takes warns lossy.default and the field is still
// written.
func TestDefaultsUnwritten(t *testing.T) {
	resp := generateSource(t, `package shop

type Order: Entity {
  due: date = "2026-01-01"
  units: int64 = 1.5
  email: string = "a@b.c"
  flags: {Flag} = [Gift]
}

enum Flag { Gift Rush }

target salesforce for shop {
  Order.email => fieldType("Email")
}
`)
	for _, want := range []string{
		`Order.due's default "2026-01-01" is not written`,
		"Order.units's default 1.5 is not written",
		`Order.email's default "a@b.c" is not written`,
		"Order.flags's default [Gift] is not written",
	} {
		if !hasDiag(resp.GetDiagnostics(), "lossy.default", want) {
			t.Errorf("no lossy.default warning %q: %v", want, resp.GetDiagnostics())
		}
	}
	if n := len(resp.GetDiagnostics()); n != 4 {
		t.Errorf("%d diagnostics: %v", n, resp.GetDiagnostics())
	}
	if n := len(resp.GetFiles()); n != 7 {
		t.Errorf("wrote %d files, want the object, its 4 fields, and Flag's class", n)
	}
}

// A formula default warns lossy.default and the field is still read.
func TestFormulaDefaultsWarn(t *testing.T) {
	_, diags := readBack(t, []*plugin.File{
		object("Thing__c", ""),
		field("Thing__c", "Due__c", "<defaultValue>TODAY()</defaultValue><label>Due</label><type>Date</type>"),
		field("Thing__c", "Note__c", "<defaultValue>$User.Email</defaultValue><label>Note</label><length>255</length><type>Text</type>"),
		field("Thing__c", "Units__c", "<defaultValue>1 + 2</defaultValue><label>Units</label><precision>18</precision><scale>0</scale><type>Number</type>"),
	})
	for _, want := range []string{"Due__c defaults to TODAY()", "Note__c defaults to $User.Email", "Units__c defaults to 1 + 2"} {
		if !hasDiag(diags, "lossy.default", want) {
			t.Errorf("no lossy.default warning %q: %v", want, diags)
		}
	}
	if len(diags) != 3 {
		t.Errorf("%d warnings: %v", len(diags), diags)
	}
}

// A default on an Apex member warns, since it has no initializer.
func TestApexDefaultsWarn(t *testing.T) {
	resp := generateSource(t, `package shop

type Cart {
  quantity: int64 = 1
}
`)
	if !hasDiag(resp.GetDiagnostics(), "lossy.default", "Cart.quantity's default 1 is not written") || len(resp.GetDiagnostics()) != 1 {
		t.Errorf("diagnostics: %v", resp.GetDiagnostics())
	}
}

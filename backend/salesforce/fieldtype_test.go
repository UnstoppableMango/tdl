package salesforce_test

import (
	"testing"
)

// Every field type a fieldType directive names, and a custom precision,
// read back as the source.
func TestFieldTypesReadBack(t *testing.T) {
	comesBack(t, `package salesforce

type Contact: Entity {
  email: string
  phone: string?
  site: string?
  bio: string?
  notes: string?
  page: string?
  secret: string?
  fee: decimal
  rate: decimal?
  units: int64
  ratio: decimal
}

target salesforce for salesforce {
  Contact.email => fieldType("Email")
  Contact.phone => fieldType("Phone")
  Contact.site => fieldType("Url")
  Contact.bio => fieldType("TextArea")
  Contact.notes => fieldType("LongTextArea")
  Contact.notes => length(1000)
  Contact.page => fieldType("Html")
  Contact.secret => fieldType("EncryptedText")
  Contact.secret => length(100)
  Contact.fee => fieldType("Currency")
  Contact.fee => scale(2)
  Contact.rate => fieldType("Percent")
  Contact.rate => precision(5)
  Contact.rate => scale(2)
  Contact.units => precision(10)
  Contact.ratio => precision(8)
  Contact.ratio => scale(4)
}
`)
}

// A field type, length, precision, or scale its field cannot have warns and
// drops the field.
func TestFieldTypesRefused(t *testing.T) {
	resp := generateSource(t, `package shop

type Contact: Entity {
  email: decimal
  fee: string
  phone: string
  units: int64
  rate: decimal
  text: string
  small: decimal
}

target salesforce for shop {
  Contact.email => fieldType("Email")
  Contact.fee => fieldType("Currency")
  Contact.phone => fieldType("Phone")
  Contact.phone => length(40)
  Contact.units => precision(19)
  Contact.rate => precision(4)
  Contact.rate => scale(6)
  Contact.text => precision(4)
  Contact.small => precision(4)
}
`)
	for _, want := range []string{
		"Contact.email is decimal, which an Email field does not hold",
		"Contact.fee is string, which a Currency field does not hold",
		"length(40) sets the length",
		"precision(19) sets the digits",
		"Contact.rate has 6 decimal places, more than its precision of 4",
		"precision(4) sets the digits",
	} {
		warned(t, resp, want)
	}
	if n := len(resp.GetDiagnostics()); n != 6 {
		t.Errorf("%d diagnostics, want 6: %v", n, resp.GetDiagnostics())
	}
	// A precision below the default scale lowers it.
	contains(t, file(t, files(t, resp), "objects/Contact__c/fields/Small__c.field-meta.xml"), "<precision>4</precision>", "<scale>4</scale>")
	if len(resp.GetFiles()) != 2 {
		t.Errorf("wrote %d files, want the object and Small__c", len(resp.GetFiles()))
	}
}

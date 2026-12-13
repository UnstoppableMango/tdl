package salesforce_test

import "testing"

const owned = `package shop

type Order: Entity {
  id: string
  items: [LineItem] owned
}

type LineItem: Entity {
  id: string
  order: Order
}
`

// A child's one required reference to the entity owning it is master-detail.
func TestOwnedIsMasterDetail(t *testing.T) {
	resp := generateSource(t, owned)
	for _, d := range resp.GetDiagnostics() {
		t.Errorf("generating: %s", d.GetMessage())
	}
	order := file(t, files(t, resp), "objects/LineItem__c/fields/Order__c.field-meta.xml")
	contains(t, order, "<referenceTo>Order__c</referenceTo>", "<relationshipOrder>0</relationshipOrder>", "<type>MasterDetail</type>")
	absent(t, order, "<required>", "<deleteConstraint>")
	contains(t, file(t, files(t, resp), "objects/LineItem__c/LineItem__c.object-meta.xml"), "<sharingModel>ControlledByParent</sharingModel>")
}

// Under readback the owned collection, which import cannot recover, warns.
func TestOwnedIsReadBackLoss(t *testing.T) {
	resp := generateSource(t, owned+`
target salesforce for shop {
  readback
}
`)
	if !hasDiag(resp.GetDiagnostics(), "lossy.owned", "Order.items is owned") || len(resp.GetDiagnostics()) != 1 {
		t.Errorf("diagnostics: %v", resp.GetDiagnostics())
	}
}

// Each owned entity the child cannot be the detail of warns and keeps its
// lookup, and the first two in the child's field order win.
func TestOwnedWithoutMasterDetail(t *testing.T) {
	resp := generateSource(t, `package shop

type A: Entity {
  id: string
  bs: [B] owned
}

type B: Entity {
  id: string
}

type C: Entity {
  id: string
  ds: {D} owned
}

type D: Entity {
  id: string
  c: C?
}

type E: Entity {
  id: string
  fs: [F] owned
}

type F: Entity {
  id: string
  first: E
  second: E
}

type G: Entity {
  id: string
  hs: [H] owned
}

type I: Entity {
  id: string
  hs: [H] owned
}

type J: Entity {
  id: string
  hs: [H] owned
}

type H: Entity {
  id: string
  j: J
  i: I
  g: G
}

type K: Entity {
  id: string
  ks: [K] owned
  parent: K
}

type L: Entity {
  id: string
  ms: [M] owned
  m: M
}

type M: Entity {
  id: string
  ls: [L] owned
  l: L
}
`)
	all := files(t, resp)
	for _, want := range []struct{ code, text string }{
		{"lossy.owned", "A.bs is owned, and is not written as master-detail, since B holds no reference to A"},
		{"lossy.owned", "C.ds is owned, and is not written as master-detail, since D.c is optional"},
		{"lossy.owned", "E.fs is owned, and is not written as master-detail, since F holds 2 references to E"},
		{"lossy.owned", "G.hs is owned, and is not written as master-detail, since H already has two master-detail relationships"},
		{"lossy.owned", "K.ks is owned, and is not written as master-detail, since K cannot be its own master"},
		{"lossy.owned", "M.ls is owned, and is not written as master-detail, since L is already its master, through master-detail"},
	} {
		if !hasDiag(resp.GetDiagnostics(), want.code, want.text) {
			t.Errorf("no %s warning %q: %v", want.code, want.text, resp.GetDiagnostics())
		}
	}
	if n := len(resp.GetDiagnostics()); n != 6 {
		t.Errorf("%d diagnostics: %v", n, resp.GetDiagnostics())
	}
	for _, p := range []string{"D__c/fields/C__c", "F__c/fields/First__c", "H__c/fields/G__c", "K__c/fields/Parent__c", "L__c/fields/M__c"} {
		contains(t, file(t, all, "objects/"+p+".field-meta.xml"), "<type>Lookup</type>")
	}
	contains(t, file(t, all, "objects/H__c/fields/J__c.field-meta.xml"), "<relationshipOrder>0</relationshipOrder>", "<type>MasterDetail</type>")
	contains(t, file(t, all, "objects/H__c/fields/I__c.field-meta.xml"), "<relationshipOrder>1</relationshipOrder>", "<type>MasterDetail</type>")
	contains(t, file(t, all, "objects/M__c/fields/L__c.field-meta.xml"), "<type>MasterDetail</type>")
}

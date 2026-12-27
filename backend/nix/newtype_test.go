package nix_test

import "testing"

const named = `package shop
/// An address to write to.
type Email: string
type WorkEmail: Email
alias Tags = {string}
alias Inbox = [WorkEmail]
type Mail {
  to: Inbox
  tags: Tags?
}
`

func TestNewtype(t *testing.T) {
	resp, out := gen(t, named)
	contains(t, out,
		`Email = types.str // { name = "Email"; description = "An address to write to."; };`,
		`WorkEmail = Email // { name = "WorkEmail"; description = "WorkEmail"; };`,
		"Tags = set types.str;",
		"Inbox = types.listOf WorkEmail;",
		"to = mkOption { type = Inbox; };",
		"tags = optional { type = Tags; };",
		"in { inherit Email WorkEmail Tags Inbox Mail ; }",
	)
	warns(t, resp, [2]string{"lossy.newtype", "Email"}, [2]string{"lossy.newtype", "WorkEmail"})
}

func TestNewtypeEvaluates(t *testing.T) {
	_, out := gen(t, named)
	got := evaluate(t, out, `[
  (eval m.Mail { to = [ "a" ]; })
  (ok m.Mail { to = [ 1 ]; })
  (ok m.Mail { to = [ ]; tags = [ "a" "a" ]; })
  m.WorkEmail.name
  (m ? Tags)
]`)
	if want := `["{\"to\":[\"a\"]}",false,false,"WorkEmail",true]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestAliasNamingSkipped(t *testing.T) {
	resp, out := gen(t, `package shop
type Bad: {[int] -> string}
alias Bads = [Bad]
type Uses { b: Bads }
type Kept { k: int }
`)
	contains(t, out, "inherit Kept ;")
	warns(t, resp, [2]string{"", "Uses names Bad"})
}

// An alias whose name another declaration takes is expanded, and never
// names that declaration.
func TestAliasNameTaken(t *testing.T) {
	_, out := gen(t, `package shop
alias Ids = [string]
type Box { ids: Ids }
enum E { X }
target nix for shop {
  E => name("Ids")
}
`)
	contains(t, out, "ids = mkOption { type = types.listOf types.str; };", "Ids = types.enum [")
}

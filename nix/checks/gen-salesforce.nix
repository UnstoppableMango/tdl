# Checks the salesforce backend's metadata XML is well formed. Nothing checks
# the Apex, which has no parser outside an org.
{
  smokeCheck,
  findutils,
  libxml2,
}:
smokeCheck "salesforce" [
  findutils
  libxml2
] "find out -name '*.xml' -exec xmllint --noout {} +"

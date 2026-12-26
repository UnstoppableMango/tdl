# The Salesforce backend

Design document.

The Salesforce backend turns a resolved model into Salesforce DX source: custom object metadata for the entities, and Apex for everything else.
It is called `salesforce` in a target block, ships compiled into `tdl` and as `tdl-gen-salesforce`, and is implemented in `backend/salesforce` on the shared pieces [schema-backends.md](schema-backends.md) describes.

## Two halves

An entity is identified and stored, so it becomes a `CustomObject`.
A value, a mixin, and an enum are shapes code passes around, so each becomes an Apex type.
Apex names an entity by its SObject type, `Order__c`, so an entity gets no Apex class.

| TDL | Output |
| --- | --- |
| entity | a `CustomObject` named `<Name>__c`, with a `CustomField` per field it can store |
| entity marked `standard("Account")` | a `CustomField` per field it can store on the standard object, and no object file |
| value, mixin | an Apex `public class` with a public member per field |
| fieldless enum | an Apex `public enum`, and a restricted picklist wherever an object field holds it |
| fielded enum | an Apex class holding a `Kind` enum, a `kind` member, and an inner class and member per variant with fields |
| union | the same class with a member per alternative and no inner class, which would hide the alternative it is named for; no column holds one |
| newtype, alias | expanded to its base in both halves |

Generics, classes, units, and externs warn and skip the declaration reaching them; constraints warn and the declaration is still emitted.

Apex has no union, so a fielded enum has the shape of a protobuf `oneof`: `kind` says which variant a value is, and the member for each other variant is null.
A variant's class is an inner class, such as `Payment.Card`, since an org has one namespace for top-level classes.

## Objects

| TDL | Field type | Apex |
| --- | --- | --- |
| `string` | `Text`, length 255 | `String` |
| `int` | `Number`, precision 18, scale 0 | `Long` |
| `int32` | `Number`, precision 18, scale 0 | `Integer` |
| `int64` | `Number`, precision 18, scale 0 | `Long` |
| `uint32` | `Number`, precision 18, scale 0 | `Long` |
| `uint64` | `Number`, precision 18, scale 0 | `Decimal` |
| `float32` | `Number`, precision 18, scale 6 | `Double` |
| `float64` | `Number`, precision 18, scale 6 | `Double` |
| `bool` | `Checkbox`, default false | `Boolean` |
| `bytes` | warn | `Blob` |
| `decimal` | `Number`, precision 18, scale 6 | `Decimal` |
| `uuid` | `Text`, length 36 | `String` |
| `instant` | `DateTime` | `Datetime` |
| `date` | `Date` | `Date` |
| `duration` | `Text`, length 64 | `String` |

A `Number` holds 18 digits, the most an org stores, unless a `precision` directive says fewer; a duration is ISO 8601 text; an org has no binary field, so `bytes` has no column.

A `fieldType("X")` directive stores a field as another field type that holds the same primitive, and any other pairing warns and drops the field:

| Field type | Holds | Written with |
| --- | --- | --- |
| `Email`, `Phone`, `Url`, `TextArea` | `string` | nothing more |
| `LongTextArea` | `string` | length 32768, 3 visible lines |
| `Html` | `string` | length 32768, 25 visible lines |
| `EncryptedText` | `string` | length 175, masked with asterisks |
| `Currency`, `Percent` | `decimal` | precision 18, scale 6 |

A field naming another entity is a `Lookup` to its object, or a `MasterDetail` when a `master` directive marks it or that entity owns this one (#1464).
A `master` directive on a reference that cannot be master-detail, one that is optional, names its own entity or one already its detail, or would be a third, warns and writes a `Lookup`; marked fields count first toward the two.
An entity holding a list or set of another `owned` makes the child's one required field naming it a `MasterDetail`, at most two per child in its field order, as an org allows.
The owned field itself is written as nothing more, and warns `lossy.owned` when the child holds no such field, holds two, holds an optional one, is a standard object, is the owner itself, is already the owner's master, or already has two master-detail fields; under `readback` a written one warns `lossy.owned` too, since import cannot recover the owner's field.
A field holding a fieldless enum is a restricted `Picklist`, and one holding a `Set` of one is a restricted `MultiselectPicklist`.

A field that is not optional is required, except a `Checkbox`, which is never empty, and a `MultiselectPicklist`, where an empty set is a value.
A required `Lookup` refuses the delete of what it points at, and an optional one clears itself; a `MasterDetail` is always required and deleted with its master.

A field's default is its `defaultValue` on a `Checkbox`, a number field, and a `Text` field, where it is a formula string literal, and its value's `default` on a `Picklist`.
A fractional number on an integer field, and any other default or field type, warns `lossy.default` and the field is written without it; a `Checkbox` with none defaults to false.

Every other shape has no column: a `List`, a `Map`, a set of anything but a fieldless enum, a value, and a fielded enum.
Such a field warns and the object is written without it, where a schema backend would skip the declaration, because an object missing a column still deploys.

An object's name field is an auto number, `<Name>-{0000}`, since a model says nothing about what names a row, or the format an `autoNumber("X")` directive gives, which needs a `{0}` placeholder of zeros.
A `nameField(field)` directive makes a required `string` field with no `fieldType`, `length`, or default the object's `Text` name field, which an org caps at 80 characters, labelled as the field is and described by its doc comment, in place of a custom field; any other field warns and the object keeps its auto number.
Import reads a `Text` name field back as a field named for its label, or `name` with a `label` when the label is not one a name gives, so under `readback` a field whose name its label does not give warns `lossy.name`.
Its sharing model is `ReadWrite`, or `ControlledByParent` when it has a `MasterDetail` field, and its deployment status is deployed.

## Standard objects

Hand-written Salesforce source adds custom fields to the objects an org already declares, such as `Account`, and looks up to them.
A `standard("<ApiName>")` directive on an entity maps it to that standard object, under whatever name the model gives it:

```tdl
target salesforce for shop {
  Customer => standard("Account")
  Customer.name => standard("Name")
}
```

The org declares the object, so no object file is written: each field the entity can store is a custom field in `objects/Account/fields/`, written as on a custom object.
A lookup to the entity names `Account`, and so does an Apex member holding it, since `Account` is its SObject type.
`label`, `plural`, `nameField`, and `autoNumber` belong to the object, which keeps its own, so on a standard entity they warn and do nothing.

`standard("<FieldApiName>")` on a field of any entity marks a field the object already has, such as `Name` or `CreatedDate`: nothing is written for it.
A `key` naming such a field warns, since only a custom field is made an external ID.
Two fields standing for one standard field warn.

The directive names a standard object or field, so a name holding `__`, a custom object's `Tier__c` or a managed package's `acme__Thing`, warns: on an entity it skips the entity, and on a field it drops the field.
The backend holds no list of standard objects or their fields, so it trusts the name.
`standard` on a declaration that is not an entity, or on its fields, warns and does nothing.
Import reads a folder `objects/<Name>/` with no object file, where `<Name>` holds no `__`, as an entity named for it with `standard("<Name>")` and its custom fields, and a lookup to a standard object no folder extends as an empty entity marked `standard`.
The standard object's own object file, if the folder holds one, warns and is not read.
A standard field is not in the source, so a field marked `standard` does not read back: read-back loss under `lossy.unsupported`.
An entity whose name is not the object's reads back under the object's, read-back loss under `lossy.name`.
One with no custom field writes nothing, so it reads back only where a lookup names it.

A `key` directive, as the `go` target reads it, makes the named field a unique external ID.
An external ID is one `Text` or `Number` field, so a key of several fields or of any other type warns and the object is written without one.

## Apex

A collection is `List<T>`, `Set<T>`, or `Map<K, V>`.
Every Apex variable may be null, so an optional type is the type it wraps.
A member has no initializer, so a field's default warns `lossy.default`.

A member keeps its TDL name, and an enum value keeps its variant's name, so `JSON.serialize` writes the shape the other wire backends describe and an Apex enum value matches its picklist value.

Every class declares the API version in its `.cls-meta.xml`.

## Invocable actions

An invocable action is Apex a Flow calls, and the values it takes and returns are classes whose members carry `@InvocableVariable`.
A bare `invocable` directive on a value or a mixin writes its class that way, and on any other declaration warns and does nothing:

```apex
public class OrderRequest {
    @InvocableVariable(label='Grand Total' description='What is owed.' required=true)
    public Decimal grandTotal;
    @InvocableVariable(label='Note')
    public String note;
}
```

The `label` is the field's `label` directive, or its words capitalized and separated by spaces; the `description` is its doc comment and deprecation, left out when it has neither.
A field that is not optional is `required=true`, the one nullness Apex declares.
`T | null` is not required and warns `lossy.optional`, since Flow tells an absent value from a present one but has no null.

Flow passes primitives, sObjects, other invocable classes, and a `List` of one of those.
A field holding a `Set` or a `Map`, or a `List` of collections, warns `lossy.collection`, and one holding a value that is not invocable, or an enum, warns `lossy.unsupported`; either is left out of the class, which is still written.
The backend writes data shapes only, never an `@InvocableMethod`.
Import reads a class with an `@InvocableVariable` member back as a struct marked `invocable`.
A member is `T` only under `required=true`, and `T?` otherwise; a `label` other than the one its name gives is a `label` directive, and a `description` is the doc comment when the class has no ApexDoc there.

## Names

An object or a field is named in Pascal case with `__c` after it, and labelled with its words capitalized and separated by spaces.
An Apex type is Pascal case, and a `prefix` directive on the target block prepends to every one, since an org has one namespace for classes.

| Directive | On | Does |
| --- | --- | --- |
| `name("X")` | a declaration, a field, a variant | the API name, before any `__c` |
| `label("X")` | an entity, a field | the label the org shows |
| `plural("X")` | an entity | the plural label, which is otherwise the label and an `s` |
| `key(field)` | an entity | the field that becomes a unique external ID |
| `nameField(field)` | an entity | the field that is its `Text` name field |
| `autoNumber("X")` | an entity | its auto-number name field's display format |
| `master` | a required reference to an entity | `MasterDetail` in place of `Lookup` |
| `length(n)` | a `Text`, `LongTextArea`, `Html`, or `EncryptedText` field | its length: 1 to 255, 256 to 131072, or 1 to 175 for `EncryptedText` |
| `precision(n)` | a `Number`, `Currency`, or `Percent` field | its digits, scale included, from 1 to 18; a default scale above it is lowered to it |
| `scale(n)` | a `decimal` field | its decimal places, at most its precision |
| `fieldType("X")` | a `string` or `decimal` field | the field type it is stored as (see [Objects](#objects)) |
| `standard("X")` | an entity, an entity's field | the standard object or field it stands for (see [Standard objects](#standard-objects)) |
| `invocable` | a value, a mixin | its class is an invocable action's input or output (see [Invocable actions](#invocable-actions)) |
| `prefix("X")` | the target block | prepended to every Apex type's name |
| `apiVersion("X")` | the target block | the API version each class declares, `66.0` by default |

Each of these warns and skips the declaration reaching it:

- a name that is not a letter followed by letters, digits, and single underscores, or that ends in an underscore
- a name longer than 40 characters, not counting `__c`
- an Apex name that is a reserved word, which includes `type`, `date`, and `number`
- an Apex type named like a standard type an org already declares, such as `Account`, `Contact`, `Order`, or `User`, which `name` or `prefix` resolves; an entity has no Apex type, and one marked `standard` names the org's own
- a `standard` directive naming a custom or managed-package name, one holding `__`
- two names differing only in case, since Salesforce compares names without case

## Output

The backend writes Salesforce DX source format, one file per component.
The target's `out` is a package directory such as `force-app/main/default`.

```text
objects/<Object>__c/<Object>__c.object-meta.xml
objects/<Object>__c/fields/<Field>__c.field-meta.xml
objects/<Standard>/fields/<Field>__c.field-meta.xml
classes/<Class>.cls
classes/<Class>.cls-meta.xml
```

Elements are in the order an org retrieve writes them, so generated and retrieved metadata diff cleanly.
Every file starts with `Code generated by tdl. DO NOT EDIT.` in its comment syntax.
A doc comment is an object's or a field's `description` and an Apex type's ApexDoc.
A deprecation is appended to the description, and is an `@deprecated` ApexDoc tag rather than the `@Deprecated` annotation, which Apex accepts only in a managed package.

## Import

`tdl import --from salesforce` reads the object and field metadata among its files, `objects/<Object>/<Object>.object-meta.xml` and `objects/<Object>/fields/*.field-meta.xml`, and the Apex classes, `*.cls` and `*.cls-meta.xml`, and triggers, `*.trigger`, into package `salesforce`, since the source names none.
A field's object is the `objects/<Object>/` segment of its path, and a field with no object file beside it warns and is not read.
Under `annotate`, each custom object carries a note in a `tdl:` line ending its `description`, and each Apex class in an `@tdl` ApexDoc tag: the declaration's index among the model's items, and the declaration whole as TDL when its files do not read back as it, which generating checks by reading them.
The first class's note, or `staticresources/tdl.resource` when the model has no class, also carries the package, its doc comment, its imports, and every item no object or class carries: newtypes, aliases, classes, units, generics, standard objects' entities, skipped declarations, and the target block.
Import reads a model from the notes when the files hold one; a declaration no note places is read after them, unless an item carries one by its name, such as a standard object's entity.
An object's description holds 1,000 characters; a note that would pass that warns `lossy.unsupported` and carries only the declaration's index, so the object reads back as it would without `annotate`.
Under `readback`, generating reports what import would not read back: a newtype or an alias expanded where used, a mixin read as a value, an include flattened into its fields, a primitive whose column or Apex type reads as another, `T | null` read as `T?`, and an Apex member's `T?` read as `T`.
Where the column or the Apex type holds values the primitive does not, such as `int32` in a `Number` or `uint64` in a `Decimal`, it is output loss instead, warned with or without `readback`.

A custom object is an entity, and its fields read back as generating writes them:

| Field type | TDL |
| --- | --- |
| `Text` | `string`, with `length` when it is not 255 |
| `Email`, `Phone`, `Url`, `TextArea`, `LongTextArea`, `Html`, `EncryptedText` | `string` with `fieldType`, and `length` when it is not the type's |
| `Number`, scale 0 | `int64`, with `precision` when it is not 18 |
| `Number`, scale above 0 | `decimal`, with `precision` when it is not 18 and `scale` when it is not 6 |
| `Currency`, `Percent` | `decimal` with `fieldType`, `precision`, and `scale` as for a `Number` |
| `Checkbox` | `bool` |
| `Date`, `DateTime` | `date`, `instant` |
| `Lookup` | the entity its object reads as, marked `standard` for a standard object (see [Standard objects](#standard-objects)) |
| `MasterDetail` | the same, required, with `master` |
| restricted `Picklist` | an enum named for the field, or for its entity and the field when another enum takes the name |
| restricted `MultiselectPicklist` | a set of that enum |

A field that is not required is optional, but for a `Checkbox` and a `MultiselectPicklist`; a required one of those is read-back loss.
A literal `defaultValue`, `true` on a `Checkbox`, a number, or a quoted string on a `Text` field, and a picklist value marked `default`, are the field's default.
An external ID is the entity's `key`; a second warns.
A `Text` name field is a `string` field the entity's `nameField` names, and an auto number in another format is an `autoNumber`; a name field labelled otherwise is named in the object's `lossy.unsupported` warning.
A description is a doc comment, and its last line a deprecation when it starts with `Deprecated.`.
Names come back by the convention: `__c` stripped, a declaration in Pascal case and a field in camel case, with `name`, `label`, and `plural` written only where the convention would not regenerate them.

What has no TDL form warns and is not read:

- a field type generating never writes, such as `Time`, `AutoNumber`, `Summary`, or `Location`, a formula field of any type, and a `Lookup` to a custom object not imported or in a managed package's namespace, drop the field under `lossy.unsupported`, warning at the field's `type` or `formula` element
- a standard object's own object file, `objects/Account/Account.object-meta.xml`, warns and its custom fields are still read, and a field or object in a managed package's namespace, `acme__Tier__c`, drops under `lossy.unsupported`
- a validation rule, in the object file or under `validationRules/`, warns `lossy.constraint`, and a `unique` field that is not an external ID does too
- a default that is a formula other than a literal, such as `TODAY()`, and a second picklist default or any multi-select picklist default, warn `lossy.default` and the field is read without it
- every other element and folder generating does not write, or writes differently, such as a `sharingModel` other than `ReadWrite` or `ControlledByParent`, or a `listViews` folder, is named in one `lossy.unsupported` warning per object
- a length outside its type's bounds, a precision outside 1 to 18, or a scale above the precision, is read without its `length`, `precision`, or `scale` and warns `lossy.unsupported`
- an external ID on a field other than `Text` or `Number` is not read as the key and warns `lossy.unsupported`
- an object or field whose name is another's, by case or by the convention, `Line_Item__c` beside `LineItem__c`, or a prelude declaration's, drops under `lossy.unsupported`, and a picklist's enum takes its entity's name first

### Apex classes

`internal/apex` parses a class file: ANTLR's Go target generates it from [apex-dev-tools/apex-parser](https://github.com/apex-dev-tools/apex-parser)'s grammar, vendored in `grammar/` with its BSD-3 license, so import needs neither cgo nor a JVM.
The grammar folds case itself, so the parser needs no case-folding input stream.
`make apex` regenerates it from a copy of the grammar renaming what Go cannot compile: the actions' `this`, and the `newExpression` label, whose context the Go target would name like the `expression` rule's constructor.
`checks.generate-apex` runs the same regeneration and fails on any difference from what is committed.

Import reads the shapes generating writes:

| Apex | TDL |
| --- | --- |
| a class of fields and auto properties | a value |
| an enum | a fieldless enum, or the picklist's enum of the same name and values |
| a class holding a `Kind` enum, a `kind` member, and an inner class and member per fielded variant | a fielded enum |
| any other inner class or enum | a declaration of its own |

Each member reads as `T`, without a warning, since every Apex variable may be null; generating reports the loss under `readback`.
A member closing a cycle of classes reads as `T?`, since a value holding itself has no finite value.
A mixin reads as a value.
An auto property, `{ get; set; }`, reads as the field generating writes; one whose accessors are not a plain `get` and `set` still reads, with a `lossy.unsupported` warning, since it regenerates as a public field.
An inner type is named for itself, and a bare name within its outer class names it before a top-level type; elsewhere `Outer.Inner` names it.
Under `readback` it reports `lossy.name`, since it regenerates as a class of its own.
`String`, `Integer`, `Long`, `Double`, `Decimal`, `Boolean`, `Blob`, `Datetime`, and `Date` read as `string`, `int32`, `int64`, `float64`, `decimal`, `bool`, `bytes`, `instant`, and `date`; `List<T>`, `Set<T>`, and `Map<K, V>` as `[T]`, `{T}`, and `{K -> V}`; `X__c` as the entity object `X__c` reads as; and a class's name as that class.
An ApexDoc comment is a doc comment, and its `@deprecated` tag a deprecation.
A class whose name an object's entity has reads as `<Name>Class` with `name("<Name>")`.
The classes' `apiVersion` is the target block's `apiVersion` when it is not `66.0`; when they disagree, the highest, with one `lossy.unsupported` warning.
A class file that does not parse fails the import at the syntax error.

A shape generating never writes warns under `lossy.unsupported` and is not read, one warning for each:

- a member of a standard type, such as `Id`, `Time`, `Object`, or `SObject`, an array, or a type not imported
- a method, constructor, initializer, property with an accessor body, or `static` member, while the class keeps its fields; an initializer on a field warns `lossy.default` and keeps the field
- an interface, an `abstract` or `virtual` class, a class that extends or implements a type, and a class or Apex enum named like a picklist's enum with other values or like another declaration, with every member naming it
- a trigger
- a class metadata file naming no API version

Each object and field file's normal form for the round-trip corpus is the file parsed and written again without those elements.
A class's normal form is its tokens and ApexDoc text, one per line, so layout and line comments do not count, with a plain auto property as a field, and its metadata's is its API version.

## Checking the output

The tests check that every XML file is well formed and assert on the elements, and `checks.gen-salesforce` runs `xmllint` over the metadata generated from `testdata/gen/smoke`.
Neither checks Apex, which has no compiler outside an org.
`sf project deploy validate` against an org checks both, and CI has no org.

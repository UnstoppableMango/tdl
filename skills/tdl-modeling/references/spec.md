# TDL Specification

TDL describes domain models: what things are, what identifies them, how they relate, and what values they may hold.
It has no implementations, expressions, control flow, or runtime: it describes a function's signature, never its body.

The formal grammar is in [grammar.ebnf](grammar.ebnf).
This document is canonical where the two disagree.

## Design commitments

The core is small: most of what looks like a type system is TDL library code in a replaceable prelude.

1. **Identity is first class.** A type conforming to the prelude's `Entity` class has identity that persists across changes to its contents. Any other type is defined entirely by its contents.
1. **The model is target-neutral.** The model describes the domain and names no target. A fact true of the domain belongs in the model, where every backend reads it; how one target spells, lays out, numbers, or places it belongs in a separate `target` block.
1. **Constraints are syntax, not semantics.** The compiler parses and resolves constraints but does not evaluate them. Backends decide what a constraint means.
1. **Behavior belongs to backends.** `owned` says a child is part of its parent. It does not say what happens on delete.
1. **Abstraction is library-level.** Generics, kinds, classes, and instances let shared structure be declared once instead of copied between declarations or re-encoded in every backend.

## Lexical structure

Identifiers are letters, digits, and underscore, not starting with a digit.
Declaration keywords are reserved; modifiers and constraint names are not, so `owned`, `length`, and `min` remain usable as field names.
A reserved word followed by `:` is a field name, so a field may be called `type`.
Inside a target block, a directive name or path segment may be a reserved word, since that namespace belongs to the backend.
A package path segment may also be a reserved word, so `package google.type` and `target protobuf for google.type` can mirror another schema's namespace.
Every other name is an ordinary identifier, so `type type { ... }` and `x: type` are both errors.
Comments run from `//` to end of line.
A `///` comment is a doc comment: it attaches to the following declaration, field, or variant and is carried into the model for every target.
Literals are strings (`"..."`), integers, floats, booleans, regexes (`/.../`), and bracketed lists.

Whitespace, including line breaks, is insignificant.
A declaration, field, or variant ends where the next begins, so `enum Role { admin member guest }` is valid on one line.

Commas are required between items inside `<...>`, conformance lists, and list literals, and are not permitted inside `{ ... }` blocks.

## Packages and imports

```tdl
package billing

import "std/prelude" as _
import "std/si" as si
```

A file declares at most one package.
A doc comment above `package` documents the package.
An import binds a path to a local name; `_` merges the imported names into the current scope without a qualifier.
A name read through an alias, `si.Metre`, must be one the imported file declares and exports, and of the kind its position takes: a type where a type belongs, a class after `requires`, in a conformance list, or after `instance`.

There is no version syntax; the repository holding a schema versions it.

### Visibility

A declaration whose name begins with an upper-case letter is exported from its package.
Everything else is package-private.

Visibility applies to declarations only; a field is visible wherever its declaration is.

`primitive` and `unit` declarations are always exported.
A unit's casing carries meaning (`m` is metre, `M` is mega), so it cannot also signal visibility.

## Roots and the prelude

No type is built in.
`primitive` introduces a root type, telling the compiler only that it is opaque and irreducible.

```tdl
primitive string
primitive int
primitive bool
primitive bytes
primitive int32
primitive uint32
primitive int64
primitive uint64
primitive float32
primitive float64
```

A primitive may take a kind, which is how the collection constructors are introduced.

```tdl
primitive List: type -> type
primitive Set:  type -> type
primitive Map:  type -> type -> type
```

The standard prelude declares these roots and the ordinary types built on them (`decimal`, `uuid`, `instant`, `date`, `duration`).
A project may import a different prelude; the compiler does not decide which types exist.

## Types

### Newtypes

`type` followed by `:` and a type, with no body, declares a newtype: a distinct type over another type, optionally constrained.

```tdl
type Email: string where {
  matches(/^[^@]+@[^@]+$/)
  length(3..254)
}

type UserId: uuid
```

A newtype is not interchangeable with the type it is built on: `UserId` and `OrderId` are different types though both are `uuid`.

### Aliases

`alias` declares a transparent abbreviation, expanded before any comparison, so `Handler` and its expansion are the same type.

```tdl
alias Handler = {string -> [Event]}
alias Result<T> = Either<Error, T>
```

Aliases may take parameters, which are applied by substitution.
Use `type` when the distinction should be enforced and `alias` when it should not.

### Values

`type` followed by a body declares a domain type.
One that does not conform to `Entity` is a value, defined by its contents: two values with equal fields are the same value.

```tdl
type Money {
  amount: decimal
  currency: Currency
}
```

A newtype's constraints open with `where`, so a `{` after the name, the conformance list, or the `requires` clause always opens a body.

### Entities

A type conforming to the prelude's `Entity` class is an entity: its identity survives changes to its contents.

```tdl
type Order: Entity {
  id: OrderId
  customer: User
  items: [LineItem] owned
  total: Money
}

type LineItem: Entity {
  order: Order
  sku: SKU
  quantity: int where { min(1) }
}
```

Conformance through an instance, or through a class that requires `Entity`, also makes a type an entity.
A class named `Entity` declared in a file shadows the prelude's, and conforming to it confers no identity.

`: Entity` does not say which fields identify an entity.
Which fields do is a fact about the domain, so it belongs in the model, though the syntax for it is not designed yet; until it is, a backend that needs it reads a `key` directive in its target block:

```tdl
target sql for shop {
  LineItem => key(order, sku)
}
```

What a backend does with a key, a primary key, a `Key()` method, or a unique external ID, is the backend's.

### Enums

An enum is a closed set of variants.
A variant may carry fields, which makes `enum` the language's sum type.

```tdl
enum Payment {
  Card { last4: string brand: CardBrand }
  Bank { routing: string account: string }
  Credit
}

enum Currency { USD EUR GBP }
```

Enums are sealed: the declaring package fixes the variants and no other package may extend them, so a backend can generate exhaustive handling.

### Recursion

Entities may be mutually recursive without restriction, since a cycle between entities is a graph of references.

```tdl
type Order: Entity { items: [LineItem] owned }
type LineItem: Entity { order: Order }
```

Any other struct, every enum, and every newtype must have a finite value.
A collection or an optional always has one, since it may be empty.
A struct has one when every field's type has one, a newtype when its base does, and an enum when at least one variant's fields all do, so a fieldless variant ends any recursion through its enum.
An enum holds its variants' fields inline, so conforming to `Entity` does not exempt one.

`type Node { next: Node }` has no finite value and is an error; `next: Node?` and `children: [Node]` are fine.
So is a syntax tree, since every `Expr` is a finite tree whose leaves are `Int`:

```tdl
enum Expr {
  Int { value: int64 }
  Binary { op: BinOp lhs: Expr rhs: Expr }
}
```

The rule needs nothing more for mutual recursion: `Stmt` may hold `Expr` and `Expr` hold `Stmt` when either has a variant that reaches neither.
`enum Loop { A { x: Loop } B { y: Loop } }` has no variant that ends the recursion, and is an error.

Aliases may never be recursive, since they are expanded rather than referenced.

## Parameters and kinds

Any declaration may take parameters.

```tdl
type Page<T> {
  items: [T]
  next: Cursor? | null
}
```

A parameter has a kind: one of the two base kinds, `type` and `unit`, or an arrow between kinds.

| Kind | Inhabited by |
| --- | --- |
| `type` | `Email`, `[LineItem]`, `Money` |
| `unit` | `kg`, `N`, `kg*m/s^2` |
| `type -> type` | `[_]`, `{_}`, `Option` |

Kinds are inferred from how a parameter is used.
A parameter applied to an argument has an arrow kind; one used directly as a field type has kind `type`.

```tdl
type Collection<f, T> {
  items: f<T>          // f is inferred as type -> type
}
```

An explicit annotation is permitted.

```tdl
type Collection<f: type -> type, T: type> {
  items: f<T>
}
```

Kinds also decide what `<...>` means: an argument of kind `unit` attaches a unit, and one of kind `type` fills a declared parameter.
Unit application is therefore not a special case in the grammar.

## Classes, mixins, and instances

Contracts and reuse are separate mechanisms: a class says what a type must provide, and a mixin provides it.

### Classes

A class is a contract and declares nothing into the types that satisfy it.
A class is not a type, so naming one where a type belongs, as a field's type or a type argument, is an error.

```tdl
class Auditable {
  createdAt: instant
  updatedAt: instant
}
```

A class may require a field or an associated type.

```tdl
class Paged {
  type Cursor          // an implementor supplies a type
  pageSize: int
}
```

A required field binds every type satisfying the class: the type declares a field of that name and type, itself or through an `include`.
A type that conforms without one is an error where it conforms, so a backend can read a field through the class.
A field typed by one of the type's parameters, as `createdAt: T`, does not satisfy a required `createdAt: instant`, since an instantiation could choose another type.

A class requires a method as it requires any field, through the member sugar of [Functions](#functions).

```tdl
class Store<T> {
  get(id: string) -> Option<T>
}
```

A function-typed field satisfies a required one when its parameters' types, in order, and its result match; parameter names take no part, so `get(key: string) -> Option<T>` satisfies it.

A class may require other classes; satisfying it requires satisfying them.

```tdl
class Auditable: Timestamped { ... }
```

A class may take parameters, including higher-kinded ones, so a target can dispatch on structure instead of on a named type.

```tdl
class Container<f: type -> type> { }

type Page<f, T> requires Container<f> {
  items: f<T>
}
```

A class with more than one parameter states a relationship between types.

```tdl
class Projection<from, to> { }

instance Projection<Order, OrderSummary>
```

A multi-parameter class declares no fields on either participant; backends read the relationship itself.

A functional dependency states that some parameters determine others.

```tdl
class Projection<from, to> | from -> to { }
```

With that dependency, `Projection<Order, OrderSummary>` and `Projection<Order, OrderBrief>` cannot both exist, so `Order` has one projection.

### Constraints on parameters

A `requires` clause constrains the parameters of any declaration that takes them.

```tdl
type Envelope<T> requires Auditable<T> {
  body: T
  receivedAt: instant
}
```

`Entity` is a prelude class, so "any entity" is `requires Entity<T>` without a special form.
A class requiring `Entity` says an implementor must have identity, never which field carries it.

### Mixins

A mixin is reuse: `include` copies its fields into the including declaration.

```tdl
mixin Timestamps {
  createdAt: instant
  updatedAt: instant
}

type User: Entity, Auditable {
  id: UserId
  include Timestamps
  email: Email
}
```

Including a mixin and satisfying a class are independent: a type may satisfy `Auditable` by declaring the fields itself.

### Instances

Conformance is nominal: a type with the right fields does not satisfy a class until it says so, and a type that says so must have them.

Conformance is declared on the declaration:

```tdl
type User: Entity, Auditable { ... }
```

Or separately, which lets a class be applied to a type declared elsewhere:

```tdl
instance Auditable<shipping.Address>
instance Auditable for shipping.Address    // sugar for the same thing
```

The general form is `instance C<T, ...>`.
`for` is sugar available when the class takes exactly one parameter.

An instance supplies bindings for any associated types the class requires.

```tdl
instance Paged for OrderList {
  type Cursor = OrderCursor
}
```

An instance may be parameterized and conditional, which is how generic types participate in classes.

```tdl
class Archived { }

instance <T> Archived<Page<T>> requires Archived<T>
```

That reads: a page of archived things is archived.
An instance supplies no fields, so its head's constructor must declare every field the class requires, as any satisfying type does, and a conditional instance is most useful for a class that requires none.
Two rules keep the search for a conditional instance finite: an instance head must be a type constructor applied to distinct parameters, and every constraint in the `requires` clause must be structurally smaller than the head.
An instance that would require unbounded search is rejected where it is declared, not where it is used.

A separate instance is legal only in the package that declares the class or the package that declares the type, so it is always findable from one end of the relationship.

## Type references

### Collections

| Form | Meaning | Desugars to |
| --- | --- | --- |
| `[T]` | ordered, duplicates allowed | `List<T>` |
| `{T}` | unordered set | `Set<T>` |
| `{K -> V}` | map | `Map<K, V>` |

Collections are prelude types and the bracket forms are sugar, so `List` and `Set` can be passed to a higher-kinded parameter and a replacement prelude can change what a collection is.

Cardinality has no separate syntax.
It comes from the collection form, optionality, and the `length` constraint: `items: [LineItem] where { length(1..) }` is one-or-more.

### Optional and nullable

| Form | Meaning |
| --- | --- |
| `T` | required, present |
| `T?` | may be absent |
| `T \| null` | present, may be null |
| `T? \| null` | may be absent, and may be null when present |

The distinction is preserved through to backends.

Neither is primitive; the prelude declares both, and the syntax is sugar:

```tdl
enum Option<T>   { Some { value: T } None }
enum Nullable<T> { Present { value: T } Null }
```

`T?` is `Option<T>` and `T | null` is `Nullable<T>`.
A replacement prelude may redefine what absence means; the sugar follows whatever `Option` and `Nullable` are bound to.

### Unions

`A | B` is an anonymous union: a value of the type is one of its alternatives.

```tdl
type Order {
  payment: Card | Bank
  reference: string | int
  note: (string | Markdown)?
  parent: Order | OrderId | null
}
```

A union is a set, so `A | B` and `B | A` are the same type.
Duplicates collapse, a union inside a union flattens, and an alias of a union flattens where it is used, so `alias Funds = Card | Bank` makes `Funds | Credit` the union of three.
Alternatives are compared after aliases expand, and two fields that spell the same set have the same type.

An alternative is a declaration, a primitive, a collection, or an applied generic.
A class, a unit, a function type, and a type that mentions a type parameter are not alternatives.
A union has at least two alternatives, so `string | string` is an error.

A reader takes a value's JSON type to choose its alternative, so two alternatives with the same JSON type are an error unless both carry a discriminant:

| JSON type | Alternatives |
| --- | --- |
| string | `string`, `bytes`, `decimal`, `uuid`, `instant`, `date`, `duration`, a fieldless enum |
| number | `int`, `int32`, `int64`, `uint32`, `uint64`, `float32`, `float64` |
| boolean | `bool` |
| array | a list or a set |
| object | a map |
| object with a discriminant | a struct, a fielded enum |

A newtype has its base's JSON type.
`string | int` and `Card | Bank | [Card]` are unions; `string | uuid`, `int | float64`, `Email | string`, and `{string -> int} | Card` are errors.

A union is an enum with one variant per alternative.
Each variant is named for its alternative: `Card` for a declaration, `String` for a primitive, `ItemList` for `[Item]`, `ItemSet` for `{Item}`, `StringIntMap` for `{string -> int}`, and `ItemPage` for `Page<Item>`.
The enum is named by joining its variants' names, sorted, with `Or`, so `Card | Bank` is `BankOrCard`.
Two alternatives that make one variant name, and a union whose name a declaration already has, are errors.
Nothing can name the enum, so it conforms to no class and no target path reaches it.

A union follows an enum's [recursion](#recursion) rule: it has a finite value when some alternative has one.
A field holding a union takes no constraint; a constrained alternative is a newtype.

`?` binds to one type, so an optional union is parenthesized: `(A | B)?`.
`A | B?` and `A? | B` are errors that name the parenthesized form.
`null` may only be the last alternative, and it wraps the rest: `A | B | null` is `Nullable<A | B>`, and `(A | B)? | null` is `Nullable<Option<A | B>>`.

Parentheses group any type reference.
Inside `<...>`, where a parenthesis also groups a unit, a group holding `|`, `?`, or a collection is a type, and a group holding `*`, `/`, or `^` or a lone name is a unit.

### Functions

A function type is a parameter list and a result.

```tdl
alias Handler = (req: Request) -> Response

type WidgetService {
  getWidget(id: string, locale: string) -> Widget
  notify(w: Widget)
  find: (query: string, limit: int) -> [Widget]
  onChange: Widget -> ()
  filters: [(Widget) -> bool]
}
```

A parameter has a name or none, and the parameters of one list are all named or all unnamed, so `(id: string, int) -> Widget` is an error.
`-> ()` is no result.
A function type is a type of kind `type`, so it goes anywhere a type goes: a field, an alias, a list's element, or a type argument.
TDL describes the signature only; nothing gives a function a body.

`T -> R` is shorthand for `(T) -> R`.
The arrow binds looser than `|` and `?`, so `A | B -> C?` is `(A | B) -> C?`, and it associates to the right, so `A -> B -> C` is a function returning a function.
Only a parameter list is a function of several parameters: `(A, B) -> C` takes two, and `A -> B -> C` takes one.
An optional function type, and a function type as a map's key or value, is parenthesized: `((Widget) -> bool)?`.

In a type or class body, `name(params) -> R` is member sugar for the field `name: (params) -> R`, and leaving out `-> R` means no result.
It stays a field, so a target path names it as any other: `WidgetService.getWidget => ...`.

### Units of measure

Units are declared, may be derived, and participate in dimensional algebra.

```tdl
unit kg
unit m
unit s
unit N = kg*m/s^2
```

A unit is applied as a type argument.

```tdl
type Weight {
  net: decimal<kg>
  force: decimal<N>
}
```

An exponent applies to a name or to a parenthesized expression, so `(kg*m)^2` is `kg^2*m^2`.
Unit expressions are normalized to base dimensions before comparison, so `decimal<N>` and `decimal<kg*m/s^2>` are the same type.
`decimal<kg>`, `decimal<m>`, and `decimal` are three different types.

Units may be applied to any type, since with a replaceable prelude the compiler cannot know which types are numeric.

`<...>` is one syntactic form for both type arguments and unit arguments.
The parser does not distinguish them; the resolver does, against the declaration being applied.

## Relationships

A field whose type is an entity is a reference.
Cardinality comes from the collection form.

`owned` marks composition: the referenced value is part of this one rather than an independent participant.

```tdl
type Order: Entity {
  items: [LineItem] owned   // composition
  customer: User            // reference
  coupon: Coupon?           // optional reference
}
```

Relationships are one-directional as written.
There is no inverse declaration; a backend that needs the reverse direction infers it from the model.

## Constraints

A constraint block may follow a type declaration or a field, introduced by `where`.

```tdl
type Email: string where { length(3..254) }

type User: Entity {
  age: int where { min(0) }
}
```

The prefix keeps `{` unambiguous: without it, `email: {string} { length 3..254 }` would open a set type and a constraint block with the same token in the same position.

The compiler checks that constraints are well formed and that any names they mention resolve.
It does not check that they are satisfiable, consistent, or meaningful for the type they are attached to.

A constraint's arguments are parenthesized, and a constraint taking none omits the parentheses.
The set of constraint names is open, so the parser cannot know how many arguments `min` takes, and `min 0 max 100` would be ambiguous.

| Constraint | Form |
| --- | --- |
| `min` | `min(1)` |
| `max` | `max(100)` |
| `length` | `length(3..254)`, `length(1..)`, `length(16)` |
| `matches` | `matches(/^[a-z]+$/)` |
| `oneOf` | `oneOf("a", "b")` |
| `unique` | `unique` |

The compiler checks the arity and argument kinds of the standard names above and passes every other name through to backends untouched.

Constraints accumulate down a chain of newtypes.

```tdl
type Email: string where { length(3..254) }
type WorkEmail: Email where { matches(/@acme\.com$/) }
```

`WorkEmail` carries both constraints.
A newtype narrows its parent and never replaces it, so a value satisfying `WorkEmail` always satisfies `Email`.
The compiler hands the accumulated set to backends without checking that it is satisfiable.

## Defaults

A field may carry a default value.

```tdl
type Order: Entity {
  status: OrderStatus = Pending
  tags: {string} = []
}
```

A default is part of the model rather than a backend setting, because it states what the field means when nothing says otherwise.

A default is a literal or a name.
A name denotes an enum variant, and may be qualified when the reference is ambiguous to a reader.
There are no expressions, so `now` and `uuid()` are backend directives, not defaults.

## Deprecation

`deprecated` marks a declaration, field, or variant, optionally with a reason.

```tdl
deprecated("use billingEmail")
type LegacyContact: Entity { ... }

type User: Entity {
  deprecated email: Email
  billingEmail: Email
}
```

Deprecation is in the language rather than a target, so `tdl check` can report uses of deprecated names and every backend can carry the marker into generated code.

Marking something deprecated changes nothing else; it remains part of the model until it is removed.

## Targets

A `target` block holds what only one backend needs: how that target spells, lays out, numbers, or places the model.
A fact true of the domain, such as a default, a constraint, or a deprecation, belongs in the model even though backends read it, and the model never names a target.
A fact several targets share only because they follow the same encoding or API style, such as the JSON wire convention's discriminant, belongs to a convention, written once for every target that follows it; conventions are not designed yet, so today each target block repeats it.
The JSON wire convention writes an empty list as `[]`, an empty map as `{}`, and empty `bytes` as `""`, at every depth, never `null`.
It writes a `duration` as an ISO 8601 duration string with no year or month part, since those have no fixed length, counting a day as 24 hours: `PT1M30S`, `P1DT1H30M`, `PT0.5S`, or `PT0S` for none; ISO 8601 has no negative duration, so a target refuses to write one.
It writes a `date` as `YYYY-MM-DD`, and an `instant` as an RFC 3339 timestamp with an offset, such as `2026-11-13T09:30:00Z`.

```tdl
target go for billing {
  package("github.com/acme/billing")

  User {
    name("Account")
    email => tag("json:\"email_address\"")
  }

  Order.items => slice
  Order.tags  => set

  Money   => foreign("github.com/acme/money", "Money")
  decimal => foreign("github.com/shopspring/decimal", "Decimal")
}
```

A target block names a backend and the package it applies to.
Entries are either a path into the model followed by `=>` and a directive, a nested block scoping a path, or a bare directive applying to the enclosing scope.

A path names a declaration, then optionally one of its fields.
For an enum, the second segment names a variant, and a third may name one of that variant's fields, so `Payment.Card => number(4)` and `Payment.Card.last4 => number(2)` each reach one node.

A directive's arguments are parenthesized, and a directive taking none omits the parentheses.
Without the parentheses, `table snake_case` followed by another entry could not be told from `table` applied to three arguments.

A path may name a class, which applies the directive to every type satisfying it.

```tdl
target sql for billing {
  Auditable => trigger("set_updated_at")
  Entity    => table(snake_case)
}
```

When more than one entry could apply to the same thing, the most specific wins.
A directive on a field beats one on its type, which beats one on a class the type satisfies, and a subclass beats a class it requires.
Two entries at the same specificity are an error.
A directive a backend declares repeatable may appear more than once at one specificity, and every entry reaches the backend in source order.

The compiler resolves every path against the model, and a path that names nothing is an error.
Directives are opaque: the compiler checks their shape and hands them to the backend.
Two directives belong to `tdl` rather than a backend, and every target accepts them in its block: `out` names where the output goes, and `post` names commands, declared in `tdl.toml`, that run over each generated file before it is written.

Target blocks may appear in a `.tdl` file or in a separate file.
The standard library ships a target for each supported language, and a project may replace any of them.

## Formatting

`tdl fmt` produces canonical output and is idempotent: formatting canonical output changes nothing.

The formatter owns layout, except that a blank line at the top level between two comment groups, or between a comment and the declaration after it, survives.
A block stays on one line when the whole line holding it fits within 80 columns and expands to one member per line when it does not.
The decision depends only on content, never on how the input was written.

# Salesforce

The `salesforce` backend writes Salesforce DX source: a custom object per entity, and Apex for values and enums.
[salesforce-backend.md](../architecture/salesforce-backend.md) is its design.

## Features

What the backend does with each feature of the language today, measured by `make features` against `testdata/features`.
Yes generates it, Warns loses part of it under the loss codes named, which `tdl.toml` can allow, and No skips it or refuses the model.
Import generates the feature and reads it back, and counts only what reading back loses, so a loss Generate already shows is not counted again.

<!-- tdl:features salesforce -->

| Feature | Generate | Import | Target spelling | Notes |
| --- | --- | --- | --- | --- |
| Entity, value, and mixin | Yes | Warns (`lossy.struct-kind`) | a `CustomObject`, or an Apex class | An entity is a custom object; a value and a mixin are Apex classes. |
| Mixin `include` | Yes | Warns (`lossy.include`) | the mixin's fields, copied in | |
| Fieldless enum | Yes | No | an Apex `enum`, and a restricted `Picklist` on an object | |
| Fielded enum | Yes | No | an Apex class with a `Kind` enum and an inner class per variant | |
| Newtype | Warns (`lossy.newtype`) | Yes | expanded to its base | |
| Alias | Yes | Warns (`lossy.alias`) | expanded to its base | |
| Optional and nullable | Yes | Warns (`lossy.optional`) | a field that is not required | Every Apex variable may be null, so in Apex an optional type is the type it wraps; an `invocable` class's member is `required` unless optional. |
| List, set, and map | Yes | No | Apex `List<T>`, `Set<T>`, and `Map<K, V>` | On an object only a set of a fieldless enum has a column, a `MultiselectPicklist`. |
| `min` | Warns (`lossy.constraint`) | Yes | | Validation is not generated yet. |
| `max` | Warns (`lossy.constraint`) | Yes | | Validation is not generated yet. |
| `length` | Warns (`lossy.constraint`) | Yes | | Validation is not generated yet; a `length` directive sets a `Text` field's length. |
| `matches` | Warns (`lossy.constraint`) | Yes | | Validation is not generated yet. |
| `oneOf` | Warns (`lossy.constraint`) | Yes | | Validation is not generated yet. |
| `unique` | Warns (`lossy.constraint`) | Yes | | Validation is not generated yet. |
| `owned` | Warns (`lossy.owned`) | Yes | | The child's one required reference to its owner is a `MasterDetail`; with none, it warns. |
| Field default | Warns (`lossy.default`) | Yes | | An object writes a `Checkbox`, number, or `Text` field's default and a picklist's default value; an Apex member has no initializer, so its default warns. |
| `key` directive | Yes | No | a unique external ID | One `Text` or `Number` field; a key of several fields warns. |
| `name` directive | Yes | No | the API name, or the Apex name | |
| `number` directive | No | No | | The backend declares no `number` directive, since an org has no field numbers. |
| Doc comment | Yes | No | `description`, or ApexDoc | |
| Type parameters | No | No | | Type parameters are not generated yet, so a parameterized declaration and every one applying it are skipped. |
| Class | Warns (`lossy.class`) | Yes | | A class is not generated yet, so it is skipped with a warning and a conforming type is written without it. |
| Unit | Warns (`lossy.unit`) | Yes | | A unit is not generated yet, so it is skipped with a warning and a quantity is written as its primitive. |
| Function type | Warns (`lossy.unsupported`) | No | | |
| Import and extern | No | No | | An extern is not generated yet, so a declaration naming one is skipped. |

<!-- /tdl:features -->

## Field types

A `string` field is `Text` and a number field is a `Number` with 18 digits, unless a directive says otherwise:

```tdl
target salesforce for shop {
  Customer.email => fieldType("Email")
  Order.total => fieldType("Currency")
  Order.total => precision(10)
  Order.total => scale(2)
}
```

`fieldType` takes `Email`, `Phone`, `Url`, `TextArea`, `LongTextArea`, `Html`, or `EncryptedText` on a `string`, and `Currency` or `Percent` on a `decimal`.
Import reads each of these back with the directives that regenerate it.
[Objects](../architecture/salesforce-backend.md#objects) has the details.

## Names and master-detail

An object is named by an auto number unless a directive says otherwise, and a reference is a `Lookup` unless it is marked `master`:

```tdl
target salesforce for shop {
  Product => nameField(title)
  Order => autoNumber("ORD-{000000}")
  LineItem.order => master
}
```

`nameField` names a required `string` field, which becomes the object's `Text` name field; `master` marks a required reference, which becomes a `MasterDetail`.
[Objects](../architecture/salesforce-backend.md#objects) has the details.

## Standard objects

A `standard` directive maps an entity to an object the org already declares, so its fields become custom fields on that object and no object file is written:

```tdl
target salesforce for shop {
  Customer => standard("Account")
  Customer.name => standard("Name")
}
```

On a field, `standard` names a field the object already has, which is not written.
A lookup to `Customer` names `Account`.
Import reads a standard object's folder of custom fields back as an entity marked `standard`, named for the object.
[Standard objects](../architecture/salesforce-backend.md#standard-objects) has the details.

## Invocable actions

An `invocable` directive on a value or a mixin writes its class as the input or output of an invocable action, so Flow can pass it:

```tdl
target salesforce for shop {
  OrderRequest => invocable
}
```

Every member carries `@InvocableVariable`, with a label from the field's name and its doc comment as the description, and is `required` unless the field is optional.
A field Flow cannot pass is left out with a warning.
Import reads such a class back as the same value, marked `invocable`.
[Invocable actions](../architecture/salesforce-backend.md#invocable-actions) has the details.

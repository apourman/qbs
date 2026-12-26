# Worked examples

One package, `orders-app/`, with one feature, `orders/`, written once per
language: the same files, roles and names, each in its language's idiom,
with that language's guard and conventions check. Open the example for your
package's language and give every package its shape. Godot's package is
`orders-game/`, and its page names its other renames.

| Language | Example | Guard | Conventions check |
| --- | --- | --- | --- |
| TypeScript (Node, Angular) | [typescript.md](typescript.md) | dependency-cruiser | a `node:test` test |
| Python | [python.md](python.md) | import-linter | a pytest test |
| Go | [go.md](go.md) | go-arch-lint | a Go test |
| Rust | [rust.md](rust.md) | a test of each module's `crate::` paths | the same test file |
| C#, .NET | [csharp.md](csharp.md) | NetArchTest | an xUnit test |
| Java | [java.md](java.md) | ArchUnit | ArchUnit and a JUnit test |
| Kotlin (JVM, Android) | [kotlin.md](kotlin.md) | Konsist | Konsist |
| Godot (GDScript) | [godot.md](godot.md) | a test of the classes and `res://` paths each file names | the same test file |

## What every example shows

- **`domain/`**: the `Order` entity and its rule, `refusal`, which a caller
  reaches through the entity (`Order.refusal(total)`); `OrderStore`, the
  repository interface; and `Receipts`, the interface for sending receipts.
  Every type in the interfaces' signatures lives here too, so `data/` never
  needs `usecases/`.
- **`usecases/`**: `PlaceOrderUseCase`, the order of steps around the rule,
  tested over fakes; and `GetOrderUseCase`, a pass-through that stays
  a use case of its own, since presentation never reaches `data/`. Each is
  one class (a struct in Go and Rust) named for what the user does plus
  `UseCase`, which takes its interfaces in its constructor and has one
  public method, `execute` in its language's spelling, from the interface
  beside it (in Go, the caller's). A refusal is part of the result; only
  unexpected failures throw.
- **`data/`**: `SqlOrderStore` and `MailReceipts`, each implementing a
  domain interface and keeping its own shapes (database row, mail body) in its
  file.
- **`presentation/`**: `OrdersRoutes`, the way in, a class that calls each
  use case through its interface, in a field named for it (`placeOrder`),
  and shapes its own request and
  response, so a request body is never a use case's input and an `Order` is
  never the response.
- **The tests**: in one test directory, at the same path as their code.
- **The composition root**: the one place that builds `data/` and hands it
  to each use case's constructor.
- **The guard**: one rule per row of the layer table in
  [SKILL.md](../SKILL.md), plus the two rules between features, `shared/`
  included.
- **The conventions check**: a test that fails when a file in `usecases/` is
  not one class named for the use case plus `UseCase`, implementing its
  interface, whose one public method is `execute`, or when the package's own code imports a function by name.
- **The structure block**: the ADR's lines for the files the toolchain puts
  outside the layers.

A guard and a conventions check are complete when one planted break per
rule fails them and the real code passes. Each example was built and checked
that way; check a changed example the same way.

## Another language

Keep each file's role, the use cases' shape, and the rules of the guard and
the conventions check, and spell them in the language's idiom, starting from
the closest example. Where the toolchain sets another feature root or entry
point, follow the per-language tables in [SKILL.md](../SKILL.md). Where they
name no guard tool, write the guard as a test that reads each file's
imports, or the scripts and paths it calls, and rejects the same pairs, as
the Rust example does. The conventions check is such a test in every
language: it reads each `usecases/` file's name, its class and its public
methods, and each file's imports of the package's own code.

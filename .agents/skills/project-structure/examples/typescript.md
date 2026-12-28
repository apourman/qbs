# Example: one feature, end to end, in TypeScript

One package, `orders-app/`, on Node. Its feature root is the package
directory, and it has one feature, `orders/`. The composition root is
`main.ts`. The guard is dependency-cruiser. Every example in
[the index](README.md) has these files, roles and names; this one spells
them in TypeScript.

**Angular.** The feature root is the package directory, set as `sourceRoot`
in `angular.json`, and the composition root is `main.ts` with
`app.config.ts`; the files below stay the same.

```text
orders-app/
  package.json
  main.ts                            composition root
  .dependency-cruiser.cjs            the layer guard
  orders/
    domain/order.ts                  entity and its rule
    domain/order-store.ts            repository interface
    domain/receipts.ts               interface for sending receipts
    usecases/place-order.ts          PlaceOrderUseCase: steps around a rule
    usecases/get-order.ts            GetOrderUseCase: a pass-through
    data/sql-order-store.ts          implements OrderStore
    data/mail-receipts.ts            implements Receipts
    presentation/orders-routes.ts    a way in
  tests/
    conventions.test.ts              the use-case shape and qualified-call check
    orders/usecases/
      place-order.test.ts            PlaceOrderUseCase's test, over fakes
```

## domain/

The entity, its rules, and the interfaces the use cases need. Every type in
the interfaces' signatures lives here too, so `data/` never needs
`usecases/`. A rule hangs off its entity, so a caller names it,
`Order.refusal(total)`, instead of importing a bare function.

```ts
// orders/domain/order.ts
export type Order = {
  readonly id: string;
  readonly email: string;
  readonly totalCents: number;
  readonly placedAt: Date;
};

/** Why an order can't be placed. */
export type Refusal = "no-total" | "over-limit";

const LIMIT_CENTS = 500_000;

/** The order's rules, called as Order.refusal(…). */
export const Order = {
  /** Why an order with this total can't be placed; undefined when it can. */
  refusal(totalCents: number): Refusal | undefined {
    if (totalCents <= 0) return "no-total";
    if (totalCents > LIMIT_CENTS) return "over-limit";
    return undefined;
  },
};
```

```ts
// orders/domain/order-store.ts
import type { Order } from "./order";

// The use cases' only way to stored orders. data/ implements it, even with
// one implementation: the structure requires this interface.
export interface OrderStore {
  get(id: string): Promise<Order | undefined>;
  save(order: Order): Promise<void>;
}
```

```ts
// orders/domain/receipts.ts
import type { Order } from "./order";

/** How a customer hears their order was placed. */
export interface Receipts {
  send(order: Order): Promise<void>;
}
```

## usecases/

One use case per file, named for what the user does. Each is a class named
for it plus `UseCase` (`place-order.ts` holds `PlaceOrderUseCase`) that
gets every interface it uses in its constructor and has one public method,
`execute`, which takes one value, or an input type declared beside it, and
returns its result. Beside the class sits its interface, named for the use
case without the suffix (`PlaceOrder`), which every caller holds; only the
composition root names the class. A refusal is part of `PlaceOrderUseCase`'s result, since the
caller must handle it; only failures nobody expects throw. The rule stays in
`domain/`; the use case is the order of steps.

```ts
// orders/usecases/place-order.ts
import { Order, type Refusal } from "../domain/order";
import type { OrderStore } from "../domain/order-store";
import type { Receipts } from "../domain/receipts";

export type PlaceOrderInput = { email: string; totalCents: number };

export type PlaceOrderResult =
  | { kind: "placed"; order: Order }
  | { kind: "refused"; reason: Refusal };

/** What callers hold: the composition root alone names PlaceOrderUseCase. */
export interface PlaceOrder {
  execute(input: PlaceOrderInput): Promise<PlaceOrderResult>;
}

/** A customer places an order: checked against the order's rule, kept, and a receipt sent. */
export class PlaceOrderUseCase implements PlaceOrder {
  constructor(
    private readonly orders: OrderStore,
    private readonly receipts: Receipts,
  ) {}

  async execute(input: PlaceOrderInput): Promise<PlaceOrderResult> {
    const reason = Order.refusal(input.totalCents);
    if (reason) return { kind: "refused", reason };
    const order: Order = {
      id: crypto.randomUUID(),
      email: input.email,
      totalCents: input.totalCents,
      placedAt: new Date(),
    };
    await this.orders.save(order);
    await this.receipts.send(order);
    return { kind: "placed", order };
  }
}
```

`GetOrderUseCase` only passes the call on, and it stays a use case of its own:
presentation comes here, never to `data/`.

```ts
// orders/usecases/get-order.ts
import type { Order } from "../domain/order";
import type { OrderStore } from "../domain/order-store";

export interface GetOrder {
  execute(id: string): Promise<Order | undefined>;
}

/** Someone looks up an order. A pass-through, and it stays: presentation never reaches data/. */
export class GetOrderUseCase implements GetOrder {
  constructor(private readonly orders: OrderStore) {}

  execute(id: string): Promise<Order | undefined> {
    return this.orders.get(id);
  }
}
```

A use case with a rule gets a test over fakes of its interfaces, in `tests/`
at the same path as the use case.

```ts
// tests/orders/usecases/place-order.test.ts
import { test } from "node:test";
import assert from "node:assert/strict";
import type { Order } from "../../../orders/domain/order";
import { PlaceOrderUseCase } from "../../../orders/usecases/place-order";

test("an order over the limit is refused, kept nowhere, and sends no receipt", async () => {
  const saved: Order[] = [];
  const sent: Order[] = [];
  const placeOrder = new PlaceOrderUseCase(
    { get: async () => undefined, save: async (order) => { saved.push(order); } },
    { send: async (order) => { sent.push(order); } },
  );

  const result = await placeOrder.execute({ email: "ana@example.com", totalCents: 600_000 });

  assert.deepEqual(result, { kind: "refused", reason: "over-limit" });
  assert.deepEqual([saved, sent], [[], []]);
});
```

## data/

The only layer that touches the database and the mail API. Each class
implements a domain interface and translates its own shapes, so an
`OrderRow` or a `MailBody` never leaves its file.

```ts
// orders/data/sql-order-store.ts
import type { Pool } from "pg";
import type { Order } from "../domain/order";
import type { OrderStore } from "../domain/order-store";

// The database's shape stays here; the rest of the app sees only Order.
type OrderRow = { order_id: string; email: string; total_cents: number; placed_at: Date };

export class SqlOrderStore implements OrderStore {
  constructor(private readonly pool: Pool) {}

  async get(id: string): Promise<Order | undefined> {
    const { rows } = await this.pool.query<OrderRow>(
      "select order_id, email, total_cents, placed_at from orders where order_id = $1",
      [id],
    );
    const row = rows[0];
    return row && { id: row.order_id, email: row.email, totalCents: row.total_cents, placedAt: row.placed_at };
  }

  async save(order: Order): Promise<void> {
    await this.pool.query(
      "insert into orders (order_id, email, total_cents, placed_at) values ($1, $2, $3, $4)",
      [order.id, order.email, order.totalCents, order.placedAt],
    );
  }
}
```

```ts
// orders/data/mail-receipts.ts
import type { Order } from "../domain/order";
import type { Receipts } from "../domain/receipts";

// The mail API's body stays here.
type MailBody = { to: string; subject: string; text: string };

export class MailReceipts implements Receipts {
  constructor(private readonly url: string) {}

  async send(order: Order): Promise<void> {
    const body: MailBody = {
      to: order.email,
      subject: `Order ${order.id}`,
      text: `Total: ${(order.totalCents / 100).toFixed(2)}`,
    };
    const response = await fetch(this.url, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(body),
    });
    if (!response.ok) throw new Error(`mail API answered ${response.status}`);
  }
}
```

## presentation/

A way in: a route, a page, a CLI command or a job. It calls each use case
through a field named for the use case (`placeOrder`) and shapes its own
response, so a request body is never a use case's input and an `Order` is
never the response. The routes are a class too: as a function, `main.ts` would
import it by name.

```ts
// orders/presentation/orders-routes.ts
import type { Order } from "../domain/order";
import type { GetOrder } from "../usecases/get-order";
import type { PlaceOrder } from "../usecases/place-order";

type Reply = { status: number; body: unknown };

// The API's shapes stay here.
type PlaceOrderBody = { email?: unknown; total?: unknown };
type OrderView = { id: string; email: string; total: string; placedAt: string };

const view = (order: Order): OrderView => ({
  id: order.id,
  email: order.email,
  total: (order.totalCents / 100).toFixed(2),
  placedAt: order.placedAt.toISOString(),
});

export class OrdersRoutes {
  constructor(
    private readonly placeOrder: PlaceOrder,
    private readonly getOrder: GetOrder,
  ) {}

  async place(body: PlaceOrderBody): Promise<Reply> {
    if (typeof body.email !== "string" || typeof body.total !== "string" || !/^\d+(\.\d{1,2})?$/.test(body.total)) {
      return { status: 400, body: { error: "email and total (like 12.50) are required" } };
    }
    const result = await this.placeOrder.execute({ email: body.email, totalCents: Math.round(Number(body.total) * 100) });
    return result.kind === "placed"
      ? { status: 201, body: view(result.order) }
      : { status: 422, body: { error: result.reason } };
  }

  async get(id: string): Promise<Reply> {
    const order = await this.getOrder.execute(id);
    return order ? { status: 200, body: view(order) } : { status: 404, body: { error: "no such order" } };
  }
}
```

## The composition root

The only file that builds `data/` and hands it to each use case's
constructor.

```ts
// main.ts
import { Pool } from "pg";
import { MailReceipts } from "./orders/data/mail-receipts";
import { SqlOrderStore } from "./orders/data/sql-order-store";
import { OrdersRoutes } from "./orders/presentation/orders-routes";
import { GetOrderUseCase } from "./orders/usecases/get-order";
import { PlaceOrderUseCase } from "./orders/usecases/place-order";

// The composition root: the one place that knows every layer.
const mailUrl = process.env.MAIL_URL;
if (!mailUrl) throw new Error("MAIL_URL is not set");

const orders = new SqlOrderStore(new Pool());
const receipts = new MailReceipts(mailUrl);

export const routes = new OrdersRoutes(new PlaceOrderUseCase(orders, receipts), new GetOrderUseCase(orders));
```

## The guard

One rule per row of the table in [SKILL.md](../SKILL.md), plus the two rules
between features; a test may import the layer it tests. `tsPreCompilationDeps` counts type-only imports, so
`import type` from `data/` fails too. Run it from the package directory, in
the test command: `depcruise --config .dependency-cruiser.cjs .`. It matches
layer directories, which every layer is; the root check rejects a layer kept
as one file (`orders/domain.ts`).

```js
// .dependency-cruiser.cjs
// The layer guard. Each rule is a row of the project-structure table.
// Paths are relative to the package directory, which is the feature root.
const layer = (names) => `^[^/]+/(${names})/`;
const packages = ["npm", "npm-dev", "npm-optional", "npm-peer", "npm-no-pkg", "npm-unknown"];

module.exports = {
  forbidden: [
    { name: "domain-imports-only-domain", severity: "error",
      from: { path: layer("domain") }, to: { path: layer("usecases|data|presentation") } },
    { name: "domain-uses-only-the-standard-library", severity: "error",
      from: { path: layer("domain") }, to: { dependencyTypes: packages } },
    { name: "usecases-reach-data-through-domain", severity: "error",
      from: { path: layer("usecases") }, to: { path: layer("data|presentation") } },
    { name: "data-implements-domain", severity: "error",
      from: { path: layer("data") }, to: { path: layer("usecases|presentation") } },
    { name: "presentation-calls-usecases", severity: "error",
      from: { path: layer("presentation") }, to: { path: layer("data") } },
    { name: "only-presentation-crosses-features", severity: "error",
      from: { path: "^([^/]+)/(domain|usecases|data)/" }, to: { path: layer("domain|usecases|data|presentation"), pathNot: "^($1|shared)/" } },
    { name: "no-feature-reaches-anothers-data-or-presentation", severity: "error",
      from: { path: "^([^/]+)/", pathNot: "^tests/" }, to: { path: layer("data|presentation"), pathNot: "^($1|shared)/" } },
    { name: "shared-uses-no-feature", severity: "error",
      from: { path: "^shared/" }, to: { path: layer("domain|usecases|data|presentation"), pathNot: "^shared/" } },
  ],
  options: { doNotFollow: { path: "node_modules" }, tsPreCompilationDeps: true },
};
```

## The conventions check

dependency-cruiser checks imports, not shapes, so this test adds to it
and runs with the package's other tests. It fails when a file in `usecases/`
is not one exported class named for the file plus `UseCase` that implements
an exported interface named for the file, when that class's one public
method is not `execute`, or when the package's own code
imports a function by name instead of calling it through a qualified name.

```ts
// tests/conventions.test.ts
import { test } from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";

/** The package's own TypeScript files, tests included; the tests run from the package directory. */
const sources = () =>
  fs.readdirSync(".", { recursive: true, encoding: "utf8" })
    .filter((path) => path.endsWith(".ts") && !path.includes("node_modules"));

// place-order.ts → PlaceOrder, the interface; its class is PlaceOrderUseCase.
const useCaseName = (file: string) =>
  file.replace(/\.ts$/, "").replace(/(^|-)(\w)/g, (_, _dash, letter: string) => letter.toUpperCase());

test("each file in usecases/ is one use case: an interface named for the file, and a class implementing it named for the file plus UseCase, whose one public method is execute()", () => {
  const wrong: string[] = [];
  for (const path of sources().filter((p) => /^(?!tests\/)[^/]+\/usecases\/[^/]+\.ts$/.test(p) && !p.endsWith(".test.ts"))) {
    const text = fs.readFileSync(path, "utf8");
    const name = useCaseName(path.split("/").pop()!);
    const classes = [...text.matchAll(/^export class (\w+)(?: implements (\w+))?/gm)]
      .map((match) => (match[2] ? `${match[1]} implements ${match[2]}` : match[1]));
    const interfaces = [...text.matchAll(/^export interface (\w+)/gm)].map((match) => match[1]);
    // Members sit two spaces in; a private or protected one starts with its modifier.
    const methods = new Set([...text.matchAll(/^ {2}(?:async )?(\w+)\(/gm)]
      .map((match) => match[1])
      .filter((method) => method !== "constructor"));
    if (classes.join() !== `${name}UseCase implements ${name}` || interfaces.join() !== name || [...methods].join() !== "execute") {
      wrong.push(`${path}: expected interface ${name} and class ${name}UseCase implementing it, whose one public method is execute()`);
    }
  }
  assert.deepEqual(wrong, []);
});

test("the package's own functions are called through a qualified name, never imported by name", () => {
  const wrong: string[] = [];
  for (const path of sources()) {
    const text = fs.readFileSync(path, "utf8");
    for (const [, names] of text.matchAll(/^import\s+\{([^}]*)\}\s+from\s+"\.{1,2}\//gm)) {
      for (const name of names.split(",").map((s) => s.trim()).filter((s) => s && !s.startsWith("type "))) {
        if (!/^[A-Z]/.test(name.split(/\s+as\s+/).pop()!)) wrong.push(`${path}: imports ${name} by name`);
      }
    }
  }
  assert.deepEqual(wrong, []);
});
```

## The structure block

The files outside the layers, in the ADR's `structure` block:

```text
package orders-app/
allow orders-app/README.md package README
allow orders-app/package.json build file
allow orders-app/package-lock.json lockfile
allow orders-app/main.ts composition root
allow orders-app/tests/** the tests and the conventions check
```

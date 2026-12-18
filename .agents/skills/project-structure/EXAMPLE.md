# Example: one feature, end to end

One package, `orders-app/`, in TypeScript. Its feature root is the package
directory, and it has one feature, `orders/`. In another language, keep each
file's role and the guard's rules, and spell them in that language's idiom;
where the toolchain sets another feature root or entry point, follow the
per-language table in [SKILL.md](SKILL.md).

```text
orders-app/
  package.json
  main.ts                          composition root
  .dependency-cruiser.cjs          the layer guard
  orders/
    domain/order.ts                entity and its rule
    domain/order-store.ts          repository interface
    usecases/orders.ts             use cases, one a pass-through
    data/sql-order-store.ts        implements the interface
    presentation/orders-routes.ts  a way in
```

## domain/

The entity, its rules, and the interface the use cases need. Every type in
the interface's signatures lives here too, so `data/` never needs
`usecases/`.

```ts
// orders/domain/order.ts
export type Order = { id: string; customer: string; totalCents: number };

export function newOrder(id: string, customer: string, totalCents: number): Order {
  if (totalCents <= 0) throw new Error("an order needs a positive total");
  return { id, customer, totalCents };
}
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

## usecases/

The use cases take the interface. `get` only passes the call on, and it
stays: presentation comes here, never to `data/`.

```ts
// orders/usecases/orders.ts
import { newOrder } from "../domain/order";
import type { OrderStore } from "../domain/order-store";

export function orderUseCases(store: OrderStore) {
  return {
    async place(id: string, customer: string, totalCents: number) {
      const order = newOrder(id, customer, totalCents);
      await store.save(order);
      return order;
    },
    // A pass-through. Presentation still comes here, never to data/.
    get: (id: string) => store.get(id),
  };
}

export type OrderUseCases = ReturnType<typeof orderUseCases>;
```

## data/

The only layer that touches the database. It implements the domain
interface and translates rows, so an `OrderRow` never leaves this file.

```ts
// orders/data/sql-order-store.ts
import type { Pool } from "pg";
import type { Order } from "../domain/order";
import type { OrderStore } from "../domain/order-store";

// The database's shape stays here; the rest of the app sees only Order.
type OrderRow = { order_id: string; customer_name: string; total_cents: number };

export class SqlOrderStore implements OrderStore {
  constructor(private pool: Pool) {}

  async get(id: string): Promise<Order | undefined> {
    const { rows } = await this.pool.query<OrderRow>(
      "select order_id, customer_name, total_cents from orders where order_id = $1",
      [id],
    );
    const row = rows[0];
    return row && { id: row.order_id, customer: row.customer_name, totalCents: row.total_cents };
  }

  async save(order: Order): Promise<void> {
    await this.pool.query(
      "insert into orders (order_id, customer_name, total_cents) values ($1, $2, $3)",
      [order.id, order.customer, order.totalCents],
    );
  }
}
```

## presentation/

A way in: a route, a page, a CLI command or a job. It calls use cases and
shapes its own response, so the entity is never the response body.

```ts
// orders/presentation/orders-routes.ts
import type { OrderUseCases } from "../usecases/orders";

type Reply = { status: number; body: unknown };

// A way in. It calls use cases only, and shapes its own response body.
export function ordersRoutes(orders: OrderUseCases) {
  return {
    async getOrder(id: string): Promise<Reply> {
      const order = await orders.get(id);
      if (!order) return { status: 404, body: { error: "no such order" } };
      return { status: 200, body: { id: order.id, total: order.totalCents / 100 } };
    },
  };
}
```

## The composition root

The only file that builds `data/` and hands it to the use cases.

```ts
// main.ts
import { Pool } from "pg";
import { SqlOrderStore } from "./orders/data/sql-order-store";
import { orderUseCases } from "./orders/usecases/orders";
import { ordersRoutes } from "./orders/presentation/orders-routes";

// The composition root: the one place that knows every layer.
const orders = orderUseCases(new SqlOrderStore(new Pool()));
export const routes = ordersRoutes(orders);
```

## The guard

One rule per row of the table in [SKILL.md](SKILL.md), plus the two rules
between features. `tsPreCompilationDeps` counts type-only imports, so
`import type` from `data/` fails too. Run it from the package directory, in
the test command (`depcruise --config .dependency-cruiser.cjs main.ts orders shared`). It matches directory layers; a
feature small enough to use one file per layer (`orders/domain.ts`) needs
the same rules written against those file names.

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
    { name: "features-meet-at-usecases-and-domain", severity: "error",
      from: { path: "^([^/]+)/" }, to: { path: layer("data|presentation"), pathNot: "^($1|shared)/" } },
    { name: "shared-uses-no-feature", severity: "error",
      from: { path: "^shared/" }, to: { path: layer("domain|usecases|data|presentation"), pathNot: "^shared/" } },
  ],
  options: { doNotFollow: { path: "node_modules" }, tsPreCompilationDeps: true },
};
```

## A guard for another toolchain

Where the per-language table names no tool, write the guard as a test that
reads each file's imports, or the scripts and paths it calls, and rejects
the same pairs. It is complete when one planted import per rule fails it and the real code
passes.

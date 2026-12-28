# Example: one feature, end to end, in Python

One package, `orders-app/`, with its build file, `pyproject.toml`. Its
feature root is the import package, `orders-app/orders_app/`, and it has one
feature, `orders/`. The composition root is `__main__.py`, so
`python -m orders_app` runs it. The guard is import-linter. Every example in
[the index](README.md) has these files, roles and names; this one spells
them in Python. Every directory under `orders_app/` holds an empty
`__init__.py`, which the tree leaves out.

```text
orders-app/
  pyproject.toml
  .importlinter                       the layer guard
  orders_app/
    __main__.py                       composition root
    orders/
      domain/order.py                 entity and its rule
      domain/order_store.py           repository interface
      domain/receipts.py              interface for sending receipts
      usecases/place_order.py         PlaceOrderUseCase: steps around a rule
      usecases/get_order.py           GetOrderUseCase: a pass-through
      data/sql_order_store.py         implements OrderStore
      data/mail_receipts.py           implements Receipts
      presentation/orders_routes.py   a way in
  tests/
    test_conventions.py               the use-case shape and qualified-call check
    orders/usecases/
      test_place_order.py             PlaceOrderUseCase's test, over fakes
```

## domain/

The rule is a static method of its entity, so a caller writes
`Order.refusal(total)`. The interfaces are `Protocol`s, and `data/`
subclasses them to say what it implements.

```python
# orders_app/orders/domain/order.py
from dataclasses import dataclass
from datetime import datetime
from enum import Enum

_LIMIT_CENTS = 500_000


class Refusal(Enum):
    """Why an order can't be placed."""

    NO_TOTAL = "no-total"
    OVER_LIMIT = "over-limit"


@dataclass(frozen=True)
class Order:
    id: str
    email: str
    total_cents: int
    placed_at: datetime

    @staticmethod
    def refusal(total_cents: int) -> Refusal | None:
        """Why an order with this total can't be placed; None when it can."""
        if total_cents <= 0:
            return Refusal.NO_TOTAL
        if total_cents > _LIMIT_CENTS:
            return Refusal.OVER_LIMIT
        return None
```

```python
# orders_app/orders/domain/order_store.py
from typing import Protocol

from orders_app.orders.domain.order import Order


class OrderStore(Protocol):
    """The use cases' only way to stored orders. data/ implements it, even
    with one implementation: the structure requires this interface."""

    def get(self, id: str) -> Order | None: ...

    def save(self, order: Order) -> None: ...
```

```python
# orders_app/orders/domain/receipts.py
from typing import Protocol

from orders_app.orders.domain.order import Order


class Receipts(Protocol):
    """How a customer hears their order was placed."""

    def send(self, order: Order) -> None: ...
```

## usecases/

`execute` returns the placed `Order` or the `Refusal`, so the caller must
handle both. The input is a dataclass beside the use case, and so is its
interface, a `Protocol` named for the use case without the suffix
(`PlaceOrder`), which every caller holds; only the composition root names
the class.

```python
# orders_app/orders/usecases/place_order.py
import uuid
from dataclasses import dataclass
from datetime import datetime, timezone
from typing import Protocol

from orders_app.orders.domain.order import Order, Refusal
from orders_app.orders.domain.order_store import OrderStore
from orders_app.orders.domain.receipts import Receipts


@dataclass(frozen=True)
class PlaceOrderInput:
    email: str
    total_cents: int


class PlaceOrder(Protocol):
    def execute(self, input: PlaceOrderInput) -> Order | Refusal: ...


class PlaceOrderUseCase(PlaceOrder):
    """A customer places an order: checked against the order's rule, kept,
    and a receipt sent."""

    def __init__(self, orders: OrderStore, receipts: Receipts) -> None:
        self._orders = orders
        self._receipts = receipts

    def execute(self, input: PlaceOrderInput) -> Order | Refusal:
        reason = Order.refusal(input.total_cents)
        if reason is not None:
            return reason
        order = Order(
            id=str(uuid.uuid4()),
            email=input.email,
            total_cents=input.total_cents,
            placed_at=datetime.now(timezone.utc),
        )
        self._orders.save(order)
        self._receipts.send(order)
        return order
```

```python
# orders_app/orders/usecases/get_order.py
from typing import Protocol

from orders_app.orders.domain.order import Order
from orders_app.orders.domain.order_store import OrderStore


class GetOrder(Protocol):
    def execute(self, id: str) -> Order | None: ...


class GetOrderUseCase(GetOrder):
    """Someone looks up an order. A pass-through, and it stays: presentation
    never reaches data/."""

    def __init__(self, orders: OrderStore) -> None:
        self._orders = orders

    def execute(self, id: str) -> Order | None:
        return self._orders.get(id)
```

The test sits in `tests/` at the same path as its use case. pytest reaches
the import package through these lines, whose import mode also lets two
features have a test file of the same name:

```toml
# pyproject.toml
[tool.pytest.ini_options]
pythonpath = ["."]
addopts = ["--import-mode=importlib"]
```

```python
# tests/orders/usecases/test_place_order.py
from orders_app.orders.domain.order import Order, Refusal
from orders_app.orders.usecases.place_order import PlaceOrderInput, PlaceOrderUseCase


class FakeOrderStore:
    def __init__(self) -> None:
        self.saved: list[Order] = []

    def get(self, id: str) -> Order | None:
        return None

    def save(self, order: Order) -> None:
        self.saved.append(order)


class FakeReceipts:
    def __init__(self) -> None:
        self.sent: list[Order] = []

    def send(self, order: Order) -> None:
        self.sent.append(order)


def test_an_order_over_the_limit_is_refused_kept_nowhere_and_sends_no_receipt() -> None:
    orders, receipts = FakeOrderStore(), FakeReceipts()
    place_order = PlaceOrderUseCase(orders, receipts)

    result = place_order.execute(PlaceOrderInput(email="ana@example.com", total_cents=600_000))

    assert result == Refusal.OVER_LIMIT
    assert orders.saved == receipts.sent == []
```

## data/

```python
# orders_app/orders/data/sql_order_store.py
from datetime import datetime
from typing import NamedTuple

import psycopg

from orders_app.orders.domain.order import Order
from orders_app.orders.domain.order_store import OrderStore


class OrderRow(NamedTuple):
    """The database's shape stays here; the rest of the app sees only Order."""

    order_id: str
    email: str
    total_cents: int
    placed_at: datetime


class SqlOrderStore(OrderStore):
    def __init__(self, connection: psycopg.Connection) -> None:
        self._connection = connection

    def get(self, id: str) -> Order | None:
        found = self._connection.execute(
            "select order_id, email, total_cents, placed_at from orders where order_id = %s",
            (id,),
        ).fetchone()
        if found is None:
            return None
        row = OrderRow(*found)
        return Order(id=row.order_id, email=row.email, total_cents=row.total_cents, placed_at=row.placed_at)

    def save(self, order: Order) -> None:
        self._connection.execute(
            "insert into orders (order_id, email, total_cents, placed_at) values (%s, %s, %s, %s)",
            (order.id, order.email, order.total_cents, order.placed_at),
        )
        self._connection.commit()
```

```python
# orders_app/orders/data/mail_receipts.py
import json
import urllib.request
from typing import TypedDict

from orders_app.orders.domain.order import Order
from orders_app.orders.domain.receipts import Receipts


class MailBody(TypedDict):
    """The mail API's body stays here."""

    to: str
    subject: str
    text: str


class MailReceipts(Receipts):
    def __init__(self, url: str) -> None:
        self._url = url

    def send(self, order: Order) -> None:
        body: MailBody = {
            "to": order.email,
            "subject": f"Order {order.id}",
            "text": f"Total: {order.total_cents / 100:.2f}",
        }
        request = urllib.request.Request(
            self._url,
            data=json.dumps(body).encode(),
            headers={"content-type": "application/json"},
            method="POST",
        )
        # urlopen raises HTTPError when the mail API answers with an error.
        with urllib.request.urlopen(request):
            pass
```

## presentation/

The routes are a WSGI app, so any WSGI server runs them. A request body is
never the use case's input, and an `Order` is never the response.

```python
# orders_app/orders/presentation/orders_routes.py
import json
import re
from dataclasses import dataclass
from decimal import Decimal
from http import HTTPStatus
from typing import Any, Callable, Iterable

from orders_app.orders.domain.order import Order, Refusal
from orders_app.orders.usecases.get_order import GetOrder
from orders_app.orders.usecases.place_order import PlaceOrder, PlaceOrderInput

_TOTAL = re.compile(r"\d+(\.\d{1,2})?")


@dataclass(frozen=True)
class Reply:
    status: int
    body: Any


def _view(order: Order) -> dict[str, str]:
    """The API's shape of an order stays here."""
    return {
        "id": order.id,
        "email": order.email,
        "total": f"{order.total_cents / 100:.2f}",
        "placedAt": order.placed_at.isoformat(),
    }


class OrdersRoutes:
    def __init__(self, place_order: PlaceOrder, get_order: GetOrder) -> None:
        self._place_order = place_order
        self._get_order = get_order

    def place(self, body: Any) -> Reply:
        email, total = (body.get("email"), body.get("total")) if isinstance(body, dict) else (None, None)
        if not isinstance(email, str) or not isinstance(total, str) or not _TOTAL.fullmatch(total):
            return Reply(400, {"error": "email and total (like 12.50) are required"})
        result = self._place_order.execute(PlaceOrderInput(email=email, total_cents=int(Decimal(total) * 100)))
        if isinstance(result, Refusal):
            return Reply(422, {"error": result.value})
        return Reply(201, _view(result))

    def get(self, id: str) -> Reply:
        order = self._get_order.execute(id)
        return Reply(200, _view(order)) if order else Reply(404, {"error": "no such order"})

    def __call__(self, environ: dict[str, Any], start_response: Callable[..., Any]) -> Iterable[bytes]:
        method, path = environ["REQUEST_METHOD"], environ["PATH_INFO"]
        if method == "POST" and path == "/orders":
            raw = environ["wsgi.input"].read(int(environ.get("CONTENT_LENGTH") or 0))
            try:
                reply = self.place(json.loads(raw))
            except ValueError:
                reply = self.place(None)
        elif method == "GET" and path.startswith("/orders/"):
            reply = self.get(path.removeprefix("/orders/"))
        else:
            reply = Reply(404, {"error": "no such route"})
        start_response(f"{reply.status} {HTTPStatus(reply.status).phrase}", [("content-type", "application/json")])
        return [json.dumps(reply.body).encode()]
```

## The composition root

```python
# orders_app/__main__.py
"""The composition root: the one place that knows every layer."""
import os
from wsgiref.simple_server import make_server

import psycopg

from orders_app.orders.data.mail_receipts import MailReceipts
from orders_app.orders.data.sql_order_store import SqlOrderStore
from orders_app.orders.presentation.orders_routes import OrdersRoutes
from orders_app.orders.usecases.get_order import GetOrderUseCase
from orders_app.orders.usecases.place_order import PlaceOrderUseCase

mail_url = os.environ.get("MAIL_URL")
if not mail_url:
    raise SystemExit("MAIL_URL is not set")

orders = SqlOrderStore(psycopg.connect(os.environ.get("DATABASE_URL", "")))
receipts = MailReceipts(mail_url)
routes = OrdersRoutes(PlaceOrderUseCase(orders, receipts), GetOrderUseCase(orders))

make_server("", 8080, routes).serve_forever()
```

## The guard

One contract per row of the layer table, plus the two rules between
features. `*` stands for any feature. A forbidden contract allows imports
inside the overlap of its two sides, so `orders_app.*.presentation` reaching
`orders_app.*.presentation` rejects only another feature's. The
independence contract keeps features apart, ignoring only imports into
`shared/` and `presentation/`'s calls to another feature's `usecases/` and
`domain/`; it also fails on a chain of imports, not only a direct one.
import-linter
counts the standard library as an outside package, so the conventions check
below holds the rule that `domain/` uses only the standard library. Run it
from the package directory, in the test command: `lint-imports`.

```ini
# .importlinter
# The layer guard. Each contract is a row of the project-structure table.
[importlinter]
root_package = orders_app

[importlinter:contract:domain]
name = domain imports only domain
type = forbidden
source_modules = orders_app.*.domain
forbidden_modules =
    orders_app.*.usecases
    orders_app.*.data
    orders_app.*.presentation

[importlinter:contract:usecases]
name = usecases reach data through domain
type = forbidden
source_modules = orders_app.*.usecases
forbidden_modules =
    orders_app.*.data
    orders_app.*.presentation

[importlinter:contract:data]
name = data implements domain
type = forbidden
source_modules = orders_app.*.data
forbidden_modules =
    orders_app.*.usecases
    orders_app.*.presentation

[importlinter:contract:presentation]
name = presentation calls usecases
type = forbidden
source_modules = orders_app.*.presentation
forbidden_modules = orders_app.*.data

[importlinter:contract:features]
name = presentation meets features at usecases and domain
type = forbidden
source_modules = orders_app.*
forbidden_modules =
    orders_app.*.data
    orders_app.*.presentation
allowed_imports =
    orders_app.__main__ -> orders_app.**
    orders_app.*.data.** -> orders_app.shared.data.**
    orders_app.*.presentation.** -> orders_app.shared.presentation.**

[importlinter:contract:crossing]
name = only presentation crosses features
type = independence
modules = orders_app.*
# shared/ and a second feature may not exist yet.
unmatched_ignore_imports_alerting = none
ignored_imports =
    orders_app.__main__ -> orders_app.**
    orders_app.** -> orders_app.shared.**
    orders_app.*.presentation.** -> orders_app.*.usecases.**
    orders_app.*.presentation.** -> orders_app.*.domain.**

[importlinter:contract:shared]
name = shared uses no feature
type = forbidden
# Every module under shared/, so the contract holds before shared/ exists.
source_modules = orders_app.shared.**
forbidden_modules = orders_app.*
```

## The conventions check

It fails when a file in `usecases/` is not one `Protocol` named for the file
and one class implementing it named for the file plus `UseCase`
(dataclasses beside them, such as the input, are fine), when that
class's one public method is not `execute`, when the package's own code
imports a function, a module or `*` by name, or when `domain/` imports
anything but the standard library and itself. Run it with the package's
other tests, from the package directory: `pytest`.

```python
# tests/test_conventions.py
import ast
import pathlib
import sys

PACKAGE = "orders_app"


def sources(*roots: str) -> list[pathlib.Path]:
    """The Python files under roots."""
    return sorted(path for root in roots for path in pathlib.Path(root).rglob("*.py"))


def is_dataclass(node: ast.ClassDef) -> bool:
    return any("dataclass" in ast.unparse(decorator) for decorator in node.decorator_list)


def test_each_file_in_usecases_is_one_use_case_whose_one_public_method_is_execute() -> None:
    wrong = []
    for path in sources(PACKAGE):
        if path.parent.name != "usecases" or path.name.startswith(("test_", "__")):
            continue
        name = "".join(word.title() for word in path.stem.split("_"))  # place_order → PlaceOrder
        tree = ast.parse(path.read_text())
        classes = [node for node in tree.body if isinstance(node, ast.ClassDef) and not is_dataclass(node)]
        shapes = [(c.name, [ast.unparse(base) for base in c.bases]) for c in classes]
        methods = [
            node.name
            for node in (classes[-1].body if classes else [])
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and not node.name.startswith("_")
        ]
        if shapes != [(name, ["Protocol"]), (name + "UseCase", [name])] or methods != ["execute"]:
            wrong.append(f"{path}: expected Protocol {name}, then class {name}UseCase({name}) whose one public method is execute()")
    assert wrong == []


def test_the_package_s_own_functions_are_called_through_a_qualified_name_never_imported_by_name() -> None:
    wrong = []
    for path in sources(PACKAGE, "tests"):
        for node in ast.walk(ast.parse(path.read_text())):
            own = isinstance(node, ast.ImportFrom) and (node.level > 0 or (node.module or "").startswith(PACKAGE))
            for alias in node.names if own else []:
                if not alias.name[0].isupper():
                    wrong.append(f"{path}: imports {alias.name} by name")
    assert wrong == []


def test_domain_uses_only_the_standard_library() -> None:
    wrong = []
    for path in sources(PACKAGE):
        if "domain" not in path.parts:
            continue
        for node in ast.walk(ast.parse(path.read_text())):
            if isinstance(node, ast.Import):
                names = [alias.name for alias in node.names]
            elif isinstance(node, ast.ImportFrom) and node.level == 0:
                names = [node.module or ""]
            else:
                continue
            for name in names:
                top = name.split(".")[0]
                if top != PACKAGE and top not in sys.stdlib_module_names:
                    wrong.append(f"{path}: imports {name}")
    assert wrong == []
```

## The structure block

The files outside the layers, in the ADR's `structure` block:

```text
package orders-app/ orders-app/orders_app/
allow orders-app/README.md package README
allow orders-app/pyproject.toml build file
allow orders-app/uv.lock lockfile
allow orders-app/poetry.lock lockfile, with Poetry
allow orders-app/tests/** the tests and the conventions check
allow orders-app/orders_app/__main__.py composition root
allow orders-app/orders_app/__init__.py import package
allow orders-app/orders_app/*/__init__.py feature packages
```

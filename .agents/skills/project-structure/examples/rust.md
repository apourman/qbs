# Example: one feature, end to end, in Rust

One package, `orders-app/`, a binary crate. Its feature root is `src/`, and
it has one feature, `orders/`. Each layer is a directory whose module file is
`<layer>/mod.rs`, and the feature's own `mod.rs` lists its four layers. The
composition root is `src/main.rs`. The guard is a test that reads each
module's `crate::` paths, beside the conventions check in the same file.
Every example in [the index](README.md) has these files, roles and names;
this one spells them in Rust.

```text
orders-app/
  Cargo.toml
  src/
    main.rs                           composition root
    orders/
      mod.rs                          the feature's module: its four layers
      domain/mod.rs                   the layer's module: its files
      domain/order.rs                 entity and its rule
      domain/order_store.rs           repository interface
      domain/receipts.rs              interface for sending receipts
      usecases/mod.rs
      usecases/place_order.rs         PlaceOrderUseCase: steps around a rule
      usecases/get_order.rs           GetOrderUseCase: a pass-through
      data/mod.rs
      data/sql_order_store.rs         implements OrderStore
      data/mail_receipts.rs           implements Receipts
      presentation/mod.rs
      presentation/orders_routes.rs   a way in
  tests/
    structure.rs                      the layer guard and the conventions check
    orders/usecases/place_order.rs    PlaceOrderUseCase's test, over fakes
```

## The module files

The feature's `mod.rs` lists its layers, and each layer's `mod.rs` lists its
files, as `domain/mod.rs` does here.

```rust
// src/orders/mod.rs
pub mod data;
pub mod domain;
pub mod presentation;
pub mod usecases;
```

```rust
// src/orders/domain/mod.rs
pub mod order;
pub mod order_store;
pub mod receipts;
```

## domain/

The rule is an associated function of its entity, so a caller writes
`Order::refusal(total)`. Types are imported by name and nothing else.

```rust
// src/orders/domain/order.rs
use std::time::SystemTime;

#[derive(Clone, Debug, PartialEq)]
pub struct Order {
    pub id: String,
    pub email: String,
    pub total_cents: i64,
    pub placed_at: SystemTime,
}

/// Why an order can't be placed.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Refusal {
    NoTotal,
    OverLimit,
}

const LIMIT_CENTS: i64 = 500_000;

impl Order {
    /// Why an order with this total can't be placed; None when it can.
    pub fn refusal(total_cents: i64) -> Option<Refusal> {
        if total_cents <= 0 {
            Some(Refusal::NoTotal)
        } else if total_cents > LIMIT_CENTS {
            Some(Refusal::OverLimit)
        } else {
            None
        }
    }
}
```

```rust
// src/orders/domain/order_store.rs
use std::error::Error;

use crate::orders::domain::order::Order;

/// The use cases' only way to stored orders. data/ implements it, even with
/// one implementation: the structure requires this trait.
pub trait OrderStore {
    fn get(&self, id: &str) -> Result<Option<Order>, Box<dyn Error>>;
    fn save(&self, order: &Order) -> Result<(), Box<dyn Error>>;
}
```

```rust
// src/orders/domain/receipts.rs
use std::error::Error;

use crate::orders::domain::order::Order;

/// How a customer hears their order was placed.
pub trait Receipts {
    fn send(&self, order: &Order) -> Result<(), Box<dyn Error>>;
}
```

## usecases/

A use case is a struct made by `new`, with one public method, `execute`,
which implements the trait beside it, named for the use case without the
suffix (`PlaceOrder`). Every caller holds the trait, and only the
composition root names the struct. Its
result is an enum, so the caller must handle a refusal; an `Err` is a
failure nobody expects. The test sits in `tests/` at the
same path as the use case, whose file mounts it as its `#[cfg(test)]` module.
A binary crate has no public API for a test crate to call, and Cargo builds
only the files directly in `tests/` as test crates, so the mount is what runs
it.

```rust
// src/orders/usecases/place_order.rs
use std::error::Error;
use std::rc::Rc;
use std::time::SystemTime;

use crate::orders::domain::order::{Order, Refusal};
use crate::orders::domain::order_store::OrderStore;
use crate::orders::domain::receipts::Receipts;

pub struct PlaceOrderInput {
    pub email: String,
    pub total_cents: i64,
}

#[derive(Debug, PartialEq)]
pub enum PlaceOrderResult {
    Placed(Order),
    Refused(Refusal),
}

pub trait PlaceOrder {
    fn execute(&self, input: PlaceOrderInput) -> Result<PlaceOrderResult, Box<dyn Error>>;
}

/// A customer places an order: checked against the order's rule, kept, and a receipt sent.
pub struct PlaceOrderUseCase {
    orders: Rc<dyn OrderStore>,
    receipts: Rc<dyn Receipts>,
}

impl PlaceOrderUseCase {
    pub fn new(orders: Rc<dyn OrderStore>, receipts: Rc<dyn Receipts>) -> Self {
        Self { orders, receipts }
    }
}

impl PlaceOrder for PlaceOrderUseCase {
    fn execute(&self, input: PlaceOrderInput) -> Result<PlaceOrderResult, Box<dyn Error>> {
        if let Some(reason) = Order::refusal(input.total_cents) {
            return Ok(PlaceOrderResult::Refused(reason));
        }
        let order = Order {
            id: uuid::Uuid::new_v4().to_string(),
            email: input.email,
            total_cents: input.total_cents,
            placed_at: SystemTime::now(),
        };
        self.orders.save(&order)?;
        self.receipts.send(&order)?;
        Ok(PlaceOrderResult::Placed(order))
    }
}

#[cfg(test)]
#[path = "../../../tests/orders/usecases/place_order.rs"]
mod tests;
```

```rust
// tests/orders/usecases/place_order.rs
use std::cell::RefCell;
use std::error::Error;
use std::rc::Rc;

use super::{PlaceOrder, PlaceOrderInput, PlaceOrderResult, PlaceOrderUseCase};
use crate::orders::domain::order::{Order, Refusal};
use crate::orders::domain::order_store::OrderStore;
use crate::orders::domain::receipts::Receipts;

#[derive(Default)]
struct FakeOrderStore {
    saved: RefCell<Vec<Order>>,
}

impl OrderStore for FakeOrderStore {
    fn get(&self, _id: &str) -> Result<Option<Order>, Box<dyn Error>> {
        Ok(None)
    }

    fn save(&self, order: &Order) -> Result<(), Box<dyn Error>> {
        self.saved.borrow_mut().push(order.clone());
        Ok(())
    }
}

#[derive(Default)]
struct FakeReceipts {
    sent: RefCell<Vec<Order>>,
}

impl Receipts for FakeReceipts {
    fn send(&self, order: &Order) -> Result<(), Box<dyn Error>> {
        self.sent.borrow_mut().push(order.clone());
        Ok(())
    }
}

#[test]
fn an_order_over_the_limit_is_refused_kept_nowhere_and_sends_no_receipt() {
    let (orders, receipts) = (
        Rc::new(FakeOrderStore::default()),
        Rc::new(FakeReceipts::default()),
    );
    let place_order = PlaceOrderUseCase::new(orders.clone(), receipts.clone());

    let result = place_order.execute(PlaceOrderInput {
        email: "ana@example.com".into(),
        total_cents: 600_000,
    });

    assert_eq!(
        result.unwrap(),
        PlaceOrderResult::Refused(Refusal::OverLimit)
    );
    assert!(orders.saved.borrow().is_empty() && receipts.sent.borrow().is_empty());
}
```

```rust
// src/orders/usecases/get_order.rs
use std::error::Error;
use std::rc::Rc;

use crate::orders::domain::order::Order;
use crate::orders::domain::order_store::OrderStore;

pub trait GetOrder {
    fn execute(&self, id: &str) -> Result<Option<Order>, Box<dyn Error>>;
}

/// Someone looks up an order. A pass-through, and it stays: presentation never reaches data/.
pub struct GetOrderUseCase {
    orders: Rc<dyn OrderStore>,
}

impl GetOrderUseCase {
    pub fn new(orders: Rc<dyn OrderStore>) -> Self {
        Self { orders }
    }
}

impl GetOrder for GetOrderUseCase {
    fn execute(&self, id: &str) -> Result<Option<Order>, Box<dyn Error>> {
        self.orders.get(id)
    }
}
```

## data/

```rust
// src/orders/data/sql_order_store.rs
use std::cell::RefCell;
use std::error::Error;

use postgres::{Client, Row};

use crate::orders::domain::order::Order;
use crate::orders::domain::order_store::OrderStore;

pub struct SqlOrderStore {
    client: RefCell<Client>,
}

impl SqlOrderStore {
    pub fn new(client: Client) -> Self {
        Self {
            client: RefCell::new(client),
        }
    }
}

/// The database's row stays here; the rest of the app sees only Order.
fn from_row(row: &Row) -> Order {
    Order {
        id: row.get("order_id"),
        email: row.get("email"),
        total_cents: row.get("total_cents"),
        placed_at: row.get("placed_at"),
    }
}

impl OrderStore for SqlOrderStore {
    fn get(&self, id: &str) -> Result<Option<Order>, Box<dyn Error>> {
        let row = self.client.borrow_mut().query_opt(
            "select order_id, email, total_cents, placed_at from orders where order_id = $1",
            &[&id],
        )?;
        Ok(row.as_ref().map(from_row))
    }

    fn save(&self, order: &Order) -> Result<(), Box<dyn Error>> {
        self.client.borrow_mut().execute(
            "insert into orders (order_id, email, total_cents, placed_at) values ($1, $2, $3, $4)",
            &[
                &order.id,
                &order.email,
                &order.total_cents,
                &order.placed_at,
            ],
        )?;
        Ok(())
    }
}
```

```rust
// src/orders/data/mail_receipts.rs
use std::error::Error;

use crate::orders::domain::order::Order;
use crate::orders::domain::receipts::Receipts;

pub struct MailReceipts {
    url: String,
}

impl MailReceipts {
    pub fn new(url: String) -> Self {
        Self { url }
    }
}

impl Receipts for MailReceipts {
    fn send(&self, order: &Order) -> Result<(), Box<dyn Error>> {
        // The mail API's body stays here.
        let body = serde_json::json!({
            "to": order.email,
            "subject": format!("Order {}", order.id),
            "text": format!("Total: {}.{:02}", order.total_cents / 100, order.total_cents % 100),
        });
        // ureq answers an error status with an Err.
        ureq::post(&self.url).send_json(&body)?;
        Ok(())
    }
}
```

## presentation/

The routes answer `tiny_http` requests. A request body is never the use
case's input, and an `Order` is never the response.

```rust
// src/orders/presentation/orders_routes.rs
use std::io::Read;

use serde_json::{Value, json};
use tiny_http::{Header, Method, Request, Response};

use crate::orders::domain::order::{Order, Refusal};
use crate::orders::usecases::get_order::GetOrder;
use crate::orders::usecases::place_order::{PlaceOrder, PlaceOrderInput, PlaceOrderResult};

pub struct Reply {
    pub status: u16,
    pub body: Value,
}

/// One loop serves every request, so no body may be longer than this.
const BODY_LIMIT: usize = 1 << 20;

// The API's shapes stay here.
fn view(order: &Order) -> Value {
    json!({
        "id": order.id,
        "email": order.email,
        "total": format!("{}.{:02}", order.total_cents / 100, order.total_cents % 100),
        "placedAt": humantime::format_rfc3339_seconds(order.placed_at).to_string(),
    })
}

fn code(reason: Refusal) -> &'static str {
    match reason {
        Refusal::NoTotal => "no-total",
        Refusal::OverLimit => "over-limit",
    }
}

/// "12.50" → 1250; None unless the total is digits with at most two decimals
/// and its cents fit in an i64.
fn cents(total: &str) -> Option<i64> {
    let digits = |s: &str| !s.is_empty() && s.bytes().all(|b| b.is_ascii_digit());
    let (whole, fraction) = total.split_once('.').unwrap_or((total, "00"));
    if !digits(whole) || !digits(fraction) || fraction.len() > 2 {
        return None;
    }
    let cents = format!("{fraction:0<2}").parse::<i64>().ok()?;
    whole
        .parse::<i64>()
        .ok()?
        .checked_mul(100)?
        .checked_add(cents)
}

pub struct OrdersRoutes {
    place_order: Box<dyn PlaceOrder>,
    get_order: Box<dyn GetOrder>,
}

impl OrdersRoutes {
    pub fn new(place_order: Box<dyn PlaceOrder>, get_order: Box<dyn GetOrder>) -> Self {
        Self {
            place_order,
            get_order,
        }
    }

    pub fn place(&self, body: &str) -> Reply {
        let body: Value = serde_json::from_str(body).unwrap_or_default();
        let (Some(email), Some(total_cents)) = (
            body["email"].as_str(),
            body["total"].as_str().and_then(cents),
        ) else {
            return Reply {
                status: 400,
                body: json!({ "error": "email and total (like 12.50) are required" }),
            };
        };
        match self.place_order.execute(PlaceOrderInput {
            email: email.to_string(),
            total_cents,
        }) {
            Ok(PlaceOrderResult::Placed(order)) => Reply {
                status: 201,
                body: view(&order),
            },
            Ok(PlaceOrderResult::Refused(reason)) => Reply {
                status: 422,
                body: json!({ "error": code(reason) }),
            },
            Err(_) => Reply {
                status: 500,
                body: json!({ "error": "the order could not be placed" }),
            },
        }
    }

    pub fn get(&self, id: &str) -> Reply {
        match self.get_order.execute(id) {
            Ok(Some(order)) => Reply {
                status: 200,
                body: view(&order),
            },
            Ok(None) => Reply {
                status: 404,
                body: json!({ "error": "no such order" }),
            },
            Err(_) => Reply {
                status: 500,
                body: json!({ "error": "the order could not be read" }),
            },
        }
    }

    /// The HTTP way in: answers one request through place or get.
    pub fn handle(&self, mut request: Request) -> std::io::Result<()> {
        // tiny_http reads what is left of a body into one buffer of the declared
        // length, and a huge one aborts the process. It does that when the client
        // hangs up and when the request is dropped, so a request declaring too
        // much is never read or dropped: it gets no reply.
        // ponytail: each request forgotten here or below leaks its connection, so
        // enough of them use up the server's file descriptors; the upgrade is a
        // server library that can close one.
        if request
            .body_length()
            .is_some_and(|length| length > BODY_LIMIT)
        {
            std::mem::forget(request);
            return Err(std::io::Error::other("the declared body is too long"));
        }
        // A chunked body declares no length: one byte over the limit shows it.
        let mut bytes = Vec::new();
        let read = request
            .as_reader()
            .take(BODY_LIMIT as u64 + 1)
            .read_to_end(&mut bytes)
            // The rest is read and thrown away, or tiny_http would take it for
            // the connection's next request.
            .and_then(|_| std::io::copy(request.as_reader(), &mut std::io::sink()));
        if let Err(error) = read {
            // A broken chunked body hides where the next request starts, so its
            // connection is never used again.
            if request.body_length().is_none() {
                std::mem::forget(request);
            }
            return Err(error);
        }
        let body = String::from_utf8(bytes)
            .ok()
            .filter(|body| body.len() <= BODY_LIMIT);
        let url = request.url().to_string();
        let reply = match (body, request.method(), url.strip_prefix("/orders")) {
            (None, ..) => Reply {
                status: 400,
                body: json!({ "error": "the request could not be read" }),
            },
            (Some(body), Method::Post, Some("")) => self.place(&body),
            (_, Method::Get, Some(id)) if id.len() > 1 && id.starts_with('/') => self.get(&id[1..]),
            _ => Reply {
                status: 404,
                body: json!({ "error": "no such route" }),
            },
        };
        let json = Header::from_bytes("Content-Type", "application/json").expect("a valid header");
        request.respond(
            Response::from_string(reply.body.to_string())
                .with_status_code(reply.status)
                .with_header(json),
        )
    }
}
```

## The composition root

```rust
// src/main.rs
mod orders;

use std::env;
use std::error::Error;
use std::rc::Rc;

use postgres::{Client, NoTls};
use tiny_http::Server;

use crate::orders::data::mail_receipts::MailReceipts;
use crate::orders::data::sql_order_store::SqlOrderStore;
use crate::orders::presentation::orders_routes::OrdersRoutes;
use crate::orders::usecases::get_order::GetOrderUseCase;
use crate::orders::usecases::place_order::PlaceOrderUseCase;

/// The composition root: the one place that knows every layer.
fn main() -> Result<(), Box<dyn Error>> {
    let mail_url = env::var("MAIL_URL").map_err(|_| "MAIL_URL is not set")?;
    let orders = Rc::new(SqlOrderStore::new(Client::connect(
        &env::var("DATABASE_URL")?,
        NoTls,
    )?));
    let receipts = Rc::new(MailReceipts::new(mail_url));
    let routes = OrdersRoutes::new(
        Box::new(PlaceOrderUseCase::new(orders.clone(), receipts)),
        Box::new(GetOrderUseCase::new(orders)),
    );

    let server = Server::http("0.0.0.0:8080").map_err(|error| error.to_string())?;
    for request in server.incoming_requests() {
        // One request's failure, such as a client that hangs up, ends only that request.
        if let Err(error) = routes.handle(request) {
            eprintln!("request failed: {error}");
        }
    }
    Ok(())
}
```

## The guard and the conventions check

One test file holds both, since Rust's guard is a test. The guard reads
every path a module names from `crate::`, its `use` braces expanded, and
checks it against the layer table and the two rules between features. A path
that leaves its layer starts at `crate::`, so the guard rejects
`super::super`. `domain/` names no crate from `Cargo.toml`. The conventions
check fails when a file in `usecases/` is not one struct named for the file
plus `UseCase` whose one public method is `execute` (beside `new`), from the
trait beside it named for the file, or when
a `use` of the crate's own code ends in a lowercase name or `*`, braces
included: a rule is called through its type. `cargo test` runs it with the
crate's other tests.

```rust
// tests/structure.rs
//! The layer guard and the conventions check, over the files in src/, and the
//! import rule over tests/ too.

use std::fs;
use std::path::{Path, PathBuf};

const LAYERS: [&str; 4] = ["domain", "usecases", "data", "presentation"];

/// The layers a layer may import, as the project-structure table lists them.
fn may_import(layer: &str) -> &'static [&'static str] {
    match layer {
        "domain" => &["domain"],
        "usecases" => &["domain", "usecases"],
        "data" => &["domain", "data"],
        "presentation" => &["domain", "usecases", "presentation"],
        _ => &[],
    }
}

/// Every .rs file under dir.
fn rust_files(dir: &Path) -> Vec<PathBuf> {
    let mut files = Vec::new();
    for entry in fs::read_dir(dir).unwrap() {
        let path = entry.unwrap().path();
        if path.is_dir() {
            files.extend(rust_files(&path));
        } else if path.extension().is_some_and(|ext| ext == "rs") {
            files.push(path);
        }
    }
    files
}

/// Every path a use tree names: `crate::a::{b, c::D}` → `crate::a::b`, `crate::a::c::D`.
fn expand(tree: &str) -> Vec<String> {
    let tree = tree.trim();
    let (Some(open), Some(close)) = (tree.find('{'), tree.rfind('}')) else {
        return vec![tree.split(" as ").next().unwrap().trim().to_string()];
    };
    let (head, inner) = (&tree[..open], &tree[open + 1..close]);
    let (mut parts, mut depth, mut start) = (Vec::new(), 0, 0);
    for (i, c) in inner.char_indices() {
        match c {
            '{' => depth += 1,
            '}' => depth -= 1,
            ',' if depth == 0 => {
                parts.push(&inner[start..i]);
                start = i + 1;
            }
            _ => {}
        }
    }
    parts.push(&inner[start..]);
    parts
        .into_iter()
        .filter(|part| !part.trim().is_empty())
        .flat_map(expand)
        .map(|path| format!("{head}{path}"))
        .collect()
}

/// Every path the file's `use` statements name, braces expanded.
fn use_paths(text: &str) -> Vec<String> {
    let mut paths = Vec::new();
    for statement in text.split(';') {
        let lines: Vec<&str> = statement.lines().collect();
        let is_use = |line: &&str| {
            line.trim_start()
                .trim_start_matches("pub(crate) ")
                .trim_start_matches("pub ")
                .starts_with("use ")
        };
        if let Some(first) = lines.iter().rposition(is_use) {
            let statement = lines[first..].join(" ");
            paths.extend(expand(&statement[statement.find("use ").unwrap() + 4..]));
        }
    }
    paths
}

/// The crates Cargo.toml names, as Rust spells them.
fn dependencies() -> Vec<String> {
    let mut names = Vec::new();
    let mut listing = false;
    for line in fs::read_to_string("Cargo.toml")
        .unwrap()
        .lines()
        .map(str::trim)
    {
        if line.starts_with('[') {
            listing = line.ends_with("dependencies]");
        } else if let Some((name, _)) = line.split_once('=').filter(|_| listing) {
            names.push(name.trim().replace('-', "_"));
        }
    }
    names
}

fn starts_a_path(text: &str, at: usize) -> bool {
    !text[..at].ends_with(|c: char| c.is_alphanumeric() || c == '_' || c == ':')
}

#[test]
fn layers_import_inward_and_features_meet_only_in_presentation() {
    let mut wrong = Vec::new();
    for path in rust_files(Path::new("src")) {
        let parts: Vec<&str> = path
            .iter()
            .skip(1)
            .filter_map(|part| part.to_str())
            .collect();
        let (feature, layer) = match parts[..] {
            [feature, layer, _, ..] if LAYERS.contains(&layer) => (feature, layer),
            _ => continue, // main.rs and each feature's mod.rs
        };
        let text = fs::read_to_string(&path).unwrap();
        if text.contains("super::super") {
            wrong.push(format!(
                "{}: leaves its layer through super::super; start the path at crate::",
                path.display()
            ));
        }
        let mut named = use_paths(&text);
        named.extend(text.match_indices("crate::").map(|(i, _)| {
            text[i..]
                .chars()
                .take_while(|c| c.is_alphanumeric() || *c == '_' || *c == ':')
                .collect::<String>()
        }));
        named.sort();
        named.dedup();
        for target in named
            .iter()
            .filter_map(|named| named.strip_prefix("crate::"))
        {
            let (to_feature, to_layer) = match target.split("::").collect::<Vec<_>>()[..] {
                [to_feature, to_layer, ..] if LAYERS.contains(&to_layer) => (to_feature, to_layer),
                _ => continue,
            };
            let allowed = may_import(layer).contains(&to_layer)
                && (to_feature == feature
                    || feature != "shared"
                        && (to_feature == "shared"
                            || layer == "presentation" && matches!(to_layer, "usecases" | "domain")));
            if !allowed {
                wrong.push(format!(
                    "{}: may not use crate::{to_feature}::{to_layer}",
                    path.display()
                ));
            }
        }
        if layer == "domain" {
            for crate_name in dependencies() {
                let named = format!("{crate_name}::");
                if text
                    .match_indices(&named)
                    .any(|(i, _)| starts_a_path(&text, i))
                {
                    wrong.push(format!(
                        "{}: uses {crate_name}; domain uses only the standard library",
                        path.display()
                    ));
                }
            }
        }
    }
    assert!(wrong.is_empty(), "{wrong:#?}");
}

#[test]
fn each_file_in_usecases_is_one_use_case_whose_one_public_method_is_execute() {
    let mut wrong = Vec::new();
    for path in rust_files(Path::new("src")) {
        if !path.parent().is_some_and(|dir| dir.ends_with("usecases")) || path.ends_with("mod.rs") {
            continue;
        }
        // place_order.rs → PlaceOrder, the trait, and PlaceOrderUseCase, the struct
        let stem = path.file_stem().unwrap().to_str().unwrap();
        let port: String = stem
            .split('_')
            .map(|word| word[..1].to_uppercase() + &word[1..])
            .collect();
        let name = format!("{port}UseCase");
        let text = fs::read_to_string(&path).unwrap();
        let code = text.split("#[cfg(test)]").next().unwrap(); // its tests aside
        let impls: Vec<&str> = code
            .lines()
            .filter_map(|line| line.strip_prefix("impl"))
            .filter_map(|rest| rest.split_whitespace().rfind(|word| *word != "{"))
            .map(|target| target.split('<').next().unwrap())
            .collect();
        let methods = |text: &str, prefix: &str| -> Vec<String> {
            text.lines()
                .filter_map(|line| line.trim().strip_prefix(prefix))
                .map(|rest| rest.split(['(', '<']).next().unwrap().to_string())
                .filter(|method| method != "new")
                .collect()
        };
        // The trait's body, up to its closing brace at the start of a line.
        let trait_body = code
            .split(&format!("pub trait {port} "))
            .nth(1)
            .and_then(|rest| rest.split("\n}").next())
            .unwrap_or("");
        let traits: Vec<&str> = code
            .lines()
            .filter_map(|line| line.strip_prefix("pub trait "))
            .map(|rest| rest.split([' ', '{', '<']).next().unwrap())
            .collect();
        if impls.iter().any(|target| *target != name)
            || traits != [port.as_str()]
            || !code.contains(&format!("impl {port} for {name} "))
            || !methods(code, "pub fn ").is_empty()
            || methods(trait_body, "fn ") != ["execute"]
        {
            wrong.push(format!(
                "{}: expected trait {port} and one struct {name} implementing it, whose one public method is execute",
                path.display()
            ));
        }
    }
    assert!(wrong.is_empty(), "{wrong:#?}");
}

#[test]
fn the_crate_s_own_functions_are_called_through_their_type_never_imported_by_name() {
    let mut wrong = Vec::new();
    for path in ["src", "tests"].into_iter().flat_map(|root| rust_files(Path::new(root))) {
        for used in use_paths(&fs::read_to_string(&path).unwrap()) {
            let own = ["crate::", "super::", "self::"]
                .iter()
                .any(|root| used.starts_with(root));
            let last = used.rsplit("::").next().unwrap();
            if own && !last.starts_with(char::is_uppercase) {
                wrong.push(format!("{}: imports {used} by name", path.display()));
            }
        }
    }
    assert!(wrong.is_empty(), "{wrong:#?}");
}
```

## The structure block

The files outside the layers, in the ADR's `structure` block:

```text
package orders-app/ orders-app/src/
allow orders-app/README.md package README
allow orders-app/Cargo.toml build file
allow orders-app/Cargo.lock lockfile
allow orders-app/src/main.rs composition root
allow orders-app/src/*/mod.rs feature modules
allow orders-app/tests/** the tests, the layer guard and the conventions check
```

# Example: one feature, end to end, in Go

One package, `orders-app/`, a Go module (`example.com/orders-app`). Its
feature root is the module directory, next to `go.mod`, and it has one
feature, `orders/`; each layer is a Go package. The composition root is
`cmd/orders-app/main.go`. The guard is go-arch-lint. Every example in
[the index](README.md) has these files, roles and names; this one spells
them in Go.

```text
orders-app/
  go.mod
  cmd/orders-app/main.go              composition root
  .go-arch-lint.yml                   the layer guard
  orders/
    domain/order.go                   entity and its rule
    domain/order_store.go             repository interface
    domain/receipts.go                interface for sending receipts
    usecases/place_order.go           PlaceOrderUseCase: steps around a rule
    usecases/get_order.go             GetOrderUseCase: a pass-through
    data/sql_order_store.go           implements OrderStore
    data/mail_receipts.go             implements Receipts
    presentation/orders_routes.go     a way in
  tests/
    conventions_test.go               the use-case shape and qualified-call check
    orders/usecases/
      place_order_test.go             PlaceOrderUseCase's test, over fakes
```

## domain/

Go qualifies every call by its package, so the rule is a function of the
`domain` package that a caller writes as `domain.OrderRefusal(total)`. Not
found is part of `Get`'s result, the `bool`; an `error` is a failure nobody
expects.

```go
// orders/domain/order.go
package domain

import "time"

// Order is a placed order.
type Order struct {
	ID         string
	Email      string
	TotalCents int64
	PlacedAt   time.Time
}

// Refusal says why an order can't be placed.
type Refusal string

const (
	NoTotal   Refusal = "no-total"
	OverLimit Refusal = "over-limit"
)

const limitCents = 500_000

// OrderRefusal says why an order with this total can't be placed; "" when it can.
func OrderRefusal(totalCents int64) Refusal {
	switch {
	case totalCents <= 0:
		return NoTotal
	case totalCents > limitCents:
		return OverLimit
	}
	return ""
}
```

```go
// orders/domain/order_store.go
package domain

import "context"

// OrderStore is the use cases' only way to stored orders. data/ implements
// it, even with one implementation: the structure requires this interface.
type OrderStore interface {
	Get(ctx context.Context, id string) (Order, bool, error)
	Save(ctx context.Context, order Order) error
}
```

```go
// orders/domain/receipts.go
package domain

import "context"

// Receipts is how a customer hears their order was placed.
type Receipts interface {
	Send(ctx context.Context, order Order) error
}
```

## usecases/

A use case is a struct with one exported method, `Execute`, made by its
`New` function. The result carries the refusal, since the caller must handle
it.

```go
// orders/usecases/place_order.go
package usecases

import (
	"context"
	"crypto/rand"
	"time"

	"example.com/orders-app/orders/domain"
)

type PlaceOrderInput struct {
	Email      string
	TotalCents int64
}

// PlaceOrderResult holds the placed order, or the refusal when it was refused.
type PlaceOrderResult struct {
	Order   domain.Order
	Refusal domain.Refusal
}

// PlaceOrderUseCase: a customer places an order, checked against the order's rule,
// kept, and a receipt sent.
type PlaceOrderUseCase struct {
	orders   domain.OrderStore
	receipts domain.Receipts
}

func NewPlaceOrderUseCase(orders domain.OrderStore, receipts domain.Receipts) *PlaceOrderUseCase {
	return &PlaceOrderUseCase{orders: orders, receipts: receipts}
}

func (u *PlaceOrderUseCase) Execute(ctx context.Context, in PlaceOrderInput) (PlaceOrderResult, error) {
	if reason := domain.OrderRefusal(in.TotalCents); reason != "" {
		return PlaceOrderResult{Refusal: reason}, nil
	}
	order := domain.Order{ID: rand.Text(), Email: in.Email, TotalCents: in.TotalCents, PlacedAt: time.Now()}
	if err := u.orders.Save(ctx, order); err != nil {
		return PlaceOrderResult{}, err
	}
	if err := u.receipts.Send(ctx, order); err != nil {
		return PlaceOrderResult{}, err
	}
	return PlaceOrderResult{Order: order}, nil
}
```

```go
// orders/usecases/get_order.go
package usecases

import (
	"context"

	"example.com/orders-app/orders/domain"
)

// GetOrderUseCase: someone looks up an order. A pass-through, and it stays:
// presentation never reaches data/.
type GetOrderUseCase struct {
	orders domain.OrderStore
}

func NewGetOrderUseCase(orders domain.OrderStore) *GetOrderUseCase {
	return &GetOrderUseCase{orders: orders}
}

func (u *GetOrderUseCase) Execute(ctx context.Context, id string) (domain.Order, bool, error) {
	return u.orders.Get(ctx, id)
}
```

The test sits in `tests/` at the same path as its use case, in a package of
its own, so it reaches only what `usecases` exports. To count the coverage
of the code it tests, name that code:
`go test -coverpkg=./orders/... ./tests/...`.

```go
// tests/orders/usecases/place_order_test.go
package usecases_test

import (
	"context"
	"testing"

	"example.com/orders-app/orders/domain"
	"example.com/orders-app/orders/usecases"
)

type fakeOrderStore struct{ saved []domain.Order }

func (f *fakeOrderStore) Get(context.Context, string) (domain.Order, bool, error) {
	return domain.Order{}, false, nil
}

func (f *fakeOrderStore) Save(_ context.Context, order domain.Order) error {
	f.saved = append(f.saved, order)
	return nil
}

type fakeReceipts struct{ sent []domain.Order }

func (f *fakeReceipts) Send(_ context.Context, order domain.Order) error {
	f.sent = append(f.sent, order)
	return nil
}

func TestAnOrderOverTheLimitIsRefusedKeptNowhereAndSendsNoReceipt(t *testing.T) {
	orders, receipts := &fakeOrderStore{}, &fakeReceipts{}
	placeOrder := usecases.NewPlaceOrderUseCase(orders, receipts)

	result, err := placeOrder.Execute(context.Background(), usecases.PlaceOrderInput{Email: "ana@example.com", TotalCents: 600_000})

	if err != nil || result.Refusal != domain.OverLimit {
		t.Fatalf("got %+v, %v; want refused over-limit", result, err)
	}
	if len(orders.saved) != 0 || len(receipts.sent) != 0 {
		t.Fatalf("saved %v, sent %v; want neither", orders.saved, receipts.sent)
	}
}
```

## data/

The `var _` lines make the compiler check that each type implements its
domain interface.

```go
// orders/data/sql_order_store.go
package data

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/orders-app/orders/domain"
)

// orderRow is the database's shape; the rest of the app sees only domain.Order.
type orderRow struct {
	orderID    string
	email      string
	totalCents int64
	placedAt   time.Time
}

type SQLOrderStore struct{ db *sql.DB }

var _ domain.OrderStore = (*SQLOrderStore)(nil)

func NewSQLOrderStore(db *sql.DB) *SQLOrderStore { return &SQLOrderStore{db: db} }

func (s *SQLOrderStore) Get(ctx context.Context, id string) (domain.Order, bool, error) {
	var row orderRow
	err := s.db.QueryRowContext(ctx,
		"select order_id, email, total_cents, placed_at from orders where order_id = $1", id,
	).Scan(&row.orderID, &row.email, &row.totalCents, &row.placedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Order{}, false, nil
	}
	if err != nil {
		return domain.Order{}, false, err
	}
	return domain.Order{ID: row.orderID, Email: row.email, TotalCents: row.totalCents, PlacedAt: row.placedAt}, true, nil
}

func (s *SQLOrderStore) Save(ctx context.Context, order domain.Order) error {
	_, err := s.db.ExecContext(ctx,
		"insert into orders (order_id, email, total_cents, placed_at) values ($1, $2, $3, $4)",
		order.ID, order.Email, order.TotalCents, order.PlacedAt)
	return err
}
```

```go
// orders/data/mail_receipts.go
package data

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"example.com/orders-app/orders/domain"
)

// mailBody is the mail API's body; it stays here.
type mailBody struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

type MailReceipts struct{ url string }

var _ domain.Receipts = (*MailReceipts)(nil)

func NewMailReceipts(url string) *MailReceipts { return &MailReceipts{url: url} }

func (m *MailReceipts) Send(ctx context.Context, order domain.Order) error {
	body, err := json.Marshal(mailBody{
		To:      order.Email,
		Subject: "Order " + order.ID,
		Text:    fmt.Sprintf("Total: %d.%02d", order.TotalCents/100, order.TotalCents%100),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("mail API answered %d", resp.StatusCode)
	}
	return nil
}
```

## presentation/

The routes register on a `net/http` mux. A request body is never the use
case's input, and a `domain.Order` is never the response. The routes hold
each use case through an interface they declare, named for the use case
without the suffix (`PlaceOrder`): in Go the caller declares the interface it
calls, so only the composition root names `*usecases.PlaceOrderUseCase`.

```go
// orders/presentation/orders_routes.go
package presentation

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"example.com/orders-app/orders/domain"
	"example.com/orders-app/orders/usecases"
)

// The API's shapes stay here.
type placeOrderBody struct {
	Email string `json:"email"`
	Total string `json:"total"`
}

type orderView struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Total    string `json:"total"`
	PlacedAt string `json:"placedAt"`
}

var totalPattern = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)

func view(order domain.Order) orderView {
	return orderView{
		ID:       order.ID,
		Email:    order.Email,
		Total:    fmt.Sprintf("%d.%02d", order.TotalCents/100, order.TotalCents%100),
		PlacedAt: order.PlacedAt.Format(time.RFC3339),
	}
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// PlaceOrder is the use case the routes call; the composition root passes
// usecases.PlaceOrderUseCase.
type PlaceOrder interface {
	Execute(ctx context.Context, in usecases.PlaceOrderInput) (usecases.PlaceOrderResult, error)
}

// GetOrder is the pass-through the routes call.
type GetOrder interface {
	Execute(ctx context.Context, id string) (domain.Order, bool, error)
}

type OrdersRoutes struct {
	placeOrder PlaceOrder
	getOrder   GetOrder
}

func NewOrdersRoutes(placeOrder PlaceOrder, getOrder GetOrder) *OrdersRoutes {
	return &OrdersRoutes{placeOrder: placeOrder, getOrder: getOrder}
}

// Register adds the routes to mux.
func (r *OrdersRoutes) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders", r.place)
	mux.HandleFunc("GET /orders/{id}", r.get)
}

func (r *OrdersRoutes) place(w http.ResponseWriter, req *http.Request) {
	var body placeOrderBody
	if json.NewDecoder(req.Body).Decode(&body) != nil || body.Email == "" || !totalPattern.MatchString(body.Total) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "email and total (like 12.50) are required"})
		return
	}
	total, _ := strconv.ParseFloat(body.Total, 64)
	result, err := r.placeOrder.Execute(req.Context(), usecases.PlaceOrderInput{Email: body.Email, TotalCents: int64(math.Round(total * 100))})
	switch {
	case err != nil:
		reply(w, http.StatusInternalServerError, map[string]string{"error": "the order could not be placed"})
	case result.Refusal != "":
		reply(w, http.StatusUnprocessableEntity, map[string]string{"error": string(result.Refusal)})
	default:
		reply(w, http.StatusCreated, view(result.Order))
	}
}

func (r *OrdersRoutes) get(w http.ResponseWriter, req *http.Request) {
	order, found, err := r.getOrder.Execute(req.Context(), req.PathValue("id"))
	switch {
	case err != nil:
		reply(w, http.StatusInternalServerError, map[string]string{"error": "the order could not be read"})
	case !found:
		reply(w, http.StatusNotFound, map[string]string{"error": "no such order"})
	default:
		reply(w, http.StatusOK, view(order))
	}
}
```

## The composition root

```go
// cmd/orders-app/main.go
package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib" // the "pgx" database/sql driver

	"example.com/orders-app/orders/data"
	"example.com/orders-app/orders/presentation"
	"example.com/orders-app/orders/usecases"
)

// The composition root: the one place that knows every layer.
func main() {
	mailURL := os.Getenv("MAIL_URL")
	if mailURL == "" {
		log.Fatal("MAIL_URL is not set")
	}
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}

	orders := data.NewSQLOrderStore(db)
	receipts := data.NewMailReceipts(mailURL)
	routes := presentation.NewOrdersRoutes(usecases.NewPlaceOrderUseCase(orders, receipts), usecases.NewGetOrderUseCase(orders))

	mux := http.NewServeMux()
	routes.Register(mux)
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

## The guard

Each feature's layers are components, and each `mayDependOn` list is a row
of the layer table: a component may import only itself, the standard
library, and what its list names, so every other pair fails. Only a
`presentation` component's list may name another feature's `usecases` and
`domain` components, which is how features meet only there; `shared/`'s
components never list a feature. Only `data/`
and `presentation/` may use third-party modules. A package in no component
fails, so a new feature gets its four components and their rows before its
code lands. Run it from the module directory, in the test command:
`go-arch-lint check`.

```yaml
# .go-arch-lint.yml
# The layer guard. Each mayDependOn list is a row of the project-structure table.
version: 3
allow:
  depOnAnyVendor: false
  ignoreNotFoundComponents: true # shared/ may not exist yet
  deepScan: false # imports only: the composition root wires data/ into use cases
excludeFiles:
  - "^.*_test\\.go$"

components:
  main: { in: cmd/** }
  shared-domain: { in: shared/domain/** }
  shared-usecases: { in: shared/usecases/** }
  shared-data: { in: shared/data/** }
  shared-presentation: { in: shared/presentation/** }
  orders-domain: { in: orders/domain/** }
  orders-usecases: { in: orders/usecases/** }
  orders-data: { in: orders/data/** }
  orders-presentation: { in: orders/presentation/** }

deps:
  main:
    anyProjectDeps: true
    anyVendorDeps: true
  # shared-domain has no row: it imports only the standard library.
  shared-usecases:
    mayDependOn: [shared-domain]
  shared-data:
    mayDependOn: [shared-domain]
    anyVendorDeps: true
  shared-presentation:
    mayDependOn: [shared-usecases, shared-domain]
    anyVendorDeps: true
  orders-domain:
    mayDependOn: [shared-domain]
  orders-usecases:
    mayDependOn: [orders-domain, shared-usecases, shared-domain]
  orders-data:
    mayDependOn: [orders-domain, shared-data, shared-domain]
    anyVendorDeps: true
  orders-presentation:
    mayDependOn: [orders-usecases, orders-domain, shared-presentation, shared-usecases, shared-domain]
    anyVendorDeps: true
```

## The conventions check

It fails when a file in `usecases/` is not one struct named for the file
plus `UseCase` whose one exported method is `Execute` (its `New` function,
input and result types are fine), or when any file dot-imports a package. Go
qualifies every other call by its package. Run it with the module's other
tests: `go test ./...`.

```go
// tests/conventions_test.go
package tests_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sources parses the module's own Go files, tests included.
func sources(t *testing.T) map[string]*ast.File {
	t.Helper()
	files := map[string]*ast.File{}
	// Go runs a test in its own directory, tests/.
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		files[path], err = parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestEachFileInUsecasesIsOneUseCaseWhoseOneExportedMethodIsExecute(t *testing.T) {
	for path, file := range sources(t) {
		if filepath.Base(filepath.Dir(path)) != "usecases" || strings.HasSuffix(path, "_test.go") {
			continue
		}
		name := "" // place_order.go → PlaceOrderUseCase
		for _, word := range strings.Split(strings.TrimSuffix(filepath.Base(path), ".go"), "_") {
			name += strings.ToUpper(word[:1]) + word[1:]
		}
		name += "UseCase"
		var receivers, methods, funcs []string
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			switch {
			case !ok:
			case fn.Recv == nil:
				if fn.Name.IsExported() {
					funcs = append(funcs, fn.Name.Name)
				}
			default:
				receiver := fn.Recv.List[0].Type
				if star, ok := receiver.(*ast.StarExpr); ok {
					receiver = star.X
				}
				if id, ok := receiver.(*ast.Ident); ok && !slices.Contains(receivers, id.Name) {
					receivers = append(receivers, id.Name)
				}
				if fn.Name.IsExported() {
					methods = append(methods, fn.Name.Name)
				}
			}
		}
		if !slices.Equal(receivers, []string{name}) || !slices.Equal(methods, []string{"Execute"}) ||
			len(funcs) > 1 || len(funcs) == 1 && funcs[0] != "New"+name {
			t.Errorf("%s: expected one struct %s whose one exported method is Execute, made by New%s", path, name, name)
		}
	}
}

func TestNoFileDotImportsAPackage(t *testing.T) {
	for path, file := range sources(t) {
		for _, spec := range file.Imports {
			if spec.Name != nil && spec.Name.Name == "." {
				t.Errorf("%s: dot-imports %s; call it through its package name", path, spec.Path.Value)
			}
		}
	}
}
```

## The structure block

The files outside the layers, in the ADR's `structure` block:

```text
package orders-app/
allow orders-app/go.mod build file
allow orders-app/go.sum lockfile
allow orders-app/cmd/** composition root
allow orders-app/tests/** the tests and the conventions check
```

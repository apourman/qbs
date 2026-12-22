# Example: one feature, end to end, in Godot (GDScript)

One package, `orders-game/`, a Godot 4 project (4.5 or later, for
`@abstract`). Its feature root is the project directory, `res://`, and it has
one feature, `orders/`. Every script names its class with `class_name`, so
other scripts reach it by that global name and need no `preload`. The
composition root is `main.gd`, on the main scene `main.tscn`. The guard is a
test that reads which classes and `res://` paths each script and scene
names, beside the conventions check in the same file. Every example in
[the index](README.md) has these files, roles and names; this one spells
them in GDScript, with two changes the engine asks for: the store keeps
JSON files under `user://`, since the engine has no SQL, so `SqlOrderStore`
is `FileOrderStore`; and the way in is a panel, `OrdersPanel`, in place of
routes.

```text
orders-game/
  project.godot
  main.tscn                              main scene
  main.gd                                composition root
  tests/run.gd                           runs every *_test.gd
  tests/structure_test.gd                the layer guard and the conventions check
  orders/
    domain/order.gd                      entity and its rule
    domain/order_store.gd                repository interface
    domain/receipts.gd                   interface for sending receipts
    usecases/place_order.gd              PlaceOrder: PlaceOrderUseCase's interface, input and result
    usecases/place_order_use_case.gd     PlaceOrderUseCase: steps around a rule
    usecases/place_order_use_case_test.gd  its test over fakes
    usecases/get_order.gd                GetOrder: GetOrderUseCase's interface
    usecases/get_order_use_case.gd       GetOrderUseCase: a pass-through
    data/file_order_store.gd             implements OrderStore
    data/mail_receipts.gd                implements Receipts
    presentation/orders_panel.gd         a way in
```

Godot 4.4 and later write a `<file>.uid` beside each script; commit them
with the script. The `.godot/` cache stays out of Git.

## domain/

The rule is a static function of its entity, so a caller writes
`Order.refusal(total)`. An interface is an `@abstract` class, which a
`data/` class `extends`. `get` and `get_order` would shadow or echo
`Object.get`, so the store's lookup is `find`.

```gdscript
# orders/domain/order.gd
## An order, and the rule for placing one.
class_name Order
extends RefCounted

## Why an order can't be placed; NONE when it can.
enum Refusal { NONE, NO_TOTAL, OVER_LIMIT }

const LIMIT_CENTS := 500_000

var id: String
var email: String
var total_cents: int
var placed_at: int  # Unix seconds

func _init(id: String, email: String, total_cents: int, placed_at: int) -> void:
	self.id = id
	self.email = email
	self.total_cents = total_cents
	self.placed_at = placed_at

## Why an order with this total can't be placed.
static func refusal(total_cents: int) -> Refusal:
	if total_cents <= 0:
		return Refusal.NO_TOTAL
	if total_cents > LIMIT_CENTS:
		return Refusal.OVER_LIMIT
	return Refusal.NONE
```

```gdscript
# orders/domain/order_store.gd
## The use cases' only way to stored orders. data/ implements it, even with
## one implementation: the structure requires this interface.
@abstract
class_name OrderStore
extends RefCounted

## The order with this id, or null when there is none.
@abstract func find(id: String) -> Order

@abstract func save(order: Order) -> Error
```

```gdscript
# orders/domain/receipts.gd
## How a customer hears their order was placed.
@abstract
class_name Receipts
extends RefCounted

## A coroutine: callers await it.
@abstract func send(order: Order) -> Error
```

## usecases/

A script holds one `class_name`, so, as in Java, a use case's interface
takes its own file beside it: `place_order.gd` holds `PlaceOrder`, an
`@abstract` class with the input and result as inner classes, and
`place_order_use_case.gd` holds `PlaceOrderUseCase`, which `extends` it.
Callers hold `PlaceOrder`; only `main.gd` names `PlaceOrderUseCase`. The
inner classes are `PlaceOrderInput` and `PlaceOrderResult`, since `Input`
would shadow the engine's `Input` singleton. The use case's `_init` takes
its interfaces, and its one public method is `execute`; a name starting
with `_` is private. Sending a receipt waits on the network, so `execute`
is a coroutine and callers `await` it. The test sits beside the use case
as `place_order_use_case_test.gd`, which the conventions check skips.

```gdscript
# orders/usecases/place_order.gd
## What callers hold: the composition root alone names PlaceOrderUseCase.
@abstract
class_name PlaceOrder
extends RefCounted

class PlaceOrderInput:
	var email: String
	var total_cents: int

	func _init(email: String, total_cents: int) -> void:
		self.email = email
		self.total_cents = total_cents

## Placed, refused, or failed: the caller handles each. GDScript has no
## exceptions, so a failure nobody expects comes back as the engine's Error.
class PlaceOrderResult:
	var order: Order
	var refusal := Order.Refusal.NONE
	var error := OK

## A coroutine: callers await it.
@abstract func execute(input: PlaceOrderInput) -> PlaceOrderResult
```

```gdscript
# orders/usecases/place_order_use_case.gd
## A customer places an order: checked against the order's rule, kept, and a receipt sent.
class_name PlaceOrderUseCase
extends PlaceOrder

var _orders: OrderStore
var _receipts: Receipts

func _init(orders: OrderStore, receipts: Receipts) -> void:
	_orders = orders
	_receipts = receipts

func execute(input: PlaceOrderInput) -> PlaceOrderResult:
	var result := PlaceOrderResult.new()
	result.refusal = Order.refusal(input.total_cents)
	if result.refusal != Order.Refusal.NONE:
		return result
	var id := Crypto.new().generate_random_bytes(16).hex_encode()
	var order := Order.new(id, input.email, input.total_cents, int(Time.get_unix_time_from_system()))
	result.error = _orders.save(order)
	if result.error == OK:
		result.error = await _receipts.send(order)
	if result.error == OK:
		result.order = order
	return result
```

```gdscript
# orders/usecases/place_order_use_case_test.gd
## PlaceOrderUseCase over fakes of its interfaces.
extends RefCounted

class FakeOrderStore:
	extends OrderStore
	var saved: Array[Order] = []

	func find(_id: String) -> Order:
		return null

	func save(order: Order) -> Error:
		saved.append(order)
		return OK

class FakeReceipts:
	extends Receipts
	var sent: Array[Order] = []

	func send(order: Order) -> Error:
		sent.append(order)
		return OK

func test_an_order_over_the_limit_is_refused_kept_nowhere_and_sends_no_receipt() -> String:
	var orders := FakeOrderStore.new()
	var receipts := FakeReceipts.new()
	var place_order := PlaceOrderUseCase.new(orders, receipts)

	var result: PlaceOrder.PlaceOrderResult = await place_order.execute(
		PlaceOrder.PlaceOrderInput.new("ana@example.com", 600_000)
	)

	if result.refusal != Order.Refusal.OVER_LIMIT or result.order != null:
		return "expected a refusal, over the limit"
	if not orders.saved.is_empty() or not receipts.sent.is_empty():
		return "a refused order was kept or sent a receipt"
	return ""
```

```gdscript
# orders/usecases/get_order.gd
## What callers hold: the composition root alone names GetOrderUseCase.
@abstract
class_name GetOrder
extends RefCounted

## The order with this id, or null when there is none.
@abstract func execute(id: String) -> Order
```

```gdscript
# orders/usecases/get_order_use_case.gd
## Someone looks up an order. A pass-through, and it stays: presentation never reaches data/.
class_name GetOrderUseCase
extends GetOrder

var _orders: OrderStore

func _init(orders: OrderStore) -> void:
	_orders = orders

func execute(id: String) -> Order:
	return _orders.find(id)
```

## data/

```gdscript
# orders/data/file_order_store.gd
## Keeps each order as a JSON file under user://. The engine has no SQL, so
## this store stands where the other examples' SqlOrderStore does.
class_name FileOrderStore
extends OrderStore

var _dir: String

func _init(dir: String) -> void:
	_dir = dir
	DirAccess.make_dir_recursive_absolute(dir)

func find(id: String) -> Order:
	if not id.is_valid_hex_number():
		return null
	var text := FileAccess.get_file_as_string(_dir.path_join(id + ".json"))
	if text.is_empty():
		return null
	var row: Variant = JSON.parse_string(text)
	if row is not Dictionary:
		push_error("unreadable order file: %s" % id)
		return null
	return Order.new(row.order_id, row.email, int(row.total_cents), int(row.placed_at))

func save(order: Order) -> Error:
	# The file's row stays here; the rest of the game sees only Order.
	var row := {
		"order_id": order.id,
		"email": order.email,
		"total_cents": order.total_cents,
		"placed_at": order.placed_at,
	}
	var file := FileAccess.open(_dir.path_join(order.id + ".json"), FileAccess.WRITE)
	if file == null:
		return FileAccess.get_open_error()
	file.store_string(JSON.stringify(row))
	return OK
```

```gdscript
# orders/data/mail_receipts.gd
## Sends a receipt through a mail API, over an HTTPRequest node the
## composition root puts in the scene tree.
class_name MailReceipts
extends Receipts

var _url: String
var _http: HTTPRequest

func _init(url: String, http: HTTPRequest) -> void:
	_url = url
	_http = http

func send(order: Order) -> Error:
	# The mail API's body stays here.
	var body := JSON.stringify({
		"to": order.email,
		"subject": "Order %s" % order.id,
		"text": "Total: %d.%02d" % [order.total_cents / 100, order.total_cents % 100],
	})
	var started := _http.request(_url, ["Content-Type: application/json"], HTTPClient.METHOD_POST, body)
	if started != OK:
		return started
	var reply: Array = await _http.request_completed
	if reply[0] != HTTPRequest.RESULT_SUCCESS or reply[1] >= 400:
		return ERR_CANT_CONNECT
	return OK
```

## presentation/

The panel builds its controls in `_ready`; a larger one keeps them in its
own `orders_panel.tscn` beside the script.

```gdscript
# orders/presentation/orders_panel.gd
## The way in: a panel where a player places and looks up orders. A field's
## text is never the use case's input, and an Order is never what it shows.
class_name OrdersPanel
extends VBoxContainer

var _place_order: PlaceOrder
var _get_order: GetOrder
var _email := LineEdit.new()
var _total := LineEdit.new()
var _id := LineEdit.new()
var _status := Label.new()

## A node can't take constructor arguments when a scene instances it, so the
## composition root hands it its use cases, through their interfaces, before
## adding it to the tree.
func setup(place_order: PlaceOrder, get_order: GetOrder) -> OrdersPanel:
	_place_order = place_order
	_get_order = get_order
	return self

func _ready() -> void:
	_email.placeholder_text = "email"
	_total.placeholder_text = "total, like 12.50"
	_id.placeholder_text = "order id"
	var place := Button.new()
	place.text = "Place order"
	place.pressed.connect(_on_place_pressed)
	var look_up := Button.new()
	look_up.text = "Look up"
	look_up.pressed.connect(_on_look_up_pressed)
	for child: Control in [_email, _total, place, _id, look_up, _status]:
		add_child(child)

func _on_place_pressed() -> void:
	var total_cents := _cents(_total.text)
	if _email.text.is_empty() or total_cents < 0:
		_status.text = "Enter an email and a total, like 12.50."
		return
	var result: PlaceOrder.PlaceOrderResult = await _place_order.execute(
		PlaceOrder.PlaceOrderInput.new(_email.text, total_cents)
	)
	match result.refusal:
		Order.Refusal.NO_TOTAL:
			_status.text = "An order needs a total."
		Order.Refusal.OVER_LIMIT:
			_status.text = "That order is over the limit."
		_:
			if result.error != OK:
				_status.text = "The order could not be placed."
			else:
				_status.text = "Placed order %s." % _view(result.order)

func _on_look_up_pressed() -> void:
	var order := _get_order.execute(_id.text)
	_status.text = "No such order." if order == null else "Order %s." % _view(order)

# The panel's own shape for an order.
static func _view(order: Order) -> String:
	var placed := Time.get_datetime_string_from_unix_time(order.placed_at, true)
	return "%s: %d.%02d for %s, placed %s" % [
		order.id, order.total_cents / 100, order.total_cents % 100, order.email, placed
	]

## "12.50" → 1250; -1 unless the total is digits with at most two decimals.
static func _cents(total: String) -> int:
	var parts := RegEx.create_from_string("^(\\d{1,15})(?:\\.(\\d{1,2}))?$").search(total)
	if parts == null:
		return -1
	return int(parts.get_string(1)) * 100 + int(parts.get_string(2).rpad(2, "0"))
```

## The composition root

```gdscript
# main.gd
## The composition root: the one place that knows every layer.
extends Node

func _ready() -> void:
	var http := HTTPRequest.new()
	add_child(http)
	var mail_url := OS.get_environment("MAIL_URL")
	if mail_url.is_empty():
		push_error("MAIL_URL is not set")
		get_tree().quit(1)
		return
	var orders := FileOrderStore.new("user://orders")
	var receipts := MailReceipts.new(mail_url, http)
	var panel := OrdersPanel.new().setup(
		PlaceOrderUseCase.new(orders, receipts),
		GetOrderUseCase.new(orders),
	)
	add_child(panel)
```

```text
# main.tscn
[gd_scene load_steps=2 format=3]

[ext_resource type="Script" path="res://main.gd" id="1"]

[node name="Main" type="Node"]
script = ExtResource("1")
```

```ini
; project.godot
config_version=5

[application]

config/name="orders-game"
run/main_scene="res://main.tscn"
config/features=PackedStringArray("4.8")
```

## The guard and the conventions check

GDScript has no import statement to lint: a script names another by its
`class_name`, or by a `res://` path in `preload`, `load` or `extends`, and a
scene names its scripts by path. So the guard is a test. It indexes every
`class_name` in the project, addons included, then reads each script with
its comments and strings taken out and each scene, and checks every class
and path it names against the layer table and the two rules between
features: only `presentation/` reaches another feature, and only its
`usecases/` and `domain/`; `shared/` reaches no feature. A path that is not
`res://` is rejected, and so is a script's `uid://`, so neither `../data/`
nor a UID can slip past. `domain/` uses
nothing from `addons/`, the project's third-party code. Since every class
name is global, the guard also sees what other guards leave to review: a
script or scene in a layer that names a `*UseCase` class or its path, other
than the use case's own test, fails, so callers hold the interface. A project with an
integration layer skips its directory in the feature rule. The conventions
check fails when a use case file is not one `class_name` named for the file
that `extends` the `@abstract` interface in the file beside it, when an
interface has no use case beside it, when either's one public function,
annotated ones like `@rpc func` included, is not `execute`, when an inner
class in either has a public method of its own, or when the
project's own code is bound by name instead of called through its class: a
script `preload`ed into a lowercase name, or a function held in a variable
(`var refuse := Order.refusal`).

`tests/run.gd` is the test command, a short script in place of an addon such
as GUT or gdUnit4. A project that uses one of those puts the same three
tests in its suite. Run it from the project directory; `--import` builds
the class cache on a fresh checkout:

```sh
godot --headless --import
godot --headless --script res://tests/run.gd
```

```gdscript
# tests/run.gd
## Runs every *_test.gd in the project: each test_ method returns "" when it
## passes, or what went wrong. godot --headless --script res://tests/run.gd
extends SceneTree

func _initialize() -> void:
	_run()

func _run() -> void:
	var failures := 0
	for path in _test_files("res://"):
		var script: GDScript = load(path)
		if script == null or not script.can_instantiate():
			print("FAIL %s does not load" % path)
			failures += 1
			continue
		var suite: Object = script.new()
		for method in suite.get_method_list():
			if not method.name.begins_with("test_"):
				continue
			var wrong: String = await suite.call(method.name)
			print("%s %s::%s" % ["ok  " if wrong.is_empty() else "FAIL", path, method.name])
			if not wrong.is_empty():
				print("     ", wrong.replace("\n", "\n     "))
				failures += 1
	quit(1 if failures else 0)

func _test_files(dir: String) -> PackedStringArray:
	var found := PackedStringArray()
	for sub in DirAccess.get_directories_at(dir):
		if not sub.begins_with(".") and sub != "addons":
			found.append_array(_test_files(dir.path_join(sub)))
	for file in DirAccess.get_files_at(dir):
		if file.ends_with("_test.gd"):
			found.append(dir.path_join(file))
	return found
```

```gdscript
# tests/structure_test.gd
## The layer guard and the conventions check, over the project's scripts and scenes.
extends RefCounted

const LAYERS: PackedStringArray = ["domain", "usecases", "data", "presentation"]

## The layers a layer may use, as the project-structure table lists them.
const MAY_USE := {
	"domain": ["domain"],
	"usecases": ["domain", "usecases"],
	"data": ["domain", "data"],
	"presentation": ["domain", "usecases", "presentation"],
}

## A script's class_name, with any annotations on its line.
const CLASS_NAME := "(?m)^(?:@\\w+(?:\\([^)\\n]*\\))?[ \\t]+)*class_name\\s+(\\w+)"

func test_layers_use_inward_and_only_presentation_reaches_another_feature() -> String:
	var classes := _class_paths()
	var wrong := PackedStringArray()
	for path in _files("res://", ["gd", "tscn", "tres"]):
		var from := _place(path)
		if from.is_empty():
			continue  # main.gd, main.tscn, tests/
		var source := _split(FileAccess.get_file_as_string(path), path.ends_with(".gd"))
		var used := {}
		for word in RegEx.create_from_string("\\b[A-Z]\\w*").search_all(source.code):
			if classes.has(word.get_string()) and classes[word.get_string()] != path:
				used[classes[word.get_string()]] = word.get_string()
		for text: String in source.strings:
			# A scene carries a uid beside each path; a script's uid hides its target.
			if text.begins_with("uid://") and path.ends_with(".gd"):
				wrong.append("%s: names %s; start the path at res://" % [path, text])
			elif text.ends_with(".gd") or text.ends_with(".tscn") or text.ends_with(".tres"):
				if not text.begins_with("res://"):
					wrong.append("%s: names %s; start the path at res://" % [path, text])
				used[text] = text
		for target: String in used:
			var to := _place(target)
			if from.layer == "domain" and target.begins_with("res://addons/"):
				wrong.append("%s: uses %s; domain uses only the engine" % [path, used[target]])
			if to.is_empty():
				continue
			# Within a feature or into shared/, the layer table; into another
			# feature, only presentation/, and only its usecases/ and domain/.
			var allowed: bool = MAY_USE[from.layer].has(to.layer) and (
				to.feature == from.feature
				or to.feature == "shared"
				or from.layer == "presentation" and from.feature != "shared" and to.layer in ["usecases", "domain"]
			)
			# By class name or by path, the file is what counts.
			if to.layer == "usecases" and target.ends_with("_use_case.gd") and path != target.get_basename() + "_test.gd":
				var interface := target.get_file().trim_suffix("_use_case.gd").to_pascal_case()
				wrong.append("%s: names %s; hold its interface, %s" % [path, used[target], interface])
				continue
			if not allowed:
				wrong.append("%s: may not use %s, in %s/%s" % [path, used[target], to.feature, to.layer])
	return "\n".join(wrong)

func test_each_use_case_is_one_class_beside_its_interface_and_its_one_public_method_is_execute() -> String:
	var classes := _class_paths()
	var public := RegEx.create_from_string("(?m)^((?:@\\w+(?:\\([^)\\n]*\\))?\\s+)*)(?:static\\s+)?func\\s+([a-zA-Z]\\w*)")
	# An inner class is data: a method of its own would make it a second use case.
	var inner := RegEx.create_from_string("(?m)^[ \\t]+(?:(?:@\\w+(?:\\([^)\\n]*\\))?|static)[ \\t]+)*func\\s+[a-zA-Z]")
	var wrong := PackedStringArray()
	for path in _files("res://", ["gd"]):
		if _place(path).get("layer") != "usecases" or path.ends_with("_test.gd"):
			continue
		var code: String = _split(FileAccess.get_file_as_string(path), true).code
		var name := RegEx.create_from_string(CLASS_NAME).search(code)
		var methods := PackedStringArray()
		var abstract := true
		for found in public.search_all(code):
			methods.append(found.get_string(2))
			abstract = abstract and found.get_string(1).contains("@abstract")
		# place_order_use_case.gd → PlaceOrderUseCase, which extends PlaceOrder,
		# the @abstract class in place_order.gd beside it.
		var stem := path.get_file().get_basename()
		var interface := stem.trim_suffix("_use_case").to_pascal_case()
		var expected := stem.to_pascal_case()
		var beside := path.get_base_dir().path_join(stem.trim_suffix("_use_case") + ".gd")
		if stem.ends_with("_use_case"):
			var extends_ok := RegEx.create_from_string("(?m)^extends\\s+" + interface + "\\s*$").search(code) != null
			if classes.get(interface) != beside or not extends_ok:
				wrong.append("%s: expected %s to extend %s, the interface in %s" % [path, expected, interface, beside])
		else:
			beside = path.get_base_dir().path_join(stem + "_use_case.gd")
			if not code.contains("@abstract") or not abstract or not FileAccess.file_exists(beside):
				wrong.append("%s: expected the @abstract interface %s, with %sUseCase in %s" % [path, expected, expected, beside])
		if name == null or name.get_string(1) != expected or methods != PackedStringArray(["execute"]) or inner.search(code):
			wrong.append("%s: expected one class %s whose one public method is execute" % [path, expected])
	return "\n".join(wrong)

func test_own_code_is_called_through_its_class_never_bound_by_name() -> String:
	var classes := _class_paths()
	var preload_by_name := RegEx.create_from_string(
		"(?m)^\\s*(?:(?:@\\w+(?:\\([^)\\n]*\\))?|static)\\s+)*(?:const|var)\\s+([a-z_]\\w*)\\b[^=\\n]*=\\s*(?:pre)?load\\(\"gd\""
	)
	var function_by_name := RegEx.create_from_string(
		"(?m)^\\s*(?:(?:@\\w+(?:\\([^)\\n]*\\))?|static)\\s+)*(?:const|var)\\s+\\w+\\b[^=\\n]*=\\s*([A-Z]\\w*)\\.([a-z_]\\w*)\\s*$"
	)
	var wrong := PackedStringArray()
	for path in _files("res://", ["gd"]):
		var code: String = _split(FileAccess.get_file_as_string(path), true).code
		for found in preload_by_name.search_all(code):
			wrong.append("%s: binds a script to %s; give it a class_name" % [path, found.get_string(1)])
		for found in function_by_name.search_all(code):
			if classes.has(found.get_string(1)):
				wrong.append("%s: binds %s by name; call it through its class" % [path, found.get_string().strip_edges()])
	return "\n".join(wrong)

## Feature and layer of a res:// path, or {} outside the layers.
func _place(path: String) -> Dictionary:
	var parts := path.trim_prefix("res://").split("/")
	if parts.size() < 3 or not parts[1] in LAYERS:
		return {}
	return {"feature": parts[0], "layer": parts[1]}

## Every class_name in the project, addons included → its script's path.
func _class_paths() -> Dictionary:
	var found := {}
	for path in _files("res://", ["gd"], true):
		var name := RegEx.create_from_string(CLASS_NAME).search(FileAccess.get_file_as_string(path))
		if name:
			found[name.get_string(1)] = path
	return found

## A script's code with its comments and strings taken out, and its strings.
## A script path leaves "gd" behind, so a binding of one can be told apart.
func _split(text: String, is_script: bool) -> Dictionary:
	var code := ""
	var strings := PackedStringArray()
	var i := 0
	while i < text.length():
		var c := text[i]
		if is_script and c == "#":
			while i < text.length() and text[i] != "\n":
				i += 1
			continue
		if c == "\"" or c == "'":
			var end := i + 1
			while end < text.length() and text[end] != c and text[end] != "\n":
				end += 2 if text[end] == "\\" else 1
			strings.append(text.substr(i + 1, end - i - 1))
			code += "\"gd\"" if strings[-1].ends_with(".gd") else "\"\""
			i = end + 1
			continue
		code += c
		i += 1
	return {"code": code, "strings": strings}

func _files(dir: String, extensions: PackedStringArray, with_addons := false) -> PackedStringArray:
	var found := PackedStringArray()
	for sub in DirAccess.get_directories_at(dir):
		if not sub.begins_with(".") and (with_addons or sub != "addons"):
			found.append_array(_files(dir.path_join(sub), extensions, with_addons))
	for file in DirAccess.get_files_at(dir):
		if file.get_extension() in extensions:
			found.append(dir.path_join(file))
	return found
```

## The structure block

The files outside the layers, in the ADR's `structure` block:

```text
package orders-game/
allow orders-game/project.godot project file
allow orders-game/main.tscn main scene
allow orders-game/main.gd composition root
allow orders-game/main.gd.uid composition root's uid
allow orders-game/tests/** the test runner, the layer guard and the conventions check
```

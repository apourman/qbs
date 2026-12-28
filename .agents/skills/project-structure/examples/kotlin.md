# Example: one feature, end to end, in Kotlin

One package, `orders-app/`, a Gradle project on the JVM. Its feature root is
`src/main/kotlin/com/example/ordersapp/`, and it has one feature, `orders/`.
The composition root is `OrdersApp.kt`, which holds `main`. The tests sit in
`src/test/kotlin/` at the same paths. The guard is Konsist, which reads
Kotlin source, so it also runs the conventions check. Every example in
[the index](README.md) has these files, roles and names; this one spells
them in Kotlin.

**Android.** The feature root is `app/src/main/kotlin/<namespace>/` and the
composition root is the `Application` class in `:app`; the files below stay
the same. A large app may give each feature its own `:feature:<name>`
module, and then the Gradle module dependencies are part of the guard: keep
them within the layer table.

```text
orders-app/
  settings.gradle.kts
  build.gradle.kts
  src/main/kotlin/com/example/ordersapp/
    OrdersApp.kt                              composition root
    orders/
      domain/Order.kt                         entity and its rule
      domain/OrderStore.kt                    repository interface
      domain/Receipts.kt                      interface for sending receipts
      usecases/PlaceOrderUseCase.kt           PlaceOrderUseCase: steps around a rule
      usecases/GetOrderUseCase.kt             GetOrderUseCase: a pass-through
      data/SqlOrderStore.kt                   implements OrderStore
      data/MailReceipts.kt                    implements Receipts
      presentation/OrdersRoutes.kt            a way in
  src/test/kotlin/com/example/ordersapp/
    orders/usecases/PlaceOrderUseCaseTest.kt  PlaceOrderUseCase's test, over fakes
    LayerTest.kt                              the layer guard
    ConventionsTest.kt                        the use-case shape and qualified-call check
```

```kotlin
// build.gradle.kts
plugins {
    kotlin("jvm") version "2.2.0"
    kotlin("plugin.serialization") version "2.2.0"
    application
}

repositories {
    mavenCentral()
}

dependencies {
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.9.0")
    implementation("org.postgresql:postgresql:42.7.7")
    testImplementation(kotlin("test"))
    testImplementation("com.lemonappdev:konsist:0.17.3")
}

kotlin {
    jvmToolchain(21)
}

application {
    mainClass = "com.example.ordersapp.OrdersAppKt"
}

tasks.test {
    useJUnitPlatform()
}
```

## domain/

The rule is a function of the entity's companion object, so a caller writes
`Order.refusal(total)`.

```kotlin
// src/main/kotlin/com/example/ordersapp/orders/domain/Order.kt
package com.example.ordersapp.orders.domain

import java.time.Instant

/** Why an order can't be placed. */
enum class Refusal { NO_TOTAL, OVER_LIMIT }

data class Order(val id: String, val email: String, val totalCents: Long, val placedAt: Instant) {
    companion object {
        private const val LIMIT_CENTS = 500_000L

        /** Why an order with this total can't be placed; null when it can. */
        fun refusal(totalCents: Long): Refusal? = when {
            totalCents <= 0 -> Refusal.NO_TOTAL
            totalCents > LIMIT_CENTS -> Refusal.OVER_LIMIT
            else -> null
        }
    }
}
```

```kotlin
// src/main/kotlin/com/example/ordersapp/orders/domain/OrderStore.kt
package com.example.ordersapp.orders.domain

/**
 * The use cases' only way to stored orders. data/ implements it, even with one
 * implementation: the structure requires this interface.
 */
interface OrderStore {
    fun get(id: String): Order?

    fun save(order: Order)
}
```

```kotlin
// src/main/kotlin/com/example/ordersapp/orders/domain/Receipts.kt
package com.example.ordersapp.orders.domain

/** How a customer hears their order was placed. */
fun interface Receipts {
    fun send(order: Order)
}
```

## usecases/

A use case is a class named for it plus `UseCase` that takes its interfaces in its constructor, with
one public method, `execute`. Its input is a data class beside it, and its
result a sealed interface, so the caller must handle a refusal. Its
interface sits beside it too, named for the use case without the suffix
(`PlaceOrder`); every caller holds the interface, and only the composition
root names the class.

```kotlin
// src/main/kotlin/com/example/ordersapp/orders/usecases/PlaceOrderUseCase.kt
package com.example.ordersapp.orders.usecases

import com.example.ordersapp.orders.domain.Order
import com.example.ordersapp.orders.domain.OrderStore
import com.example.ordersapp.orders.domain.Receipts
import com.example.ordersapp.orders.domain.Refusal
import java.time.Instant
import java.util.UUID

data class PlaceOrderInput(val email: String, val totalCents: Long)

sealed interface PlaceOrderResult {
    data class Placed(val order: Order) : PlaceOrderResult

    data class Refused(val reason: Refusal) : PlaceOrderResult
}

interface PlaceOrder {
    fun execute(input: PlaceOrderInput): PlaceOrderResult
}

/** A customer places an order: checked against the order's rule, kept, and a receipt sent. */
class PlaceOrderUseCase(private val orders: OrderStore, private val receipts: Receipts) : PlaceOrder {
    override fun execute(input: PlaceOrderInput): PlaceOrderResult {
        Order.refusal(input.totalCents)?.let { return PlaceOrderResult.Refused(it) }
        val order = Order(UUID.randomUUID().toString(), input.email, input.totalCents, Instant.now())
        orders.save(order)
        receipts.send(order)
        return PlaceOrderResult.Placed(order)
    }
}
```

```kotlin
// src/main/kotlin/com/example/ordersapp/orders/usecases/GetOrderUseCase.kt
package com.example.ordersapp.orders.usecases

import com.example.ordersapp.orders.domain.Order
import com.example.ordersapp.orders.domain.OrderStore

interface GetOrder {
    fun execute(id: String): Order?
}

/** Someone looks up an order. A pass-through, and it stays: presentation never reaches data/. */
class GetOrderUseCase(private val orders: OrderStore) : GetOrder {
    override fun execute(id: String): Order? = orders.get(id)
}
```

```kotlin
// src/test/kotlin/com/example/ordersapp/orders/usecases/PlaceOrderUseCaseTest.kt
package com.example.ordersapp.orders.usecases

import com.example.ordersapp.orders.domain.Order
import com.example.ordersapp.orders.domain.OrderStore
import com.example.ordersapp.orders.domain.Receipts
import com.example.ordersapp.orders.domain.Refusal
import kotlin.test.Test
import kotlin.test.assertEquals

class PlaceOrderUseCaseTest {
    @Test
    fun `an order over the limit is refused, kept nowhere, and sends no receipt`() {
        val saved = mutableListOf<Order>()
        val sent = mutableListOf<Order>()
        val orders = object : OrderStore {
            override fun get(id: String): Order? = null

            override fun save(order: Order) {
                saved += order
            }
        }
        val placeOrder = PlaceOrderUseCase(orders, Receipts { sent += it })

        val result = placeOrder.execute(PlaceOrderInput("ana@example.com", 600_000))

        assertEquals(PlaceOrderResult.Refused(Refusal.OVER_LIMIT), result)
        assertEquals(emptyList(), saved + sent)
    }
}
```

## data/

```kotlin
// src/main/kotlin/com/example/ordersapp/orders/data/SqlOrderStore.kt
package com.example.ordersapp.orders.data

import com.example.ordersapp.orders.domain.Order
import com.example.ordersapp.orders.domain.OrderStore
import java.time.OffsetDateTime
import java.time.ZoneOffset
import javax.sql.DataSource

class SqlOrderStore(private val database: DataSource) : OrderStore {
    override fun get(id: String): Order? =
        database.connection.use { connection ->
            connection.prepareStatement("select order_id, email, total_cents, placed_at from orders where order_id = ?").use { statement ->
                statement.setString(1, id)
                statement.executeQuery().use { row ->
                    // The database's row stays here; the rest of the app sees only Order.
                    if (!row.next()) {
                        null
                    } else {
                        Order(
                            id = row.getString("order_id"),
                            email = row.getString("email"),
                            totalCents = row.getLong("total_cents"),
                            placedAt = row.getObject("placed_at", OffsetDateTime::class.java).toInstant(),
                        )
                    }
                }
            }
        }

    override fun save(order: Order) {
        database.connection.use { connection ->
            connection.prepareStatement("insert into orders (order_id, email, total_cents, placed_at) values (?, ?, ?, ?)").use { statement ->
                statement.setString(1, order.id)
                statement.setString(2, order.email)
                statement.setLong(3, order.totalCents)
                statement.setObject(4, order.placedAt.atOffset(ZoneOffset.UTC))
                statement.executeUpdate()
            }
        }
    }
}
```

```kotlin
// src/main/kotlin/com/example/ordersapp/orders/data/MailReceipts.kt
package com.example.ordersapp.orders.data

import com.example.ordersapp.orders.domain.Order
import com.example.ordersapp.orders.domain.Receipts
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

// The mail API's body stays here.
@Serializable
private data class MailBody(val to: String, val subject: String, val text: String)

class MailReceipts(private val http: HttpClient, private val url: URI) : Receipts {
    override fun send(order: Order) {
        val total = "%d.%02d".format(order.totalCents / 100, order.totalCents % 100)
        val body = Json.encodeToString(MailBody.serializer(), MailBody(order.email, "Order ${order.id}", "Total: $total"))
        val request = HttpRequest.newBuilder(url)
            .header("Content-Type", "application/json")
            .POST(HttpRequest.BodyPublishers.ofString(body))
            .build()
        val response = http.send(request, HttpResponse.BodyHandlers.discarding())
        check(response.statusCode() / 100 == 2) { "mail API answered ${response.statusCode()}" }
    }
}
```

## presentation/

The routes are the JDK's `HttpHandler`. A request body is never the use
case's input, and an `Order` is never the response.

```kotlin
// src/main/kotlin/com/example/ordersapp/orders/presentation/OrdersRoutes.kt
package com.example.ordersapp.orders.presentation

import com.example.ordersapp.orders.domain.Order
import com.example.ordersapp.orders.domain.Refusal
import com.example.ordersapp.orders.usecases.GetOrder
import com.example.ordersapp.orders.usecases.PlaceOrder
import com.example.ordersapp.orders.usecases.PlaceOrderInput
import com.example.ordersapp.orders.usecases.PlaceOrderResult
import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpHandler
import java.math.BigDecimal
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

// The API's shapes stay here.
@Serializable
private data class PlaceOrderBody(val email: String? = null, val total: String? = null)

@Serializable
private data class OrderView(val id: String, val email: String, val total: String, val placedAt: String)

@Serializable
private data class Problem(val error: String)

private class Reply(val status: Int, val json: String)

private val totalPattern = Regex("""\d+(\.\d{1,2})?""")

private fun view(order: Order) = OrderView(
    id = order.id,
    email = order.email,
    total = "%d.%02d".format(order.totalCents / 100, order.totalCents % 100),
    placedAt = order.placedAt.toString(),
)

private fun found(status: Int, order: Order) = Reply(status, Json.encodeToString(OrderView.serializer(), view(order)))

private fun problem(status: Int, error: String) = Reply(status, Json.encodeToString(Problem.serializer(), Problem(error)))

private fun code(reason: Refusal) = when (reason) {
    Refusal.NO_TOTAL -> "no-total"
    Refusal.OVER_LIMIT -> "over-limit"
}

class OrdersRoutes(private val placeOrder: PlaceOrder, private val getOrder: GetOrder) : HttpHandler {
    private fun place(body: PlaceOrderBody?): Reply {
        val email = body?.email
        val total = body?.total
        if (email == null || total == null || !totalPattern.matches(total)) {
            return problem(400, "email and total (like 12.50) are required")
        }
        val totalCents = BigDecimal(total).movePointRight(2).longValueExact()
        return when (val result = placeOrder.execute(PlaceOrderInput(email, totalCents))) {
            is PlaceOrderResult.Placed -> found(201, result.order)
            is PlaceOrderResult.Refused -> problem(422, code(result.reason))
        }
    }

    private fun get(id: String): Reply = getOrder.execute(id)?.let { found(200, it) } ?: problem(404, "no such order")

    override fun handle(exchange: HttpExchange) {
        val path = exchange.requestURI.path
        val reply = when {
            exchange.requestMethod == "POST" && path == "/orders" -> place(
                try {
                    Json.decodeFromString(PlaceOrderBody.serializer(), exchange.requestBody.readAllBytes().decodeToString())
                } catch (e: IllegalArgumentException) {
                    null
                },
            )
            exchange.requestMethod == "GET" && path.startsWith("/orders/") -> get(path.removePrefix("/orders/"))
            else -> problem(404, "no such route")
        }
        val bytes = reply.json.encodeToByteArray()
        exchange.responseHeaders.set("Content-Type", "application/json")
        exchange.sendResponseHeaders(reply.status, bytes.size.toLong())
        exchange.responseBody.use { it.write(bytes) }
    }
}
```

## The composition root

```kotlin
// src/main/kotlin/com/example/ordersapp/OrdersApp.kt
package com.example.ordersapp

import com.example.ordersapp.orders.data.MailReceipts
import com.example.ordersapp.orders.data.SqlOrderStore
import com.example.ordersapp.orders.presentation.OrdersRoutes
import com.example.ordersapp.orders.usecases.GetOrderUseCase
import com.example.ordersapp.orders.usecases.PlaceOrderUseCase
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.net.URI
import java.net.http.HttpClient
import org.postgresql.ds.PGSimpleDataSource

/** The composition root: the one place that knows every layer. */
fun main() {
    val mailUrl = System.getenv("MAIL_URL") ?: error("MAIL_URL is not set")
    val database = PGSimpleDataSource().apply { setUrl(System.getenv("DATABASE_URL")) }

    val orders = SqlOrderStore(database)
    val receipts = MailReceipts(HttpClient.newHttpClient(), URI.create(mailUrl))
    val routes = OrdersRoutes(PlaceOrderUseCase(orders, receipts), GetOrderUseCase(orders))

    val server = HttpServer.create(InetSocketAddress(8080), 0)
    server.createContext("/orders", routes)
    server.start()
}
```

## The guard

Konsist reads each file's imports and checks them against the layer table
and the two rules between features, so a new feature is guarded as soon as
its package exists. `domain/` imports only `java.` and `kotlin.` and the
app's own packages. `gradle test` runs it with the other tests.

```kotlin
// src/test/kotlin/com/example/ordersapp/LayerTest.kt
package com.example.ordersapp

import com.lemonappdev.konsist.api.Konsist
import com.lemonappdev.konsist.api.verify.assertTrue
import kotlin.test.Test

const val ROOT = "com.example.ordersapp"

private val layers = listOf("domain", "usecases", "data", "presentation")

private val mayImport = mapOf(
    "domain" to listOf("domain"),
    "usecases" to listOf("domain", "usecases"),
    "data" to listOf("domain", "data"),
    "presentation" to listOf("domain", "usecases", "presentation"),
)

/** The feature and layer a package or import names: ROOT.feature.layer…, or null. */
private fun place(name: String?): Pair<String, String>? {
    val parts = name?.removePrefix("$ROOT.")?.takeIf { it != name }?.split(".") ?: return null
    return if (parts.size > 1 && parts[1] in layers) parts[0] to parts[1] else null
}

private fun allowed(from: Pair<String, String>, to: Pair<String, String>): Boolean {
    val (feature, layer) = from
    val (toFeature, toLayer) = to
    return toLayer in mayImport.getValue(layer) &&
        (toFeature == feature || feature != "shared" &&
            (toFeature == "shared" || layer == "presentation" && toLayer in listOf("usecases", "domain")))
}

class LayerTest {
    private val layered = Konsist.scopeFromProduction().files.filter { place(it.packagee?.name) != null }

    @Test
    fun `layers import inward and features meet only in presentation`() {
        layered.assertTrue { file ->
            val from = place(file.packagee?.name)!!
            file.imports.all { import -> place(import.name)?.let { allowed(from, it) } ?: true }
        }
    }

    @Test
    fun `domain uses only the standard library`() {
        layered.filter { place(it.packagee?.name)?.second == "domain" }.assertTrue { file ->
            file.imports.all { import -> listOf("java.", "kotlin.", "$ROOT.").any { import.name.startsWith(it) } }
        }
    }
}
```

## The conventions check

It fails when a file in `usecases/` is not one class named for the file, ending
in `UseCase` (data classes and a sealed result beside it are fine), that
implements the one interface beside it, named for the file without the
suffix, and whose one public function is `execute`, or when an import of the app's own code ends in a
lowercase name or `*`.

```kotlin
// src/test/kotlin/com/example/ordersapp/ConventionsTest.kt
package com.example.ordersapp

import com.lemonappdev.konsist.api.Konsist
import com.lemonappdev.konsist.api.verify.assertFalse
import com.lemonappdev.konsist.api.verify.assertTrue
import kotlin.test.Test

class ConventionsTest {
    @Test
    fun `each file in usecases is one use case whose one public function is execute`() {
        Konsist.scopeFromProduction().files
            .filter { it.packagee?.name?.endsWith(".usecases") == true }
            .assertTrue { file ->
                val classes = file.classes(includeNested = false).filterNot { it.hasDataModifier }
                val interfaces = file.interfaces(includeNested = false).filterNot { it.hasSealedModifier }
                val methods = classes.singleOrNull()?.functions()?.filter { it.hasPublicOrDefaultModifier }?.map { it.name }
                val port = file.name.removeSuffix("UseCase")
                file.functions(includeNested = false).isEmpty() &&
                    classes.map { it.name } == listOf(file.name) &&
                    file.name.endsWith("UseCase") &&
                    interfaces.map { it.name } == listOf(port) &&
                    classes.single().hasParentWithName(port) &&
                    methods == listOf("execute")
            }
    }

    @Test
    fun `the app's own functions are called through their class, never imported by name`() {
        Konsist.scopeFromProject().imports
            .filter { it.name.startsWith("$ROOT.") }
            .assertFalse { it.isWildcard || it.name.substringAfterLast('.').first().isLowerCase() }
    }
}
```

## The structure block

The files outside the layers, in the ADR's `structure` block:

```text
package orders-app/ orders-app/src/main/kotlin/com/example/ordersapp/
allow orders-app/README.md package README
allow orders-app/*.gradle.kts build files
allow orders-app/gradlew* Gradle wrapper
allow orders-app/gradle/** Gradle wrapper
allow orders-app/src/main/kotlin/com/example/ordersapp/OrdersApp.kt composition root
allow orders-app/src/test/** the tests, the layer guard and the conventions check
```

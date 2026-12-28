# Example: one feature, end to end, in Java

One package, `orders-app/`, a Gradle project. Its feature root is
`src/main/java/com/example/ordersapp/`, and it has one feature, `orders/`.
The composition root is the application class, `OrdersApp.java`. The tests
sit in `src/test/java/` at the same paths. The guard is ArchUnit. Every
example in [the index](README.md) has these files, roles and names; this one
spells them in Java.

```text
orders-app/
  settings.gradle.kts
  build.gradle.kts
  src/main/java/com/example/ordersapp/
    OrdersApp.java                              composition root
    orders/
      domain/Order.java                         entity and its rule
      domain/OrderStore.java                    repository interface
      domain/Receipts.java                      interface for sending receipts
      usecases/PlaceOrder.java                  PlaceOrderUseCase's interface, input and result
      usecases/PlaceOrderUseCase.java           PlaceOrderUseCase: steps around a rule
      usecases/GetOrder.java                    GetOrderUseCase's interface
      usecases/GetOrderUseCase.java             GetOrderUseCase: a pass-through
      data/SqlOrderStore.java                   implements OrderStore
      data/MailReceipts.java                    implements Receipts
      presentation/OrdersRoutes.java            a way in
  src/test/java/com/example/ordersapp/
    orders/usecases/PlaceOrderUseCaseTest.java  PlaceOrderUseCase's test, over fakes
    LayerTest.java                              the layer guard
    ConventionsTest.java                        the use-case shape and qualified-call check
```

```kotlin
// build.gradle.kts
plugins {
    application
}

repositories {
    mavenCentral()
}

dependencies {
    implementation("com.fasterxml.jackson.core:jackson-databind:2.19.2")
    implementation("org.postgresql:postgresql:42.7.7")
    testImplementation("org.junit.jupiter:junit-jupiter:5.13.4")
    testImplementation("com.tngtech.archunit:archunit-junit5:1.4.1")
    testRuntimeOnly("org.junit.platform:junit-platform-launcher")
}

java {
    toolchain {
        languageVersion = JavaLanguageVersion.of(21)
    }
}

application {
    mainClass = "com.example.ordersapp.OrdersApp"
}

tasks.test {
    useJUnitPlatform()
}
```

## domain/

The rule is a static method of its entity, so a caller writes
`Order.refusal(total)`. Java allows one public type per file, so `Refusal`
is nested in `Order`.

```java
// src/main/java/com/example/ordersapp/orders/domain/Order.java
package com.example.ordersapp.orders.domain;

import java.time.Instant;
import java.util.Optional;

public record Order(String id, String email, long totalCents, Instant placedAt) {

    /** Why an order can't be placed. */
    public enum Refusal { NO_TOTAL, OVER_LIMIT }

    private static final long LIMIT_CENTS = 500_000;

    /** Why an order with this total can't be placed; empty when it can. */
    public static Optional<Refusal> refusal(long totalCents) {
        if (totalCents <= 0) return Optional.of(Refusal.NO_TOTAL);
        if (totalCents > LIMIT_CENTS) return Optional.of(Refusal.OVER_LIMIT);
        return Optional.empty();
    }
}
```

```java
// src/main/java/com/example/ordersapp/orders/domain/OrderStore.java
package com.example.ordersapp.orders.domain;

import java.util.Optional;

/**
 * The use cases' only way to stored orders. data/ implements it, even with one
 * implementation: the structure requires this interface.
 */
public interface OrderStore {
    Optional<Order> get(String id);

    void save(Order order);
}
```

```java
// src/main/java/com/example/ordersapp/orders/domain/Receipts.java
package com.example.ordersapp.orders.domain;

/** How a customer hears their order was placed. */
public interface Receipts {
    void send(Order order);
}
```

## usecases/

A use case is a final class that takes its interfaces in its constructor,
with one public method, `execute`, which implements its interface, named for
the use case without the suffix (`PlaceOrder`). Every caller holds the
interface, and only the composition root names the class. A Java file holds
one public type, so the interface takes its own file beside the class, with
the input and result nested in it; the result is a sealed interface, so the
caller must handle a refusal.

```java
// src/main/java/com/example/ordersapp/orders/usecases/PlaceOrder.java
package com.example.ordersapp.orders.usecases;

import com.example.ordersapp.orders.domain.Order;

/** What callers hold: the composition root alone names PlaceOrderUseCase. */
public interface PlaceOrder {
    record Input(String email, long totalCents) {}

    sealed interface Result {
        record Placed(Order order) implements Result {}

        record Refused(Order.Refusal reason) implements Result {}
    }

    Result execute(Input input);
}
```

```java
// src/main/java/com/example/ordersapp/orders/usecases/PlaceOrderUseCase.java
package com.example.ordersapp.orders.usecases;

import com.example.ordersapp.orders.domain.Order;
import com.example.ordersapp.orders.domain.OrderStore;
import com.example.ordersapp.orders.domain.Receipts;
import java.time.Instant;
import java.util.UUID;

/** A customer places an order: checked against the order's rule, kept, and a receipt sent. */
public final class PlaceOrderUseCase implements PlaceOrder {
    private final OrderStore orders;
    private final Receipts receipts;

    public PlaceOrderUseCase(OrderStore orders, Receipts receipts) {
        this.orders = orders;
        this.receipts = receipts;
    }

    @Override
    public Result execute(Input input) {
        var reason = Order.refusal(input.totalCents());
        if (reason.isPresent()) return new Result.Refused(reason.get());
        var order = new Order(UUID.randomUUID().toString(), input.email(), input.totalCents(), Instant.now());
        orders.save(order);
        receipts.send(order);
        return new Result.Placed(order);
    }
}
```

```java
// src/main/java/com/example/ordersapp/orders/usecases/GetOrder.java
package com.example.ordersapp.orders.usecases;

import com.example.ordersapp.orders.domain.Order;
import java.util.Optional;

public interface GetOrder {
    Optional<Order> execute(String id);
}
```

```java
// src/main/java/com/example/ordersapp/orders/usecases/GetOrderUseCase.java
package com.example.ordersapp.orders.usecases;

import com.example.ordersapp.orders.domain.Order;
import com.example.ordersapp.orders.domain.OrderStore;
import java.util.Optional;

/** Someone looks up an order. A pass-through, and it stays: presentation never reaches data/. */
public final class GetOrderUseCase implements GetOrder {
    private final OrderStore orders;

    public GetOrderUseCase(OrderStore orders) {
        this.orders = orders;
    }

    @Override
    public Optional<Order> execute(String id) {
        return orders.get(id);
    }
}
```

```java
// src/test/java/com/example/ordersapp/orders/usecases/PlaceOrderUseCaseTest.java
package com.example.ordersapp.orders.usecases;

import static org.junit.jupiter.api.Assertions.assertEquals;

import com.example.ordersapp.orders.domain.Order;
import com.example.ordersapp.orders.domain.OrderStore;
import com.example.ordersapp.orders.domain.Receipts;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import org.junit.jupiter.api.Test;

class PlaceOrderUseCaseTest {
    @Test
    void anOrderOverTheLimitIsRefusedKeptNowhereAndSendsNoReceipt() {
        var saved = new ArrayList<Order>();
        var sent = new ArrayList<Order>();
        var orders = new OrderStore() {
            public Optional<Order> get(String id) { return Optional.empty(); }
            public void save(Order order) { saved.add(order); }
        };
        Receipts receipts = sent::add;
        var placeOrder = new PlaceOrderUseCase(orders, receipts);

        var result = placeOrder.execute(new PlaceOrder.Input("ana@example.com", 600_000));

        assertEquals(new PlaceOrder.Result.Refused(Order.Refusal.OVER_LIMIT), result);
        assertEquals(List.of(), saved);
        assertEquals(List.of(), sent);
    }
}
```

## data/

A checked exception becomes an unchecked one here: a failure nobody expects.

```java
// src/main/java/com/example/ordersapp/orders/data/SqlOrderStore.java
package com.example.ordersapp.orders.data;

import com.example.ordersapp.orders.domain.Order;
import com.example.ordersapp.orders.domain.OrderStore;
import java.sql.SQLException;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.Optional;
import javax.sql.DataSource;

public final class SqlOrderStore implements OrderStore {
    private final DataSource database;

    public SqlOrderStore(DataSource database) {
        this.database = database;
    }

    @Override
    public Optional<Order> get(String id) {
        var sql = "select order_id, email, total_cents, placed_at from orders where order_id = ?";
        try (var connection = database.getConnection(); var statement = connection.prepareStatement(sql)) {
            statement.setString(1, id);
            try (var row = statement.executeQuery()) {
                // The database's row stays here; the rest of the app sees only Order.
                return row.next()
                        ? Optional.of(new Order(
                                row.getString("order_id"),
                                row.getString("email"),
                                row.getLong("total_cents"),
                                row.getObject("placed_at", OffsetDateTime.class).toInstant()))
                        : Optional.empty();
            }
        } catch (SQLException e) {
            throw new IllegalStateException("the order could not be read", e);
        }
    }

    @Override
    public void save(Order order) {
        var sql = "insert into orders (order_id, email, total_cents, placed_at) values (?, ?, ?, ?)";
        try (var connection = database.getConnection(); var statement = connection.prepareStatement(sql)) {
            statement.setString(1, order.id());
            statement.setString(2, order.email());
            statement.setLong(3, order.totalCents());
            statement.setObject(4, order.placedAt().atOffset(ZoneOffset.UTC));
            statement.executeUpdate();
        } catch (SQLException e) {
            throw new IllegalStateException("the order could not be saved", e);
        }
    }
}
```

```java
// src/main/java/com/example/ordersapp/orders/data/MailReceipts.java
package com.example.ordersapp.orders.data;

import com.example.ordersapp.orders.domain.Order;
import com.example.ordersapp.orders.domain.Receipts;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;

public final class MailReceipts implements Receipts {
    // The mail API's body stays here.
    private record MailBody(String to, String subject, String text) {}

    private static final ObjectMapper JSON = new ObjectMapper();

    private final HttpClient http;
    private final URI url;

    public MailReceipts(HttpClient http, URI url) {
        this.http = http;
        this.url = url;
    }

    @Override
    public void send(Order order) {
        var total = "%d.%02d".formatted(order.totalCents() / 100, order.totalCents() % 100);
        try {
            var body = JSON.writeValueAsString(new MailBody(order.email(), "Order " + order.id(), "Total: " + total));
            var request = HttpRequest.newBuilder(url)
                    .header("Content-Type", "application/json")
                    .POST(HttpRequest.BodyPublishers.ofString(body))
                    .build();
            var response = http.send(request, HttpResponse.BodyHandlers.discarding());
            if (response.statusCode() / 100 != 2) {
                throw new IllegalStateException("mail API answered " + response.statusCode());
            }
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException(e);
        }
    }
}
```

## presentation/

The routes are the JDK's `HttpHandler`. A request body is never the use
case's input, and an `Order` is never the response.

```java
// src/main/java/com/example/ordersapp/orders/presentation/OrdersRoutes.java
package com.example.ordersapp.orders.presentation;

import com.example.ordersapp.orders.domain.Order;
import com.example.ordersapp.orders.usecases.GetOrder;
import com.example.ordersapp.orders.usecases.PlaceOrder;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpHandler;
import java.io.IOException;
import java.math.BigDecimal;
import java.util.Map;
import java.util.regex.Pattern;

public final class OrdersRoutes implements HttpHandler {
    // The API's shapes stay here.
    private record PlaceOrderBody(String email, String total) {}

    private record OrderView(String id, String email, String total, String placedAt) {}

    private record Reply(int status, Object body) {}

    private static final Pattern TOTAL = Pattern.compile("\\d+(\\.\\d{1,2})?");
    private static final ObjectMapper JSON = new ObjectMapper();

    private final PlaceOrder placeOrder;
    private final GetOrder getOrder;

    public OrdersRoutes(PlaceOrder placeOrder, GetOrder getOrder) {
        this.placeOrder = placeOrder;
        this.getOrder = getOrder;
    }

    private static OrderView view(Order order) {
        var total = "%d.%02d".formatted(order.totalCents() / 100, order.totalCents() % 100);
        return new OrderView(order.id(), order.email(), total, order.placedAt().toString());
    }

    private static String code(Order.Refusal reason) {
        return switch (reason) {
            case NO_TOTAL -> "no-total";
            case OVER_LIMIT -> "over-limit";
        };
    }

    private Reply place(PlaceOrderBody body) {
        if (body == null || body.email() == null || body.total() == null || !TOTAL.matcher(body.total()).matches()) {
            return new Reply(400, Map.of("error", "email and total (like 12.50) are required"));
        }
        var totalCents = new BigDecimal(body.total()).movePointRight(2).longValueExact();
        return switch (placeOrder.execute(new PlaceOrder.Input(body.email(), totalCents))) {
            case PlaceOrder.Result.Placed placed -> new Reply(201, view(placed.order()));
            case PlaceOrder.Result.Refused refused -> new Reply(422, Map.of("error", code(refused.reason())));
        };
    }

    private Reply get(String id) {
        return getOrder.execute(id)
                .map(order -> new Reply(200, view(order)))
                .orElse(new Reply(404, Map.of("error", "no such order")));
    }

    @Override
    public void handle(HttpExchange exchange) throws IOException {
        var method = exchange.getRequestMethod();
        var path = exchange.getRequestURI().getPath();
        Reply reply;
        if (method.equals("POST") && path.equals("/orders")) {
            PlaceOrderBody body;
            try {
                body = JSON.readValue(exchange.getRequestBody(), PlaceOrderBody.class);
            } catch (IOException e) {
                body = null;
            }
            reply = place(body);
        } else if (method.equals("GET") && path.startsWith("/orders/")) {
            reply = get(path.substring("/orders/".length()));
        } else {
            reply = new Reply(404, Map.of("error", "no such route"));
        }
        var bytes = JSON.writeValueAsBytes(reply.body());
        exchange.getResponseHeaders().set("Content-Type", "application/json");
        exchange.sendResponseHeaders(reply.status(), bytes.length);
        try (var out = exchange.getResponseBody()) {
            out.write(bytes);
        }
    }
}
```

## The composition root

```java
// src/main/java/com/example/ordersapp/OrdersApp.java
package com.example.ordersapp;

import com.example.ordersapp.orders.data.MailReceipts;
import com.example.ordersapp.orders.data.SqlOrderStore;
import com.example.ordersapp.orders.presentation.OrdersRoutes;
import com.example.ordersapp.orders.usecases.GetOrderUseCase;
import com.example.ordersapp.orders.usecases.PlaceOrderUseCase;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.URI;
import java.net.http.HttpClient;
import org.postgresql.ds.PGSimpleDataSource;

/** The composition root: the one place that knows every layer. */
public final class OrdersApp {
    public static void main(String[] args) throws IOException {
        var mailUrl = System.getenv("MAIL_URL");
        if (mailUrl == null) throw new IllegalStateException("MAIL_URL is not set");
        var database = new PGSimpleDataSource();
        database.setUrl(System.getenv("DATABASE_URL"));

        var orders = new SqlOrderStore(database);
        var receipts = new MailReceipts(HttpClient.newHttpClient(), URI.create(mailUrl));
        var routes = new OrdersRoutes(new PlaceOrderUseCase(orders, receipts), new GetOrderUseCase(orders));

        var server = HttpServer.create(new InetSocketAddress(8080), 0);
        server.createContext("/orders", routes);
        server.start();
    }
}
```

## The guard

The guard runs one ArchUnit rule per feature and layer, whose forbidden
packages come from the layer table and the two rules between features, so a
new feature is guarded as soon as its package exists. `domain/` depends only
on `java..` and the app's own packages. `gradle test` runs it with the other
tests.

```java
// src/test/java/com/example/ordersapp/LayerTest.java
package com.example.ordersapp;

import static com.tngtech.archunit.lang.syntax.ArchRuleDefinition.classes;
import static com.tngtech.archunit.lang.syntax.ArchRuleDefinition.noClasses;

import com.tngtech.archunit.core.domain.JavaClasses;
import com.tngtech.archunit.core.importer.ClassFileImporter;
import com.tngtech.archunit.core.importer.ImportOption;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

/** The layer guard. Each rule is a row of the project-structure table. */
class LayerTest {
    static final String ROOT = "com.example.ordersapp";
    static final JavaClasses APP = new ClassFileImporter()
            .withImportOption(ImportOption.Predefined.DO_NOT_INCLUDE_TESTS)
            .importPackages(ROOT);

    static final List<String> LAYERS = List.of("domain", "usecases", "data", "presentation");
    static final Map<String, List<String>> MAY_IMPORT = Map.of(
            "domain", List.of("domain"),
            "usecases", List.of("domain", "usecases"),
            "data", List.of("domain", "data"),
            "presentation", List.of("domain", "usecases", "presentation"));

    /** Every feature, shared included, from the packages ROOT.feature.layer. */
    static List<String> features() {
        return APP.stream()
                .map(type -> type.getPackageName())
                .filter(name -> name.startsWith(ROOT + "."))
                .map(name -> name.substring(ROOT.length() + 1).split("\\."))
                .filter(parts -> parts.length > 1 && LAYERS.contains(parts[1]))
                .map(parts -> parts[0])
                .distinct()
                .toList();
    }

    static boolean allowed(String feature, String layer, String toFeature, String toLayer) {
        return MAY_IMPORT.get(layer).contains(toLayer)
                && (toFeature.equals(feature)
                        || !feature.equals("shared")
                                && (toFeature.equals("shared")
                                        || layer.equals("presentation") && List.of("usecases", "domain").contains(toLayer)));
    }

    @Test
    void layersImportInwardAndFeaturesMeetOnlyInPresentation() {
        for (var feature : features()) {
            for (var layer : LAYERS) {
                var forbidden = features().stream()
                        .flatMap(toFeature -> LAYERS.stream()
                                .filter(toLayer -> !allowed(feature, layer, toFeature, toLayer))
                                .map(toLayer -> ROOT + "." + toFeature + "." + toLayer + ".."))
                        .toArray(String[]::new);
                noClasses().that().resideInAPackage(ROOT + "." + feature + "." + layer + "..")
                        .should().dependOnClassesThat().resideInAnyPackage(forbidden)
                        .allowEmptyShould(true)
                        .check(APP);
            }
        }
    }

    @Test
    void domainUsesOnlyTheStandardLibrary() {
        classes().that().resideInAPackage(ROOT + ".*.domain..")
                .should().onlyDependOnClassesThat().resideInAnyPackage("java..", ROOT + "..")
                .allowEmptyShould(true)
                .check(APP);
    }
}
```

## The conventions check

It fails when a type in `usecases/` is not named for its file, when a
class there does not end in `UseCase` or implement the one interface named
for it without the suffix, when an interface there has no such class, or
when either's public methods are not just `execute` (the interface's nested
input and result are fine), or when a file statically imports the app's own
code.

```java
// src/test/java/com/example/ordersapp/ConventionsTest.java
package com.example.ordersapp;

import static com.tngtech.archunit.lang.syntax.ArchRuleDefinition.classes;
import static org.junit.jupiter.api.Assertions.assertEquals;

import com.tngtech.archunit.core.domain.JavaClass;
import com.tngtech.archunit.core.domain.JavaMember;
import com.tngtech.archunit.core.domain.JavaModifier;
import com.tngtech.archunit.core.domain.Source;
import com.tngtech.archunit.lang.ArchCondition;
import com.tngtech.archunit.lang.ConditionEvents;
import com.tngtech.archunit.lang.SimpleConditionEvent;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import org.junit.jupiter.api.Test;

class ConventionsTest {
    static final ArchCondition<JavaClass> ONE_USE_CASE =
            new ArchCondition<>("be a use case or its interface, named for its file, with one public method, execute") {
                @Override
                public void check(JavaClass type, ConditionEvents events) {
                    var file = type.getSource().flatMap(Source::getFileName).orElse("");
                    var name = type.getSimpleName();
                    var methods = type.getMethods().stream()
                            .filter(method -> method.getModifiers().contains(JavaModifier.PUBLIC))
                            .map(JavaMember::getName)
                            .toList();
                    var shaped = type.isInterface()
                            ? LayerTest.APP.contain(type.getName() + "UseCase")
                            : name.endsWith("UseCase")
                                    && type.getRawInterfaces().stream().map(JavaClass::getSimpleName).toList()
                                            .equals(List.of(name.substring(0, name.length() - "UseCase".length())));
                    if (!file.equals(name + ".java") || !shaped || !methods.equals(List.of("execute"))) {
                        events.add(SimpleConditionEvent.violated(type, type.getName() + " in " + file
                                + ": expected an interface and a class named for it plus UseCase that implements it, each named for its file, whose one public method is execute"));
                    }
                }
            };

    @Test
    void eachFileInUsecasesIsOneUseCaseWhoseOnePublicMethodIsExecute() {
        classes().that().resideInAPackage(LayerTest.ROOT + ".*.usecases..").and().areTopLevelClasses()
                .should(ONE_USE_CASE)
                .allowEmptyShould(true)
                .check(LayerTest.APP);
    }

    @Test
    void theAppsOwnMethodsAreCalledThroughTheirTypeNeverStaticallyImported() throws IOException {
        try (var files = Files.walk(Path.of("src"))) {
            var wrong = files.filter(path -> path.toString().endsWith(".java"))
                    .filter(path -> read(path).lines().anyMatch(line -> line.startsWith("import static " + LayerTest.ROOT + ".")))
                    .toList();
            assertEquals(List.of(), wrong);
        }
    }

    private static String read(Path path) {
        try {
            return Files.readString(path);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }
}
```

## The structure block

The files outside the layers, in the ADR's `structure` block:

```text
package orders-app/ orders-app/src/main/java/com/example/ordersapp/
allow orders-app/README.md package README
allow orders-app/*.gradle.kts build files
allow orders-app/gradlew* Gradle wrapper
allow orders-app/gradle/** Gradle wrapper
allow orders-app/src/main/java/com/example/ordersapp/OrdersApp.java composition root
allow orders-app/src/test/** the tests, the layer guard and the conventions check
```

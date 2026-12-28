# Example: one feature, end to end, in C#

One package, `orders-app/`, an ASP.NET Core project, `OrdersApp.csproj`. Its
feature root is the project directory, and it has one feature, `Orders/`,
with C#'s spelling of the layers: `Domain/`, `UseCases/`, `Data/`,
`Presentation/`. The composition root is `Program.cs`. The tests are a
project of their own in `Tests/`, which the app's project leaves out of its
build. The guard is NetArchTest. Every example in [the index](README.md) has
these files, roles and names; this one spells them in C#.

```text
orders-app/
  OrdersApp.csproj
  Program.cs                                   composition root
  Orders/
    Domain/Order.cs                            entity and its rule
    Domain/IOrderStore.cs                      repository interface
    Domain/IReceipts.cs                        interface for sending receipts
    UseCases/PlaceOrderUseCase.cs              PlaceOrderUseCase: steps around a rule
    UseCases/GetOrderUseCase.cs                GetOrderUseCase: a pass-through
    Data/SqlOrderStore.cs                      implements IOrderStore
    Data/MailReceipts.cs                       implements IReceipts
    Presentation/OrdersRoutes.cs               a way in
  Tests/
    OrdersApp.Tests.csproj
    Orders/UseCases/PlaceOrderUseCaseTests.cs  PlaceOrderUseCase's test, over fakes
    LayerTests.cs                              the layer guard
    ConventionsTests.cs                        the use-case shape and qualified-call check
```

```xml
<!-- OrdersApp.csproj -->
<Project Sdk="Microsoft.NET.Sdk.Web">
  <PropertyGroup>
    <TargetFramework>net10.0</TargetFramework>
    <Nullable>enable</Nullable>
    <ImplicitUsings>enable</ImplicitUsings>
    <RootNamespace>OrdersApp</RootNamespace>
  </PropertyGroup>
  <ItemGroup>
    <!-- The tests are a project of their own. -->
    <Compile Remove="Tests/**" />
    <Content Remove="Tests/**" />
    <None Remove="Tests/**" />
  </ItemGroup>
  <ItemGroup>
    <PackageReference Include="Npgsql" Version="9.0.4" />
  </ItemGroup>
</Project>
```

## Domain/

The rule is a static method of its entity, so a caller writes
`Order.RefusalFor(total)`.

```csharp
// Orders/Domain/Order.cs
namespace OrdersApp.Orders.Domain;

/// <summary>Why an order can't be placed.</summary>
public enum Refusal { NoTotal, OverLimit }

public sealed record Order(string Id, string Email, long TotalCents, DateTimeOffset PlacedAt)
{
    const long LimitCents = 500_000;

    /// <summary>Why an order with this total can't be placed; null when it can.</summary>
    public static Refusal? RefusalFor(long totalCents) => totalCents switch
    {
        <= 0 => Refusal.NoTotal,
        > LimitCents => Refusal.OverLimit,
        _ => null,
    };
}
```

```csharp
// Orders/Domain/IOrderStore.cs
namespace OrdersApp.Orders.Domain;

/// <summary>
/// The use cases' only way to stored orders. Data/ implements it, even with one
/// implementation: the structure requires this interface.
/// </summary>
public interface IOrderStore
{
    Task<Order?> GetAsync(string id);
    Task SaveAsync(Order order);
}
```

```csharp
// Orders/Domain/IReceipts.cs
namespace OrdersApp.Orders.Domain;

/// <summary>How a customer hears their order was placed.</summary>
public interface IReceipts
{
    Task SendAsync(Order order);
}
```

## UseCases/

A use case is a sealed class whose primary constructor takes its interfaces,
with one public method, `ExecuteAsync`. The input and result are records
beside it; the result is a closed set of records, so the caller must handle
a refusal. Its interface sits beside it too, `I` plus the class's name
(`IPlaceOrderUseCase`); every caller holds the interface, and only the
composition root names the class.

```csharp
// Orders/UseCases/PlaceOrderUseCase.cs
using OrdersApp.Orders.Domain;

namespace OrdersApp.Orders.UseCases;

public sealed record PlaceOrderInput(string Email, long TotalCents);

public abstract record PlaceOrderResult
{
    public sealed record Placed(Order Order) : PlaceOrderResult;
    public sealed record Refused(Refusal Reason) : PlaceOrderResult;
}

public interface IPlaceOrderUseCase
{
    Task<PlaceOrderResult> ExecuteAsync(PlaceOrderInput input);
}

/// <summary>A customer places an order: checked against the order's rule, kept, and a receipt sent.</summary>
public sealed class PlaceOrderUseCase(IOrderStore orders, IReceipts receipts) : IPlaceOrderUseCase
{
    public async Task<PlaceOrderResult> ExecuteAsync(PlaceOrderInput input)
    {
        if (Order.RefusalFor(input.TotalCents) is { } reason)
            return new PlaceOrderResult.Refused(reason);
        var order = new Order(Guid.NewGuid().ToString(), input.Email, input.TotalCents, DateTimeOffset.UtcNow);
        await orders.SaveAsync(order);
        await receipts.SendAsync(order);
        return new PlaceOrderResult.Placed(order);
    }
}
```

```csharp
// Orders/UseCases/GetOrderUseCase.cs
using OrdersApp.Orders.Domain;

namespace OrdersApp.Orders.UseCases;

public interface IGetOrderUseCase
{
    Task<Order?> ExecuteAsync(string id);
}

/// <summary>Someone looks up an order. A pass-through, and it stays: presentation never reaches Data/.</summary>
public sealed class GetOrderUseCase(IOrderStore orders) : IGetOrderUseCase
{
    public Task<Order?> ExecuteAsync(string id) => orders.GetAsync(id);
}
```

The test lives in the test project, at the same path as its use case.

```csharp
// Tests/Orders/UseCases/PlaceOrderUseCaseTests.cs
using OrdersApp.Orders.Domain;
using OrdersApp.Orders.UseCases;
using Xunit;

namespace OrdersApp.Tests.Orders.UseCases;

public class PlaceOrderUseCaseTests
{
    sealed class FakeOrderStore : IOrderStore
    {
        public List<Order> Saved { get; } = [];
        public Task<Order?> GetAsync(string id) => Task.FromResult<Order?>(null);
        public Task SaveAsync(Order order) { Saved.Add(order); return Task.CompletedTask; }
    }

    sealed class FakeReceipts : IReceipts
    {
        public List<Order> Sent { get; } = [];
        public Task SendAsync(Order order) { Sent.Add(order); return Task.CompletedTask; }
    }

    [Fact]
    public async Task AnOrderOverTheLimitIsRefusedKeptNowhereAndSendsNoReceipt()
    {
        var (orders, receipts) = (new FakeOrderStore(), new FakeReceipts());
        var placeOrder = new PlaceOrderUseCase(orders, receipts);

        var result = await placeOrder.ExecuteAsync(new PlaceOrderInput("ana@example.com", 600_000));

        Assert.Equal(new PlaceOrderResult.Refused(Refusal.OverLimit), result);
        Assert.Empty(orders.Saved);
        Assert.Empty(receipts.Sent);
    }
}
```

## Data/

```csharp
// Orders/Data/SqlOrderStore.cs
using Npgsql;
using OrdersApp.Orders.Domain;

namespace OrdersApp.Orders.Data;

public sealed class SqlOrderStore(NpgsqlDataSource db) : IOrderStore
{
    public async Task<Order?> GetAsync(string id)
    {
        await using var command = db.CreateCommand(
            "select order_id, email, total_cents, placed_at from orders where order_id = $1");
        command.Parameters.Add(new NpgsqlParameter { Value = id });
        await using var row = await command.ExecuteReaderAsync();
        // The database's row stays here; the rest of the app sees only Order.
        return await row.ReadAsync()
            ? new Order(row.GetString(0), row.GetString(1), row.GetInt64(2), row.GetFieldValue<DateTimeOffset>(3))
            : null;
    }

    public async Task SaveAsync(Order order)
    {
        await using var command = db.CreateCommand(
            "insert into orders (order_id, email, total_cents, placed_at) values ($1, $2, $3, $4)");
        foreach (var value in new object[] { order.Id, order.Email, order.TotalCents, order.PlacedAt })
            command.Parameters.Add(new NpgsqlParameter { Value = value });
        await command.ExecuteNonQueryAsync();
    }
}
```

```csharp
// Orders/Data/MailReceipts.cs
using System.Net.Http.Json;
using OrdersApp.Orders.Domain;

namespace OrdersApp.Orders.Data;

public sealed class MailReceipts(HttpClient http, Uri url) : IReceipts
{
    // The mail API's body stays here.
    sealed record MailBody(string To, string Subject, string Text);

    public async Task SendAsync(Order order)
    {
        var body = new MailBody(order.Email, $"Order {order.Id}", $"Total: {order.TotalCents / 100}.{order.TotalCents % 100:D2}");
        using var response = await http.PostAsJsonAsync(url, body);
        response.EnsureSuccessStatusCode();
    }
}
```

## Presentation/

The routes map onto ASP.NET Core's minimal APIs. A request body is never the
use case's input, and an `Order` is never the response.

```csharp
// Orders/Presentation/OrdersRoutes.cs
using System.Globalization;
using System.Text.RegularExpressions;
using OrdersApp.Orders.Domain;
using OrdersApp.Orders.UseCases;

namespace OrdersApp.Orders.Presentation;

public sealed partial class OrdersRoutes(IPlaceOrderUseCase placeOrder, IGetOrderUseCase getOrder)
{
    // The API's shapes stay here.
    public sealed record PlaceOrderBody(string? Email, string? Total);
    public sealed record OrderView(string Id, string Email, string Total, DateTimeOffset PlacedAt);

    static OrderView View(Order order) =>
        new(order.Id, order.Email, $"{order.TotalCents / 100}.{order.TotalCents % 100:D2}", order.PlacedAt);

    static string Code(Refusal reason) => reason switch
    {
        Refusal.NoTotal => "no-total",
        Refusal.OverLimit => "over-limit",
        _ => throw new ArgumentOutOfRangeException(nameof(reason)),
    };

    [GeneratedRegex(@"^\d+(\.\d{1,2})?$")]
    private static partial Regex TotalPattern();

    public void Map(IEndpointRouteBuilder app)
    {
        app.MapPost("/orders", Place);
        app.MapGet("/orders/{id}", Get);
    }

    async Task<IResult> Place(PlaceOrderBody body)
    {
        if (body.Email is not { } email || body.Total is not { } total || !TotalPattern().IsMatch(total))
            return Results.BadRequest(new { error = "email and total (like 12.50) are required" });
        var totalCents = (long)(decimal.Parse(total, CultureInfo.InvariantCulture) * 100);
        return await placeOrder.ExecuteAsync(new PlaceOrderInput(email, totalCents)) switch
        {
            PlaceOrderResult.Placed placed => Results.Created($"/orders/{placed.Order.Id}", View(placed.Order)),
            PlaceOrderResult.Refused refused => Results.UnprocessableEntity(new { error = Code(refused.Reason) }),
            var other => throw new InvalidOperationException($"unhandled result {other}"),
        };
    }

    async Task<IResult> Get(string id) =>
        await getOrder.ExecuteAsync(id) is { } order
            ? Results.Ok(View(order))
            : Results.NotFound(new { error = "no such order" });
}
```

## The composition root

```csharp
// Program.cs
using Npgsql;
using OrdersApp.Orders.Data;
using OrdersApp.Orders.Presentation;
using OrdersApp.Orders.UseCases;

// The composition root: the one place that knows every layer.
var builder = WebApplication.CreateBuilder(args);
var mailUrl = builder.Configuration["MAIL_URL"] ?? throw new InvalidOperationException("MAIL_URL is not set");

var orders = new SqlOrderStore(NpgsqlDataSource.Create(builder.Configuration["DATABASE_URL"] ?? ""));
var receipts = new MailReceipts(new HttpClient(), new Uri(mailUrl));
var routes = new OrdersRoutes(new PlaceOrderUseCase(orders, receipts), new GetOrderUseCase(orders));

var app = builder.Build();
routes.Map(app);
app.Run();
```

## The guard

The test project holds the guard, the conventions check and the use cases'
tests. `dotnet test` from the package directory runs them all.

```xml
<!-- Tests/OrdersApp.Tests.csproj -->
<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <TargetFramework>net10.0</TargetFramework>
    <Nullable>enable</Nullable>
    <ImplicitUsings>enable</ImplicitUsings>
    <IsPackable>false</IsPackable>
  </PropertyGroup>
  <ItemGroup>
    <PackageReference Include="Microsoft.NET.Test.Sdk" Version="17.14.1" />
    <PackageReference Include="NetArchTest.Rules" Version="1.3.2" />
    <PackageReference Include="xunit" Version="2.9.3" />
    <PackageReference Include="xunit.runner.visualstudio" Version="3.1.4" />
  </ItemGroup>
  <ItemGroup>
    <ProjectReference Include="../OrdersApp.csproj" />
  </ItemGroup>
</Project>
```

The guard runs one NetArchTest rule per feature and layer, whose forbidden
namespaces come from the layer table and the two rules between features, so
a new feature is guarded as soon as its namespace exists. `Domain/` depends
only on `System` and the app's own namespaces.

```csharp
// Tests/LayerTests.cs
using System.Reflection;
using NetArchTest.Rules;
using OrdersApp.Orders.Domain;
using Xunit;

namespace OrdersApp.Tests;

/// <summary>The layer guard. Each rule is a row of the project-structure table.</summary>
public class LayerTests
{
    static readonly Assembly App = typeof(Order).Assembly;
    static readonly string[] Layers = ["Domain", "UseCases", "Data", "Presentation"];

    static readonly Dictionary<string, string[]> MayImport = new()
    {
        ["Domain"] = ["Domain"],
        ["UseCases"] = ["Domain", "UseCases"],
        ["Data"] = ["Domain", "Data"],
        ["Presentation"] = ["Domain", "UseCases", "Presentation"],
    };

    /// <summary>Every feature, Shared included, from the namespaces OrdersApp.Feature.Layer.</summary>
    static readonly string[] Features = App.GetTypes()
        .Select(type => type.Namespace?.Split('.') ?? [])
        .Where(parts => parts.Length >= 3 && Layers.Contains(parts[2]))
        .Select(parts => parts[1])
        .Distinct()
        .ToArray();

    static bool Allowed(string feature, string layer, string toFeature, string toLayer) =>
        MayImport[layer].Contains(toLayer)
        && (toFeature == feature
            || feature != "Shared"
                && (toFeature == "Shared" || layer == "Presentation" && toLayer is "UseCases" or "Domain"));

    [Fact]
    public void LayersImportInwardAndFeaturesMeetOnlyInPresentation()
    {
        var broken = new List<string>();
        foreach (var feature in Features)
        foreach (var layer in Layers)
        {
            var forbidden = (
                from toFeature in Features
                from toLayer in Layers
                where !Allowed(feature, layer, toFeature, toLayer)
                select $"OrdersApp.{toFeature}.{toLayer}").ToArray();
            var result = Types.InAssembly(App)
                .That().ResideInNamespace($"OrdersApp.{feature}.{layer}")
                .ShouldNot().HaveDependencyOnAny(forbidden)
                .GetResult();
            broken.AddRange(result.FailingTypeNames ?? []);
        }
        Assert.Empty(broken);
    }

    [Fact]
    public void DomainUsesOnlyTheStandardLibrary()
    {
        var result = Types.InAssembly(App)
            .That().ResideInNamespaceMatching(@"^OrdersApp\.\w+\.Domain\b")
            .Should().OnlyHaveDependenciesOn("System", "OrdersApp")
            .GetResult();
        Assert.Empty(result.FailingTypeNames ?? []);
    }
}
```

## The conventions check

NetArchTest checks dependencies, not shapes, so this test sits beside it. It
fails when a file in `UseCases/` is not one class named for the file, ending
in `UseCase` and implementing the one interface beside it, `I` plus its
name, whose one public method is `ExecuteAsync` (records beside it, its
input and result, are fine), or when a file brings in the app's own code with
`using static`.

```csharp
// Tests/ConventionsTests.cs
using System.Runtime.CompilerServices;
using System.Text.RegularExpressions;
using Xunit;

namespace OrdersApp.Tests;

public partial class ConventionsTests
{
    /// <summary>The app's own C# files: the project's, outside Tests/ and the build output.</summary>
    static IEnumerable<string> Sources([CallerFilePath] string here = "")
    {
        var root = Path.GetDirectoryName(Path.GetDirectoryName(here))!;
        return Directory.EnumerateFiles(root, "*.cs", SearchOption.AllDirectories)
            .Where(path => Path.GetRelativePath(root, path).Split(Path.DirectorySeparatorChar)[0] is not ("Tests" or "bin" or "obj"));
    }

    [Fact]
    public void EachFileInUseCasesIsOneUseCaseWhoseOnePublicMethodIsExecuteAsync()
    {
        var wrong = new List<string>();
        foreach (var path in Sources().Where(path => Path.GetFileName(Path.GetDirectoryName(path)) == "UseCases"))
        {
            var name = Path.GetFileNameWithoutExtension(path);
            var code = Comment().Replace(File.ReadAllText(path), "");
            var classes = ClassDeclaration().Matches(code).Select(match => match.Groups[1].Value).ToArray();
            var methods = code.Split('\n')
                .Select(line => line.Trim())
                .Where(line => line.StartsWith("public ") && line.Contains('(') && !TypeDeclaration().IsMatch(line))
                .Select(line => MethodName().Match(line[..line.IndexOf('(')]).Groups[1].Value)
                .ToArray();
            var interfaces = InterfaceDeclaration().Matches(code).Select(match => match.Groups[1].Value).ToArray();
            var implements = Regex.IsMatch(code, $@"\bclass\s+{name}\b[^{{]*:\s*I{name}\b");
            if (classes is not [var only] || only != name || !name.EndsWith("UseCase") || methods is not ["ExecuteAsync"]
                || interfaces is not [var port] || port != "I" + name || !implements)
                wrong.Add($"{path}: expected interface I{name} and one class {name}, ending in UseCase, implementing it, whose one public method is ExecuteAsync");
        }
        Assert.Empty(wrong);
    }

    [Fact]
    public void TheAppsOwnMethodsAreCalledThroughTheirTypeNeverBroughtInWithUsingStatic()
    {
        Assert.DoesNotContain(Sources(), path => UsingStatic().IsMatch(File.ReadAllText(path)));
    }

    [GeneratedRegex(@"//.*")]
    private static partial Regex Comment();

    // A class that is not a record: records beside a use case are its input and result.
    [GeneratedRegex(@"(?<!record\s+)\bclass\s+(\w+)")]
    private static partial Regex ClassDeclaration();

    [GeneratedRegex(@"\binterface\s+(\w+)")]
    private static partial Regex InterfaceDeclaration();

    [GeneratedRegex(@"\b(class|record|struct|interface|enum|delegate)\b")]
    private static partial Regex TypeDeclaration();

    [GeneratedRegex(@"(\w+)\s*(<[^>]*>)?\s*$")]
    private static partial Regex MethodName();

    [GeneratedRegex(@"^\s*(global\s+)?using\s+static\s+OrdersApp\.", RegexOptions.Multiline)]
    private static partial Regex UsingStatic();
}
```

## The structure block

The files outside the layers, in the ADR's `structure` block:

```text
package orders-app/
allow orders-app/README.md package README
allow orders-app/OrdersApp.csproj build file
allow orders-app/Program.cs composition root
allow orders-app/Tests/** the tests, the layer guard and the conventions check
```

# Typed row scanning for GORM Gen

Generate a row binder once per Go model. Keep writing ordinary Gen queries with
dynamic predicates, projections, ordering and limits. Both Gen and GORM can
use these bindings on the configured database.

This is an independent, opt-in extension. It supports Go 1.22 and newer.
The PostgreSQL example is a separate Go module.

## Generate

Install the module in the application that already uses Gen.

```sh
go get github.com/xue-ding-e/gorm-gen-typedscan
```

Pass the same model registry to the two generators. The output package must
be separate from the model packages. Run this from your existing generation
command with the appropriate application import path for `model`.

```go
models := []any{model.Product{}, model.Category{}}
g := gen.NewGenerator(gen.Config{
    OutPath: "internal/query",
    Mode:    gen.WithQueryInterface,
})
g.ApplyBasic(models...)
g.Execute()

if err := generate.WriteFile("internal/query/bindings.gen.go", "query", models...); err != nil {
    return err
}
```

The generator import is
[`github.com/xue-ding-e/gorm-gen-typedscan/generate`](./generate).
Go selectors, including embedded selectors, are resolved from the model.
GORM's active schema supplies database column names. A change to a predicate
or a page size does not require regeneration. Regenerate after changing the
model declarations. See the [working generator](./integration/cmd/generate/main.go).

## Install once

Use a fresh base database during application setup. Install before handing
the handle to concurrent callers. Check the returned error.

```go
stats := new(typedscan.Stats)
plugin := typedscan.New(query.TypedModels()...).WithStats(stats)
if err := db.Use(plugin); err != nil {
    return err
}
```

Import `github.com/xue-ding-e/gorm-gen-typedscan` as `typedscan`.
Instrumentation is optional. A single plugin can collect the definitions
from several generated packages. Register each model once.

Use the normal generated API. Here `q` is the query root supplied to this
operation. Start each new chain from an unfiltered root.

```go
p := q.Product
rows, err := p.WithContext(ctx).
    Select(p.ID, p.Price).
    Where(p.CategoryID.Eq(categoryID), p.ID.Gt(cursor)).
    Order(p.ID.Asc()).
    Limit(32).
    Find()
```

Bind a transaction's query root to its own `tx`. The plugin inherits the
statement's connection pool, context and transaction. It never caches
queries, user parameters, transactions or results.

## What changes at runtime

- The plugin replaces the stock `gorm:query` handler at initialization.
  It refuses to overwrite a custom handler. Install it on a handle whose
  query callback configuration you control. Other before/after callbacks
  keep their places. A copied configuration gets its own binding registry.
- GORM still runs scopes, parses the model, applies query clauses and builds
  SQL with the active dialect. The plugin calls the current connection's
  `QueryContext` once. The binder resolves the returned columns before
  advancing the cursor, then passes typed destinations to `Rows.Scan`.
- The supported destinations are a fresh `*T`, `*[]T` and `*[]*T`.
  Register a named projection separately if it differs from the model.
  The typed path then requires both types to be registered.
- A single schema mapping per destination and registration is retained.
  The plugin resolves projections for each result set. Code size grows with
  model fields. No SQL templates are generated per business query.
- Keep GORM's standard field semantics and regenerate the bindings after
  changing tags or types. Applications that customize schema field setters
  or scan pools should leave those models unregistered.

### Fallback and errors

Unregistered types, pre-populated single-row destinations, joins, preloads,
column remapping, `AfterFind`, custom result bookkeeping and prebuilt SQL
use the stock callback. Unknown or duplicate result columns, serializers,
pointer embeddings and unsupported field types use GORM on the **same**
cursor. A query failure, cancellation or conversion error is returned
without retry. Close errors and row counts are propagated.

`stats.Typed.Load()` and `stats.Fallback.Load()` distinguish scans for
registered models. Each count represents one scan decision, including errors. Dry runs
and queries that fail before opening a cursor cannot demonstrate successful
typed scanning.

The optimization targets model allocation and field assignment during row
mapping. Reflection can still occur in GORM, the driver, `database/sql` and
custom scanners. Measure the deployed driver, database and workload.
Very narrow or network-bound reads can have little benefit.

## Verify

Run unit, generation, concurrency and static checks from this repository.

```sh
go generate .
git diff --exit-code -- internal/fixture/read
go test -race ./...
go vet ./...
```

The integration module pins the upstream Gen and GORM versions. Use an
isolated PostgreSQL database and set `TYPEDSCAN_POSTGRES_DSN` through the
test environment. It needs temporary table privileges. The test opens
dedicated connections, creates session-local tables and releases the
connections on cleanup.

```sh
cd integration
go generate .
go test -race -tags=postgres -v ./...
go test -tags=postgres -run '^$' -bench '^BenchmarkPostgres(Prepared)?$' -benchmem -benchtime=40x .
```

Check that `TestPostgresEquivalent` actually ran. It compares SQL, ordered
parameters, row counts, errors and every returned field. Additional tests
cover result reporting, primary/replica selection, switching physical tables
and transaction rollback. Each equivalence test uses 67 rows. The isolation
test needs three rows with a second table in the same session. The benchmark
uses changing inputs and checks the typed scan count. Compare the four
paths independently. The two baselines use GORM and Gen. The other two
exercise each API with the same generated bindings.

### Reproduce the prepared projection

The optional [alternate module](./integration/optimized.mod) pins an
independent Gen fork with `gen.NewReadQuery` and a corresponding GORM fork.
These replacements apply only to the following commands. Importing the
scanner does not change the application's GORM or Gen version.

Run from `integration` with the same disposable database. Use a standalone
module checkout or set `GOWORK=off`. Generate and compile with the **same**
module file. Regenerate with the default configuration before returning to
the upstream comparison.

```sh
go list -modfile=optimized.mod -m gorm.io/gen gorm.io/gorm
go run -mod=readonly -modfile=optimized.mod ./cmd/generate
go test -mod=readonly -modfile=optimized.mod -tags=postgres,optimized -run '^TestPostgres' -v -count=1 .
go test -mod=readonly -modfile=optimized.mod -tags=postgres,optimized -run '^$' -bench '^BenchmarkPostgresPrepared$' -benchmem -benchtime=40x .
go generate .
```

[The prepared comparison](./integration/prepared_test.go) uses a six-column
projection, an ID lookup and an ordered page of up to 32 rows. Both APIs
prepare the shape once and bind the cursor on each call. Check that
`TestPostgresPrepared` passed, including the missing and soft-deleted rows.
The alternate build also checks consecutive updates with the same primary
key values as their predicates. It starts with a soft-deleted row, checks
the next two row counts, reads both records and rolls back the transaction.
An unset DSN skips the database tests.

Compare `GenTyped` with `GORMTyped` to measure the two APIs on the same
scanner. Compare `Gen` with `GenTyped` to isolate the scanner on Gen.
To compare the complete stacks, check the logged
`reference TestPostgresPrepared` digests in both builds. They must match.
Compare `BenchmarkPostgresPrepared` across builds using that same projection.
The upstream build uses the generated DAO. The alternate build uses
`gen.NewReadQuery` and runs **all four paths** on the pinned GORM fork.
`BenchmarkPostgres` without the `Prepared` suffix reads the entire model.

These short runs check setup and allocations. Measure repeated runs under
controlled load before drawing timing conclusions.

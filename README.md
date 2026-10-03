# protomap-test-golang

A synthetic Go code base for testing [ProtoMap](https://protomap.ai) by [HoundDog.ai](https://hounddog.ai). It is part
of the code of Acme, a fictional company.

The code mixes in, on purpose, what makes static analysis of real code bases hard, and `expected.json` is the answer key
of what a scanner should find in it.

Acme's code is spread over multiple repositories, one per programming language. They were generated together from one
catalog of Acme's APIs. Each owns its own domains and calls the others' services, so it holds copies of the protobuf
files it needs from them, byte for byte as their owners have them. Scan them together to follow calls and data from one
repository to another.

| Repository                                                                         | Language   |
|------------------------------------------------------------------------------------|------------|
| [protomap-test-csharp](https://github.com/hounddogai/protomap-test-csharp)         | C#         |
| **protomap-test-golang** (this one)                                                | Go         |
| [protomap-test-java](https://github.com/hounddogai/protomap-test-java)             | Java       |
| [protomap-test-javascript](https://github.com/hounddogai/protomap-test-javascript) | JavaScript |
| [protomap-test-kotlin](https://github.com/hounddogai/protomap-test-kotlin)         | Kotlin     |
| [protomap-test-python](https://github.com/hounddogai/protomap-test-python)         | Python     |
| [protomap-test-rust](https://github.com/hounddogai/protomap-test-rust)             | Rust       |
| [protomap-test-swift](https://github.com/hounddogai/protomap-test-swift)           | Swift      |
| [protomap-test-typescript](https://github.com/hounddogai/protomap-test-typescript) | TypeScript |

## Repository Layout

One Go module and one deployable: a monolith that serves every service of its domains on one gRPC server.

- `proto/`: the protobuf files of the domains it owns, the shared `acme/common/v1` files, and copies of the files of
  other repositories' services it calls.
- `gen/`: what `protoc-gen-go` and `protoc-gen-go-grpc` generate from them.
- `cmd/monolith`: registers every domain behind an interceptor that checks each call's session with the identity
  service, and starts the domains' event workers. The other commands are batch jobs and the operators' CLI.
- `internal/platform`: the platform team's code: gRPC helpers, interceptors, the client registry, the event bus,
  mappers, caches, and the middleware pipeline.
- `internal/<domain>`: a domain's servers, one file per service, and its store, ports, client wrappers, request
  builders, and workers.

## Build and Run

Build with Go 1.25 or newer:

```sh
GOFLAGS=-mod=mod go build ./...
```

The monolith takes its PostgreSQL database from `DATABASE_URL`, and signs the calls it makes, its session checks
included, with `ACME_SERVICE_TOKEN`, which its replicas share. The other commands call with the bearer token in
`ACME_TOKEN`, for the tenant of their `-tenant` flag.

## Added Code and Benchmark Labels

`tools/grow` (seed 20261116) added ordinary application code to this repository, and 16 programs whose jobs carry rpc
responses to other rpcs through constructs a static analysis cannot resolve. All of it is under `internal/kit/`,
`internal/assortment/`, `internal/storeops/`, `internal/vendorhub/`, `internal/replenishment/`, `internal/marketplace/`,
`internal/pricingops/`, `internal/clienteling/`, `internal/ledgerops/`, `internal/omnichannel/`, `internal/insights/`,
`cmd/ops/`.

- The ordinary code (domain models, validation rules, stores and caches, adjustment engines, reports, workflows, feature
  flags, retries, command-line tools, and unit tests) makes no gRPC calls, so it adds no flows.
- Each planted job reads one rpc's response and hands some of its fields to one or more implementations, each calling
  another rpc. Which implementations run is decidable from the code of the functions on the flow's path. A flow through
  one that runs is in `flows`, with a `pattern` ending in `_real`, or the plain pattern name when every implementation
  runs; one through an implementation that cannot run is in `forbidden_flows`, with the full source and target and a
  pattern ending in `_decoy`.
- `benchmark` in `expected.json` names the generator, its seed, the new patterns, the new code's path and function
  prefixes, and the planted programs' islands. The labels are complete for the new code: every real flow it creates is
  in `flows`, so a flow the scanner reports in the new code that is not there is false.
- New `flows` entries are `known_gap` unless the scanner already finds them. Unlike the other `forbidden_flows`, which
  only name a source, the `_decoy` entries name an endpoint pair; `fixture_coverage.rs`, which reads only their source
  and target kind, lists the ones the scanner reports.

| Pattern | What decides which implementation runs | True | False |
|---|---|---:|---:|
| `direct_call` | nothing: one concrete call, which the scanner finds certain | 65 | 0 |
| `dispatch_closure_map` | a map of closures, one called by a constant key | 82 | 142 |
| `dispatch_filter_loop` | a loop over keyed implementations that skips all but one key | 83 | 159 |
| `dispatch_func_value` | a function value a switch on a constant kind reassigns | 75 | 151 |
| `dispatch_index` | a list of implementations, one taken by a constant index | 78 | 144 |
| `dispatch_registry` | a registry of implementations looked up by a constant key | 119 | 227 |
| `dispatch_runtime` | run-time data, so each implementation may run | 78 | 0 |
| `dispatch_switch` | a selector's switch on a kind its caller passes as a constant | 101 | 196 |
| `fanout_all` | nothing: a loop runs every implementation | 78 | 0 |

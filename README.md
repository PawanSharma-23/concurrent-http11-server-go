# Concurrent HTTP/1.1 Server from Scratch

A small HTTP/1.1 server implemented directly on Go TCP sockets. It includes a request parser, response serializer, routing, bounded worker pool, atomic runtime counters, keep-alive handling, and graceful shutdown on SIGINT/SIGTERM.

## Features

- Uses `net.Listen` / `net.Conn`; does not use Go's `net/http` server.
- Parses HTTP/1.1 request lines, headers, and `Content-Length` bodies.
- Serializes HTTP/1.1 status lines, headers, content length, and response bodies.
- Bounded worker pool with goroutines and a channel-backed connection queue.
- Routes: `GET /`, `GET /health`, `GET /stats`, and `POST /echo`.
- Persistent connections unless the client sends `Connection: close`.
- Atomic counters for total/active connections, requests, errors, and bytes.
- Limits request line, header, and body sizes; rejects unsupported transfer encodings.
- Read/write deadlines and signal-triggered shutdown.

## Requirements

- Go 1.22+

## Run

```bash
go test ./...
go run ./cmd/server
```

The server listens on `:8080` by default. Override it and the worker count with environment variables:

```bash
ADDR=127.0.0.1:9090 WORKERS=128 go run ./cmd/server
```

## Try it

```bash
curl -i http://localhost:8080/
curl -i http://localhost:8080/health
curl -i http://localhost:8080/stats
curl -i -X POST --data 'hello from TCP' http://localhost:8080/echo
```

## Benchmark

Build and run the server in one terminal:

```bash
go build -o bin/server ./cmd/server
./bin/server
```

In another terminal, use `wrk` (install separately) to measure throughput:

```bash
wrk -t4 -c200 -d30s http://127.0.0.1:8080/
```

Record the machine, Go version, `wrk` version, worker count, duration, concurrency, and endpoint with any reported result. Throughput and latency depend on the test environment; no benchmark result is claimed by this repository until measured on your machine.

## Scope and limitations

This is an educational, deliberately small HTTP/1.1 implementation, not a production replacement for `net/http`. It supports `Content-Length` request bodies but not chunked transfer encoding, TLS, HTTP/2, request pipelining guarantees, or the full HTTP specification. Each worker handles one connection at a time; persistent idle connections occupy a worker until the client closes or the idle timeout expires. Review and extend these limits before production use.

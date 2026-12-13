# AnyTLS v0.0.13 loopback baseline

Go 1.26.4, linux/amd64, Intel Core i5-10400, GOMAXPROCS=4.
The client and server run in one process using TCP loopback, verified TLS 1.3,
default padding and the module's pinned sing v0.6.1. The destination is
handled by an in-process echo handler. Each exchange verifies its payload.

Run `make bench`. Values are independent medians of five 500 ms samples.
[Raw go test output](baseline-v0.0.13.txt) is suitable for benchstat.

| Benchmark | µs/op | MB/s | B/op | allocs/op |
|---|---:|---:|---:|---:|
| BenchmarkTLS/Cold-4 | 1866.946 | 0.07 | 118300 | 926 |
| BenchmarkTLS/Reuse-4 | 76.292 | 1.68 | 35828 | 46 |
| BenchmarkTLS/Echo1K-4 | 32.282 | 63.44 | 176 | 4 |
| BenchmarkTLS/Echo64K-4 | 173.022 | 757.55 | 77755 | 15 |
| BenchmarkTLSParallel-4 | 25.330 | 80.85 | 35909 | 46 |

Cold opens a new TLS connection per 64-byte exchange. Reuse opens a new
logical stream on a warmed session, with zero measured TLS dials. Echo
keeps one stream open. Parallel starts with an empty pool and runs 16
workers opening 1 KiB exchanges. All five parallel runs used 16 connections.
Parallel ns/op is reciprocal aggregate throughput, not individual latency.
MB/s counts both directions. Allocations include both peers.

These numbers exclude WAN delay, mobile hardware, xhttp-box routing and
its metadata handling. The consumer also selects a different sing version.
Do not use absolute timings as cross-machine CI thresholds.

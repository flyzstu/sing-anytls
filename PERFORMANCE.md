# v0.0.13-xhttp.2 protocol benchmarks

Compared with v0.0.13-xhttp.1, using the same baseline_test.go and the
[baseline environment](BASELINE.md). Each binary ran five times, in
AB BA AB BA AB order. Each sample used 500 ms per case and GOMAXPROCS=4.
Values are medians. Time changes are relative to the rerun of the old tag.
[Before](bench-xhttp.1.txt) and [after](bench-xhttp.2.txt) contain raw samples.

| Case | Before µs/op | After µs/op | Time change | Before MB/s | After MB/s | B/op | allocs/op |
|---|---:|---:|---:|---:|---:|---:|---:|
| Cold | 1848.025 | 1866.246 | +1.0% | 0.07 | 0.07 | 118315 → 85890 | 926 → 915 |
| Reuse | 75.109 | 67.807 | -9.7% | 1.70 | 1.89 | 35828 → 2412 | 46 → 34 |
| Echo1K | 32.017 | 32.277 | +0.8% | 63.97 | 63.45 | 176 → 48 | 4 → 2 |
| Echo64K | 169.592 | 154.098 | -9.1% | 772.87 | 850.57 | 77751 → 270 | 15 → 9 |
| Parallel | 26.930 | 16.201 | -39.8% | 76.05 | 126.41 | 35991 → 2456 | 46 → 34 |

Parallel measures aggregate work with 16 workers. MB/s includes traffic
in both directions. Parallel ns/op is not request latency. The 1% changes
in cold dial and 1 KiB echo do not establish a speedup.

Both TLS peers run in the same process. The stream WriterTo method reuses
the 32 KiB fallback io.Copy buffer on the echo side. That accounts for
most of the allocation reduction on short streams. Large frame buffers
include space for all split headers, avoiding the previous 64 KiB heap
allocation. Only payload classes up to 128 KiB are pooled. Allocation
traffic does not measure resident memory or network performance off-host.

The protocol still uses one active client stream per session. Wire-level
interop was checked against xhttp.1 in both directions on TCP loopback,
including 65,535, 65,536 and 131,073 byte writes. The TLS benchmarks use
matching versions at each end.

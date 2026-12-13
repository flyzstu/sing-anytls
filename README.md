# sing-anytls

Some TLS Proxy Protocol

- 100% compatible with `anytls-go`

## xhttp-box fork

[flyzstu/sing-anytls](https://github.com/flyzstu/sing-anytls) tracks
[anytls/sing-anytls](https://github.com/anytls/sing-anytls). The baseline
uses upstream v0.0.13 (479cb5bd490a2f4b1b6e8cd82b821afb392a94c8)
without runtime changes. The original module path and GPL-3.0-or-later
license are retained. Fork tags use the form v0.0.13-xhttp.1.

Run `make check` for tests, the race detector and vet. Run `make bench`
on an idle machine and compare against [the baseline](BASELINE.md).
Repeat both revisions on the same machine before drawing conclusions.

For updates, fetch upstream tags, merge the selected upstream revision
on a branch and recheck the public API used by
xhttp-box. Run the compatibility tests in both consumer modules before
updating their version pins. Preserve existing tags and baseline samples.

See [v0.0.13-xhttp.2 measurements](PERFORMANCE.md) for paired samples.
ClientConfig.ClientMetadata now accepts an optional string pointer. A nil
pointer retains the upstream client identifier. A pointer to an empty
string preserves the xhttp-box default.

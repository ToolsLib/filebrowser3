# Download cutoff and Range/resume review

Implementation and local validation completed on 29 November 2026 against `4113fe292bf4c28931bb9cf781f36727e48d6780` (the source of v1.1.0-rc.1), prepared on `codex/fix-download-read-deadline` for v1.1.0-rc.2. The results below record validation before submission and release publication.

## Confirmed defect

`http/request_limits.go` armed a one-minute socket read deadline and normally cleared it only when the response handler returned. Even a bodyless GET passed through an `idleBody` whose EOF did not clear the deadline.

For HTTP/1, Go's server keeps a background read open to detect client disconnects while sending a response. The leftover read deadline expires that read, and `net/http` cancels the request context. The download writer checks cancellation while sending subsequent chunks, stops, and aborts the partial response. A browser therefore gets an incomplete download even though outgoing data has continued to make progress. This is a request-body deadline leaking into the response lifetime, not a file-size cap.

The user reported single-file downloads of about 2–3 GB failing after 60–120 seconds. A local reproduction using the actual one-minute production timeout failed after **60.133 seconds**, delivering **983,040 of 1,048,576 bytes** with `unexpected EOF`. After the fix, the same paced transfer delivered every byte and passed its SHA-256 check after **64.123 seconds**. This confirms an application defect matching the reported timing; the user's deployed instance and Traefik logs were not inspected directly.

## Local change

Clear the incoming read deadline when the body reader reaches EOF, and avoid arming it for a nil body. Preserve the initial deadline for early-rejected bodies that must be drained and keep refreshing it while a body is still arriving. Outgoing response writes keep their separate one-minute idle deadline. No total-duration or download-size limit was added, and no speed-limit, authentication, confinement or concurrency safeguard was removed.

Fast network regressions shorten only the incoming-body deadline and pace response writes. The old code truncates private/public HTTP/1 downloads both directly and through a reverse proxy. With the fix, all of those transfers complete and match their contents. Direct HTTP/2 already passed the original reproduction and remains covered.

## Range/resume findings

Single-file private and public downloads already use `http.ServeContent`, so Range support required no implementation change. Tests verify:

- At the `ServeContent` handler level, `HEAD` reports a 3 GiB Content-Length and `Accept-Ranges: bytes`. This test does not expose a HEAD API route: the authenticated `/api/raw` router accepts GET only. API clients should use GET or Range GET.
- `206` and correct Content-Range/content for requests crossing the 2 GiB boundary, open-ended ranges, suffix ranges and multipart ranges.
- An unsatisfiable range returns `416` and `Content-Range: bytes */<size>`.
- Matching `If-Range` dates preserve partial responses; stale dates or unknown ETags fall back to full `200` responses. Raw downloads do not currently generate ETags.
- Two partial requests reconstruct the original file exactly through both the authenticated private route and the public-share route.

The multi-GiB coverage uses a virtual seekable 3 GiB file that generates only requested bytes, avoiding multi-GiB RAM/disk allocations. Generated folder/multi-file archives remain streamed, non-seekable responses and do not support resume. Range requests retain normal authentication/share checks and the owner's shared download budget.

## Validation

| Check | Result |
| --- | --- |
| Accelerated real HTTP tests: private/public HTTP/1, reverse proxy, direct HTTP/2 | Passed after the fix; the HTTP/1 cases fail before it |
| Real production-timeout reproduction | Failed at 60.133 seconds before the fix; completed intact at 64.123 seconds after it |
| Large-offset ranges, multipart, If-Range and private/public resume | Passed |
| Incomplete metadata, direct-upload and TUS request bodies | Still time out |
| Receiver that stops reading a download body | Still disconnected by write-idle timeout |
| Windows Go 1.27.4: full `go test ./... -count=1 -timeout 120s` | Passed |
| Linux Go 1.27.4: full `go test -race ./... -count=1 -timeout 120s` | Passed in an isolated container with a read-only source mount |
| `go vet ./...` and golangci-lint 2.15.0 | Passed; zero lint issues |

The full suites skip the slow real-minute test by default. Reproduce it explicitly with `FILEBROWSER_TEST_LONG_DOWNLOAD=1` and `go test ./http -run '^TestDownloadOutlastsRealOneMinuteReadDeadline$' -count=1 -timeout 100s -v`. The faster timeout regressions run in the normal suite. Ignored evidence logs are under `build/download-*`.

No frontend code changed, so frontend builds/browser tests were not rerun. No production data was accessed or altered. A new build/release is needed before a deployed instance receives this fix. Independent proxy/CDN total-response timeouts, source-file changes or network/storage errors can still interrupt downloads; this patch addresses the confirmed application-side one-minute cutoff.

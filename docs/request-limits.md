# Request and resource limits

Download speed policies and the deferred Redis/multi-container design are documented in [download limits](download-limits.md).

Limits apply to API routes under the configured base URL. Static files and health checks remain available independently.

| Boundary                                                                                  | Limit                                                                                                  |
| ----------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| HTTP headers                                                                              | 32 KiB; 10-second read-header timeout                                                                  |
| Keep-alive idle connections                                                               | 60 seconds                                                                                             |
| Request-body and response-write idle time                                                 | 60 seconds, refreshed on each read/write rather than a total transfer deadline                         |
| Concurrent API requests                                                                   | 64                                                                                                     |
| Concurrent login/signup work                                                              | 4                                                                                                      |
| Concurrent search, preview, raw/archive, subtitle, command and recursive-listing requests | 8                                                                                                      |
| Login/signup per direct peer                                                              | Burst 10, replenished at 15 per minute                                                                 |
| Renewal per direct peer                                                                   | Burst 20, replenished at 120 per minute                                                                |
| Rate-limit bookkeeping                                                                    | At most 4,096 peer/class buckets, idle buckets expire after 10 minutes                                 |
| Authentication and other metadata bodies                                                  | 1 MiB                                                                                                  |
| Direct file and TUS upload size                                                           | 10 GiB by default; global and per-user settings, bounded by any deployment ceiling; maximum 1 PiB |
| Aggregate download speed per user | Unlimited by default; global default and per-user overrides; shared with public shares within one process |
| HTTP command request                                                                      | 16 KiB; authenticated POST with streamed NDJSON output                                                  |
| Command lifetime/heartbeat                                                                | 10 minutes / 15 seconds; executable commands remain trusted shell-equivalent capability                |
| Subtitle conversion                                                                       | 10 MiB input, 16 MiB output, two simultaneous conversions                                              |
| Search                                                                                    | Two-minute deadline; 200 results per UI page, API maximum 1,000; cursor offset up to 1,000,000                                                                    |
| reCAPTCHA verification                                                                    | 10-second overall timeout, request cancellation, 64 KiB response; no redirect following                |

Performance boundaries also include 200 mounted file rows, a 5 MiB CSV preview body, bounded worker results, a 100,000-entry archive manifest, weighted image admission, and a bounded preview cache. [Performance behavior and limits](performance.md) documents the exact policies and how to request originals or smaller archive selections.

Rate and concurrency exhaustion returns 429 with Retry-After. Known oversized request bodies return 413; streamed over-limit writes fail while preserving the prior destination through private staging. Metadata bodies are buffered only within their cap. TUS checks the complete declared file length before staging and checks it again on each PATCH against the current policy.

Administrators can set **Settings → Global settings → Upload limits** and a maximum file size on each user (including defaults for newly created accounts). Sizes accept bytes or units such as `500 MiB` and `100 GiB`. A user limit of zero inherits the global limit. A global limit of zero inherits a positive deployment ceiling, or the 10 GiB default when no ceiling is set. The effective limit is the smallest applicable deployment, global and user limit; these are per-file limits, not storage quotas. Ordinary users cannot modify upload limits through their profile or the API. Changes apply on the next upload request, including pending TUS uploads.

`FB_MAX_UPLOAD_SIZE`, `--maxUploadSize`, and explicit server configuration establish a deployment ceiling in bytes. Global settings display its source and effective value; database settings cannot increase it. Zero/negative deployment values leave the global policy in control, with the default still bounded at 10 GiB. The maximum configurable value is 1 PiB. During migration from RC1, its persisted implicit 10 GiB server default becomes the editable global fallback. An explicit environment, flag or config-file value of 10 GiB remains a ceiling, as do nondefault stored server limits. Set `FB_MAX_UPLOAD_SIZE=10737418240` to explicitly retain a 10 GiB deployment ceiling.

The browser checks the current authenticated user's effective limit before starting file transfers and reports the file name, actual size and maximum. Server-side policy failures return HTTP 413 with JSON `code: "upload_too_large"` and `maxUploadSize` in bytes. A proxy can impose an additional request-body limit; keep the TUS chunk size (10 MiB by default) below that limit. Smaller chunks do not bypass the complete-file policy. `GET /api/upload-limit` returns the current user's effective maximum and is authenticated and non-cacheable.

Client-IP throttling uses the direct socket peer, never arbitrary X-Forwarded-For/Forwarded headers. Behind a reverse proxy this groups requests by proxy address, so configure additional per-client throttling at the trusted edge and account for shared users when sizing deployment traffic. Limits are per server process; Redis upload state does not provide a distributed rate limiter. The existing forwarded address used in logs does not establish authentication or throttle trust.

Streaming deadlines are idle policies: large uploads/downloads may run longer while making progress. The request-body read deadline is cleared at EOF; it must not remain armed during a long response. On HTTP/1, a leftover read deadline also expires the server's background disconnect read and cancels an otherwise healthy download. Response writes retain their own progress-based deadline, and incomplete request bodies still time out. The command console uses the same HTTP streaming safeguards and its separate ten-minute execution limit.

Body, peer-bookkeeping, concurrency, forwarding-spoof, deadline-reset and CAPTCHA cancellation regressions cover these boundaries. Download regressions include private/public files, reverse proxies, HTTP/2, request-body stalls, stalled receivers and a separately enabled real transfer longer than 60 seconds. The production browser regression exercises normal editor uploads and media transfers through the same middleware. See [download resume behavior](download-limits.md#large-files-and-resume).

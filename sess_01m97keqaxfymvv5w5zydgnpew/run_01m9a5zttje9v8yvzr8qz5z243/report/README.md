# PR #6 QA: optional EWMA alpha arguments

## Result

**26 checks passed, 0 failed.** The reported EWMA 5 panel failure is fixed in the live dashboard and `/api/v5/query_range` paths tested here. EWMA 3 and EWMA 7 also render without an explicit alpha. No server panic or browser error was observed.

## What was tested

- **PR:** `nikhilmantri0902/signoz#6`, head commit `8b32d8983abd88023c692120f10a1bdc8eb18ca8`.
- **CI image:** not available. [`build-staging` run 47991336835](https://github.com/nikhilmantri0902/signoz/actions/runs/47991336835) ended in `startup_failure`; the registry had no `6-merge-*` tag.
- **Tested image instead:** `signoz:integration`, image digest `sha256:8df1fb8a96f334010266fd40deb4c810a36ee7cf8426fbcc9fce18d99babd79d`. This packages a static backend built from the PR head with `go build ./cmd/enterprise` under `go1.25.14`, and the PR head frontend built with `pnpm build`.
- **Product runtime:** SigNoz with SQLite, ClickHouse/Keeper `25.12.5`, the normal schema migrator, gateway/license mocks, and the HTTP telemetry seeder. The supported unlicensed bootstrap was used, with the onboarding preference completed. No enterprise feature was required for these cases.
- **Seed data:** through `POST /telemetry/metrics`, one-minute gauge samples for `[2, 4, 8]`, a separate `[-2, 4, -8]` series for Absolute, and a separate 360-sample series with values from -50 to 50. Metric names are unique per run. The main API window contains exactly three points.
- **Browser:** Playwright `1.57.0` in `mcr.microsoft.com/playwright:v1.57.0-noble`, Chromium, 1280x720, using the repository's normal UI login flow.
- **Evidence:** [raw API results](cases/api-results.json), [browser results and network events](cases/ewma-ui-results.json), [relevant server log](cases/server-ewma.log), and [720p / 10 fps recording](cases/main-flow.webm).

### Build and harness notes

The source edits in this repository during QA were temporary test-harness changes only, not PR/product changes. They skipped redundant image builds and licensing and restored afterward.

Go proxies blocked several modules. Following the factory learning, one alternate-proxy attempt was made before using exact tagged source clones through a temporary `go.work`. These included `klauspost/compress v1.19.2`, `pierrec/lz4/v4 v4.1.27`, `google.golang.org/api v0.272.0`, `modernc.org/sqlite v1.48.2`, `modernc.org/libc v1.70.0`, and `modernc.org/ccgo/v3 v3.16.15`. No `go.mod` or `go.sum` file was edited. A temporary workspace also resolved the current graph's `koanf` overlap by selecting the already-present standalone `maps` and `providers/confmap` modules while retaining `koanf v1.5.0` for the remaining packages.

The optional `histogramQuantile` release helper could not be downloaded in this sandbox and was omitted. These tests use gauge arithmetic and post-processing, not histogram quantile evaluation. Debian package installation failures, release-asset restrictions, and initial automation selector synchronization were infrastructure/harness issues and are not counted as product failures.

## API cases

The helper built normal authenticated v5 builder queries against the seeded gauge series and asserted HTTP status and returned points. EWMA 5's API precision is three decimal places, so its approximate expected values use a `0.0005` absolute tolerance. Full request outcomes and returned values are in [api-results.json](cases/api-results.json).

| # | Case | What I did | Expected | Actual | Result |
|---|---|---|---|---|---|
| 1 | Baseline | Queried the three-point series without a function. | HTTP 200 and `[2, 4, 8]`. | HTTP 200 and `[2, 4, 8]`. | PASS |
| 2 | EWMA 3 default | Sent `{"name":"ewma3"}` with no `args`. | HTTP 200 and `[2, 3, 5.5]` from alpha 0.5. | HTTP 200 and `[2, 3, 5.5]`. | PASS |
| 3 | EWMA 5 default | Sent `{"name":"ewma5"}` with no `args`, the original failing shape. | HTTP 200 and approximately `[2, 2.6666667, 4.4444444]`. | HTTP 200 and `[2, 2.667, 4.444]` at API precision. | PASS |
| 4 | EWMA 7 default | Sent `{"name":"ewma7"}` with no `args`. | HTTP 200 and `[2, 2.5, 3.875]` from alpha 0.25. | HTTP 200 and `[2, 2.5, 3.875]`. | PASS |
| 5 | Explicitly empty args | Sent EWMA 5 with `"args":[]`. | Same result as omitted args; no 500. | HTTP 200 and `[2, 2.667, 4.444]`. | PASS |
| 6 | Null args | Sent EWMA 5 with `"args":null`. | Same valid result as omitted args; no 500. | HTTP 200 and `[2, 2.667, 4.444]`. | PASS |
| 7 | Numeric override | Sent EWMA 5 with numeric alpha `0.5`. | `[2, 3, 5.5]`, overriding the EWMA 5 default. | HTTP 200 and `[2, 3, 5.5]`. | PASS |
| 8 | String override | Sent EWMA 5 with alpha `"0.5"`. | String parsing also produces `[2, 3, 5.5]`. | HTTP 200 and `[2, 3, 5.5]`. | PASS |
| 9 | Alpha boundary 0 | Sent numeric alpha `0`. | Policy-free numeric input is processed; output holds the first value `[2, 2, 2]`. | HTTP 200 and `[2, 2, 2]`. | PASS |
| 10 | Alpha boundary 1 | Sent numeric alpha `1`. | Output preserves the input `[2, 4, 8]`. | HTTP 200 and `[2, 4, 8]`. | PASS |
| 11 | Non-numeric alpha | Sent alpha `"not-a-number"`. | Validation error, not a panic. | HTTP 400 with `invalid-input` / `invalid_input` and an alpha-specific message. | PASS |
| 12 | Missing alpha value | Sent `"args":[{}]` for EWMA 5. | Validation error, not a panic. | HTTP 400 with the same alpha-specific validation error. | PASS |
| 13 | No data | Ran argument-less EWMA 5 on a known metric over a range with no points. | Successful empty result. | HTTP 200 and zero points. | PASS |
| 14 | 360 points | Ran argument-less EWMA 5 over the long alternating series. | All 360 values match the alpha 1/3 recurrence. | HTTP 200, all 360 values matched within API precision; last value `-5.377`. | PASS |
| 15 | Cut Off Min | Applied `cutOffMin` threshold 3 to `[2, 4, 8]`. | The value below 3 is removed; 4 and 8 remain. | HTTP 200 and `NaN, 4, 8`. | PASS |
| 16 | Absolute | Applied Absolute to `[-2, 4, -8]`. | Magnitudes `[2, 4, 8]`. | HTTP 200 and `[2, 4, 8]`. | PASS |
| 17 | Time Shift | Applied a 60-second Time Shift to `[2, 4, 8]`. | Values shift by +60s; the point shifted onto the exclusive query end is omitted. | HTTP 200 with the first two values `[2, 4]` at their shifted timestamps. | PASS |
| 18 | Authentication | Sent valid argument-less EWMA 5 without an Authorization header. | Request is rejected before query execution, without a panic. | HTTP 401. | PASS |

The server log was scanned for `panic:`, `index out of range`, and `runtime error`; none was present. Relevant query requests are retained in [server-ewma.log](cases/server-ewma.log).

## Browser cases

The browser logged in as the integration admin, created a real time-series dashboard panel using the seeded metric, and opened the panel editor. Functions were selected through **fx**. Every Run Query response and the function in its outgoing request were captured and asserted. The successful run's complete recording is [main-flow.webm](cases/main-flow.webm).

| # | Case | What I did | Expected | Actual / evidence | Result |
|---|---|---|---|---|---|
| 1 | Baseline panel | Ran the query before adding a function. | HTTP 200 and the original chart. | HTTP 200, three points, and the time-series renderer visible. | PASS |
| 2 | Original EWMA 5 reproduction | Used **fx**, selected **EWMA 5** with no alpha, then Run Query. | `/api/v5/query_range` returns 200 instead of 500 and the panel renders. | Request carried `{"name":"ewma5","args":[]}`; response 200 and three points. [Screenshot](cases/case-01-ewma5-editor.png). | PASS |
| 3 | Remove function | Deleted the function and ran the query again. | Query returns to its original behavior. | HTTP 200 with no function and three points. | PASS |
| 4 | Re-add EWMA 5 | Re-added EWMA 5 without alpha. | Add/remove/re-add is reliable with no panel error. | HTTP 200, `args: []`, and three points, with no panel error. | PASS |
| 5 | EWMA 3 panel | Deleted the current function, added **EWMA 3**, and ran it. | Default EWMA 3 renders successfully. | HTTP 200, `{"name":"ewma3","args":[]}`, and three points. [Screenshot](cases/case-02-ewma3-editor.png). | PASS |
| 6 | EWMA 7 panel | Deleted the current function, added **EWMA 7**, and ran it. | Default EWMA 7 renders successfully. | HTTP 200, `{"name":"ewma7","args":[]}`, and three points. [Screenshot](cases/case-03-ewma7-editor.png). | PASS |
| 7 | Restore EWMA 5 | Deleted the current function, re-added **EWMA 5**, and ran it. | EWMA 5 can be restored before saving. | HTTP 200, `args: []`, and three points. | PASS |
| 8 | Save and reload | Saved the panel, then opened its dashboard again. | Persisted EWMA 5 renders on reload. | Dashboard PATCH succeeded; subsequent query returned 200 and the persisted panel rendered three points with no error. [Screenshot](cases/case-04-persisted-dashboard.png). | PASS |

The final browser result recorded `browserErrors: []` and 14 observed query-range events, all HTTP 200.

## Comparison and not tested

- The PR changes no frontend files and every product case passed on the PR build, so a separate base-image visual comparison was not needed.
- The CI-produced PR image could not be tested because its only run failed at startup. The source-built image and exact head commit tested instead are documented above.
- Other browser engines, historical main behavior, enterprise/license-only functionality, and the unrelated `histogramQuantile` helper were not tested.

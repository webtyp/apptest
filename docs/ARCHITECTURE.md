# Architecture — `webtyp/apptest`

`apptest` compiles an app's `./web/server`, migration binary, and `sitec` bundle once per test run, then provisions an isolated PostgreSQL database (`postgres.NewEmptyDatabase`), a loopback HTTPS server, and an isolated headless Chrome context (`devbrowser.AcquireHeadless`) per story.

## Security pentest harness (`PentestGiven` / `RunPentest`)

- **`DoRawRequest`** (`raw_http.go`) sends direct HTTP requests against `RunningApp` without following redirects (`http.ErrUseLastResponse`) so tests observe real `302`/`401`/`403` responses, headers, and cookies.
- **`PentestStories(given PentestGiven)`** (`pentest.go`) builds the 8 framework security stories (`S-AUTH-01..03`, `S-RBAC-01`, `S-TENANT-01`, `S-MODEL-01`, `S-HTTP-01`, `S-OFFLINE-01`), skipping only stories whose optional `PentestGiven` hooks are `nil`.
- **`RunPentest(t, appRoot, given, extra...)`** runs `S-AUTH-01` against `buildAppProd` (`!dev` build with `DEV_AUTOLOGIN=admin`) and the remaining stories against `buildApp`.

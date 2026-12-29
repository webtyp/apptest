# Tests

| Test | Rule |
|---|---|
| [TestElement_CountKeepsOnlyTheMatchesOfItsFilters](../session_test.go) | Element.WithText and Child filter matched elements |
| [TestBrowserData_SeesLocalRecordsAndThePersonChoices](../browserdata_test.go) | LocalRecords lists the IndexedDB stores that keep records (an empty database lists nothing); ExpectNoPersonChoices sees the person's preferences entry |
| [TestOptions_SeeWhetherASelectOffersAText](../options_test.go) | ExpectOption / ExpectNoOption see whether a select offers a visible text |
| [TestRunningApp_SaysAtOnceThatTheServerClosed](../server_exit_test.go) | a server that closes while starting fails the story at once and says so, without waiting the whole start timeout |
| [TestEvalLevel2Threshold](../assistant_test.go) | Level 2 assistant requires 9 of 10 runs |
| [TestNetCut_CutDropsOpenConnectionsAndRefusesNewOnes](../netcut_test.go) | cutting drops open connections and refuses new ones |
| [TestNetCut_RestoreOpensTheSameAddressAgain](../netcut_test.go) | restoring reopens the same address and carries traffic |
| [TestNetCut_ServerDownClosesTheConnection](../netcut_test.go) | with the server down the relay accepts and then closes |
| [TestReadToolResult_TellsAReplyFromARefusal](../agent_tools_test.go) | ReadToolResult distinguishes a reply from a refusal |
| [TestToolCallSuffixUsesVerb](../assistant_test.go) | Tool call suffix uses the action verb |
| [TestToolFor_PicksTheOneToolOfTheEntityAndAction](../agent_tools_test.go) | ToolFor selects the entity and action WebMCP tool |
| [TestDoRawRequest_DoesNotFollowRedirectsAndSendsHeadersAndCookies](../pentest_test.go) | DoRawRequest does not follow redirects and sends headers and cookies |
| [TestPentestStories_RegistersAllFrameworkIDsWithoutDuplicates](../pentest_test.go) | PentestStories registers all 8 framework S-* IDs without duplicates |

## Pentesting (S-*)

| Id | Vector/Brecha | Historia | Estado |
|---|---|---|---|
| `S-AUTH-01` | `DEV_AUTOLOGIN` in `!dev` build | `DEV_AUTOLOGIN` is ignored (401) in production build | 🟢 |
| `S-AUTH-02` | Revoked session / deactivated user | Deactivated user cookie returns 401 immediately | 🟢 |
| `S-AUTH-03` | Missing 2FA step-up | Step-up mutation rejects session without 2FA (403) | 🟢 |
| `S-RBAC-01` | Direct RPC without permission | Restricted user calling admin RPC returns 403 | 🟢 |
| `S-TENANT-01` | Foreign `tenant_id` injection | Injecting foreign `tenant_id` returns 400/403 | 🟢 |
| `S-MODEL-01` | `ServerOnly` field overwrite | Sending `ServerOnly` fields in Create/Update is rejected | 🟢 |
| `S-HTTP-01` | CSP, cookies, CSRF | CSP active without `unsafe-eval`, `HttpOnly`/`SameSite` cookies, CSRF rejected | 🟢 |
| `S-OFFLINE-01` | `IndexedDB` after `SignOut` | `SignOut` clears `IndexedDB` records | 🟢 |
| [TestRunStaticSite_ASessionCallsAFunctionThePageExposes](../site_test.go) | RunStaticSite builds a site with no server or database and CallPageFunction reaches the function the page exposes |
| [TestLoadSiteTranslations](../lang_test.go) | loadSiteTranslations loads lang.<hash>.json so lang.Translate in stories matches the browser language |

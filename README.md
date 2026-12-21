# apptest
<img src="docs/img/badges.svg">

User stories end to end: the app's real server, a fresh test database and a real browser, without mocks

## AI stories, level 1 (no model)

An AI agent's step is a tool call: the story opens the screen and calls the tool the screen registered in the
browser's WebMCP, as a browser agent does, naming records as a person says them.

```go
s.OpenScreen("service_catalog.specialties").
	CallAgentTool(servicecatalog.SpecialtyModel, model.Update, `{"which":"Pediatría","tone":"verde"}`).
	ExpectReply("Pediatría")
s.CallAgentTool(servicecatalog.SpecialtyModel, model.Delete, `{"which":"pe"}`).ExpectRefused("Pediatría") // several match: nothing changes
s.ExpectAgentToolAsksFirst(servicecatalog.SpecialtyModel, model.Delete) // the person confirms first
s.OpenScreen("service_catalog.services").ExpectNoAgentTools()          // the app did not open this entity
```

Level 2 runs the real model in the browser: `AskAssistant(text)` with `RunAssistantLevel2` (`WEBTYP_AI_LEVEL2=1`, 9 of 10).

## A site with no server (`RunStaticSite`)

A library that runs in the page (a component, `pdf`) is tested in Chrome without a server or a database: `RunStaticSite`
builds the site rooted at its `tests/browser/` module, serves its files and drives it as a person. `RunningSite` offers only
`NewSession`: a site has no server to stop and no database, so asking for one does not compile.

```go
var TwoSearchesShareAPage = apptest.SiteStory{ID: "H-SELECT-01", Says: "two searches on one screen pick their own option",
	Run: func(site *apptest.RunningSite) {
		visitor := site.NewSession().OpenScreen("selectsearch.two").ChooseOptionWithText("first", "Option A")
		visitor.ExpectPageText("Option A")
		reply := visitor.CallPageFunction("renderDocument", `{"title":"Invoice"}`) // a function the page exposes on window
		_ = reply
	}}

func TestSelectSearch(t *testing.T) { apptest.RunStaticSite(t, ".", TwoSearchesShareAPage) }
```

## Network and server steps

Each session reaches the app through its own relay, so cutting one person's network leaves the others connected.

```go
doctor := app.NewSession().OpenScreen("clinical_encounter")
doctor.LoseNetwork().FillField("reason", "dolor abdominal")   // this machine only
app.RestartServer()                                            // an update, for everyone
doctor.RegainNetwork().ExpectPageText("Todo sincronizado")
```

## Pentest stories (`S-*`)

Run the framework's security battery (`S-AUTH-01..03`, `S-RBAC-01`, `S-TENANT-01`, `S-MODEL-01`, `S-HTTP-01`, `S-OFFLINE-01`) against the real server (`!dev` for `S-AUTH-01`, `dev` for the rest) with `gotest -pentest`:

```go
//go:build pentest

func TestPentest(t *testing.T) {
	apptest.RunPentest(t, "..", apptest.PentestGiven{
		SignInAdmin: signInAdmin,
	})
}
```

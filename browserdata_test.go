package apptest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"webtyp.com/devbrowser"
	"webtyp.com/devbrowser/chromedp"
	"webtyp.com/preferences"
)

func TestBrowserData_SeesLocalRecordsAndThePersonChoices(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<!DOCTYPE html><title>app</title>"))
	}))
	defer page.Close()
	lease, err := devbrowser.AcquireHeadless(context.Background())
	if err != nil {
		t.Fatalf("Chrome: %v", err)
	}
	defer lease.Close()
	ctx, cancel := chromedp.NewContext(lease.Context())
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Navigate(page.URL)); err != nil {
		t.Fatal(err)
	}
	holds := func(expr string) bool {
		var ok bool
		if err := chromedp.Run(ctx, chromedp.Evaluate(expr, &ok, awaitPromise)); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	run := func(js string) {
		if err := chromedp.Run(ctx, chromedp.Evaluate(js, nil, awaitPromise)); err != nil {
			t.Fatal(err)
		}
	}

	kept := func() []string {
		var out []string
		if err := chromedp.Run(ctx, chromedp.Evaluate(localRecordsKept, &out, awaitPromise)); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := kept(); len(got) != 0 {
		t.Fatalf("an empty database: want no records kept, got %v", got)
	}
	run(`new Promise(ok => { const r = indexedDB.open("person-1"); r.onsuccess = () => { r.result.close(); ok(true) } })`)
	run(`new Promise(ok => { indexedDB.deleteDatabase("person-1").onsuccess = () => ok(true) })`)
	run(`new Promise(ok => { const r = indexedDB.open("device", 1); r.onupgradeneeded = () => r.result.createObjectStore("keys");
		r.onsuccess = () => { const db = r.result, tx = db.transaction("keys", "readwrite"); tx.objectStore("keys").put("k", "person-1");
		tx.oncomplete = () => { db.close(); ok(true) } } })`)
	if got := kept(); len(got) != 1 || got[0] != "device/keys: 1" {
		t.Fatalf("a database with one record: want [device/keys: 1], got %v", got)
	}
	run(`new Promise(ok => { const r = indexedDB.open("device"); r.onsuccess = () => { const db = r.result, tx = db.transaction("keys", "readwrite");
		tx.objectStore("keys").delete("person-1"); tx.oncomplete = () => { db.close(); ok(true) } } })`)
	if got := kept(); len(got) != 0 {
		t.Fatalf("after deleting the record: want none kept, got %v", got)
	}

	if !holds(personChoicesGone) {
		t.Fatal("a new page keeps no choices of a person")
	}
	run(`localStorage.setItem(` + jsString(preferences.PersonEntry) + `, "language=es")`)
	if holds(personChoicesGone) {
		t.Fatal("with the person's language kept: want their choices seen")
	}
	run(`localStorage.removeItem(` + jsString(preferences.PersonEntry) + `)`)
	if !holds(personChoicesGone) {
		t.Fatal("after forgetting them: want none")
	}
}

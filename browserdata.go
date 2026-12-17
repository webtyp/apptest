package apptest

import (
	"context"
	"slices"
	"strings"
	"time"

	"webtyp.com/devbrowser/chromedp"

	"webtyp.com/preferences"
)

// LocalRecords lists, as "database/store: n", every IndexedDB store of the app that keeps records right now: what
// the device holds before a person signs in, to compare with what it holds after they sign out.
func (s *Session) LocalRecords() []string {
	s.app.t.Helper()
	var kept []string
	ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Evaluate(localRecordsKept, &kept, awaitPromise)); err != nil {
		s.fail("local records", err.Error())
	}
	return kept
}

// ExpectLocalRecords waits until the app's IndexedDB stores keep exactly want (as LocalRecords lists them): after
// signing out, the device holds again only what it held before the person signed in (its own key), and the next
// person on the same computer finds nothing of the last one (H-ACCESS-07).
//
// Example: before := s.LocalRecords(); …sign in, work, sign out…; s.ExpectLocalRecords(before)
func (s *Session) ExpectLocalRecords(want []string) {
	s.app.t.Helper()
	s.waitForLocalRecords("expect local records ["+strings.Join(want, ", ")+"]", func(kept []string) bool { return slices.Equal(kept, want) })
}

// ExpectLocalRecordsOtherThan waits until the app's IndexedDB stores keep something else than before: the person who
// signed in has their tables, key and permit on the device.
func (s *Session) ExpectLocalRecordsOtherThan(before []string) {
	s.app.t.Helper()
	s.waitForLocalRecords("expect local records other than ["+strings.Join(before, ", ")+"]", func(kept []string) bool { return !slices.Equal(kept, before) })
}

func (s *Session) waitForLocalRecords(step string, done func(kept []string) bool) {
	s.app.t.Helper()
	deadline := time.Now().Add(stepTimeout)
	for {
		var kept []string
		ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
		err := chromedp.Run(ctx, chromedp.Evaluate(localRecordsKept, &kept, awaitPromise))
		cancel()
		if err == nil && done(kept) {
			return
		}
		if time.Now().After(deadline) {
			reason := "kept [" + strings.Join(kept, ", ") + "]"
			if err != nil {
				reason = err.Error()
			}
			s.fail(step, reason)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ExpectNoPersonChoices waits until the browser keeps no choice of the signed-in person (preferences.OfThePerson:
// their language, what they already saw): after signing out, whoever comes next sees the app's defaults.
func (s *Session) ExpectNoPersonChoices() {
	s.app.t.Helper()
	s.waitFor("expect no choices of the person", personChoicesGone)
}

// localRecordsKept lists, sorted, as "database/store: n", every IndexedDB store of the page's origin that keeps records.
const localRecordsKept = `indexedDB.databases().then(dbs => Promise.all(dbs.map(d => new Promise((ok, fail) => {
	const open = indexedDB.open(d.name);
	open.onerror = () => fail(open.error);
	open.onsuccess = () => {
		const db = open.result, names = Array.from(db.objectStoreNames);
		if (names.length === 0) { db.close(); ok([]); return; }
		const tx = db.transaction(names, "readonly"), out = [];
		names.forEach(n => { const c = tx.objectStore(n).count(); c.onsuccess = () => { if (c.result > 0) out.push(d.name + "/" + n + ": " + c.result) } });
		tx.oncomplete = () => { db.close(); ok(out) };
		tx.onerror = () => { db.close(); fail(tx.error) };
	};
})))).then(all => all.flat().sort())`

// personChoicesGone is true when localStorage holds nothing under the person's entry of webtyp.com/preferences.
var personChoicesGone = `!localStorage.getItem(` + jsString(preferences.PersonEntry) + `)`

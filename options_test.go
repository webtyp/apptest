package apptest

import (
	"context"
	"testing"

	"webtyp.com/devbrowser"
	"webtyp.com/devbrowser/chromedp"
)

func TestOptions_SeeWhetherASelectOffersAText(t *testing.T) {
	lease, err := devbrowser.AcquireHeadless(context.Background())
	if err != nil {
		t.Fatalf("Chrome: %v", err)
	}
	defer lease.Close()
	ctx, cancel := chromedp.NewContext(lease.Context())
	defer cancel()
	page := `<select name="device_id"><option>Not linked</option><option> PC reception </option></select>`
	if err := chromedp.Run(ctx, chromedp.Navigate("about:blank"),
		chromedp.Evaluate(`document.body.innerHTML=`+jsString(page), nil)); err != nil {
		t.Fatal(err)
	}
	holds := func(expr string) bool {
		var ok bool
		if err := chromedp.Run(ctx, chromedp.Evaluate(expr, &ok)); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !holds(selectOffers("", "device_id", "PC reception", true)) {
		t.Fatal("PC reception is offered: want seen")
	}
	if holds(selectOffers("", "device_id", "Hall laptop", true)) || !holds(selectOffers("", "device_id", "Hall laptop", false)) {
		t.Fatal("Hall laptop is not offered: want not seen")
	}
	if holds(selectOffers("", "other", "PC reception", false)) {
		t.Fatal("a select that is not on the page offers nothing yet: want no answer")
	}
}

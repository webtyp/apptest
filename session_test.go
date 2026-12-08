package apptest

import (
	"context"
	"testing"

	"webtyp.com/devbrowser"
	"webtyp.com/devbrowser/chromedp"
)

// Two tiles: a photo (its name hidden) and a PDF. A story counts the tile that says «PDF», and the cross inside it.
const twoTilesPage = `<div class="tile"><span hidden>PNG</span><button class="remove">✕</button></div>` +
	`<div class="tile"><span>PDF</span><button class="remove">✕</button></div>`

func TestElement_CountKeepsOnlyTheMatchesOfItsFilters(t *testing.T) {
	lease, err := devbrowser.AcquireHeadless(context.Background())
	if err != nil {
		t.Fatalf("Chrome: %v", err)
	}
	defer lease.Close()
	ctx, cancel := chromedp.NewContext(lease.Context())
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Navigate("about:blank"),
		chromedp.Evaluate(`document.body.innerHTML=`+jsString(twoTilesPage), nil)); err != nil {
		t.Fatal(err)
	}
	count := func(e *Element) int {
		var n int
		if err := chromedp.Run(ctx, chromedp.Evaluate(e.jsAll()+`.length`, &n)); err != nil {
			t.Fatal(err)
		}
		return n
	}

	tiles := &Element{sel: ".tile"}
	if n := count(tiles); n != 2 {
		t.Fatalf("every tile: want 2, got %d", n)
	}
	pdf := tiles.WithText("PDF")
	if n := count(pdf); n != 1 {
		t.Fatalf("the tile that says PDF: want 1, got %d", n)
	}
	if n := count(tiles.WithText("PNG")); n != 0 {
		t.Fatalf("a hidden name is not visible text: want 0, got %d", n)
	}
	if n := count(pdf.Child("remove")); n != 1 {
		t.Fatalf("the cross inside the PDF tile: want 1, got %d", n)
	}
}

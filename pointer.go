//go:build !wasm

package apptest

import (
	"strconv"

	"webtyp.com/devbrowser/chromedp"
)

// Point is a position inside an element as fractions of its box: {0, 0} is the top-left corner, {0.5, 0.5} the
// centre, {1, 1} the bottom-right corner. A floor plan or a canvas reads where the pointer is, not which child was hit.
type Point struct{ X, Y float64 }

// PointAt presses and releases the pointer at p inside the first such element (pointerdown, pointerup, click): a tap
// on a floor plan cell.
//
// Example: plan.PointAt(apptest.Point{X: 0.25, Y: 0.5})
func (e *Element) PointAt(p Point) {
	e.s.app.t.Helper()
	e.pointer("point at", []Point{p})
}

// DragThrough presses the pointer at the first point, moves it through the others in order and releases it at the
// last one, inside the first such element: a stroke over a floor plan. A zigzag of points paints an area.
//
// Example: plan.DragThrough(apptest.Point{X: 0.1, Y: 0.1}, apptest.Point{X: 0.4, Y: 0.1}, apptest.Point{X: 0.4, Y: 0.15})
func (e *Element) DragThrough(path ...Point) {
	e.s.app.t.Helper()
	if len(path) < 2 {
		e.s.fail("drag through "+e.what, "a drag needs at least two points")
		return
	}
	e.pointer("drag through", path)
}

// Zigzag is the path that paints the rectangle from top-left to bottom-right row by row, step apart: what a person
// does to fill an area on a floor plan.
//
// Example: plan.DragThrough(apptest.Zigzag(apptest.Point{X: 0.1, Y: 0.1}, apptest.Point{X: 0.4, Y: 0.3}, 0.02)...)
func Zigzag(topLeft, bottomRight Point, step float64) []Point {
	var path []Point
	right := true
	for y := topLeft.Y; y <= bottomRight.Y; y += step {
		if right {
			path = append(path, Point{X: topLeft.X, Y: y}, Point{X: bottomRight.X, Y: y})
		} else {
			path = append(path, Point{X: bottomRight.X, Y: y}, Point{X: topLeft.X, Y: y})
		}
		right = !right
	}
	return path
}

// pointer dispatches the pointer events of a press at path[0], moves through the rest and a release at the last point,
// all with the coordinates the browser gives a real pointer (clientX/clientY of the element's box).
func (e *Element) pointer(step string, path []Point) {
	e.s.app.t.Helper()
	pts := "["
	for i, p := range path {
		if i > 0 {
			pts += ","
		}
		pts += "[" + strconv.FormatFloat(p.X, 'f', 4, 64) + "," + strconv.FormatFloat(p.Y, 'f', 4, 64) + "]"
	}
	pts += "]"
	js := `(function(){var el=` + e.js() + `;if(!el)return false;` +
		`var r=el.getBoundingClientRect(),pts=` + pts + `;` +
		`function at(p){return {bubbles:true,cancelable:true,pointerId:1,isPrimary:true,pointerType:'mouse',buttons:1,clientX:r.left+r.width*p[0],clientY:r.top+r.height*p[1]}}` +
		`el.dispatchEvent(new PointerEvent('pointerdown',at(pts[0])));` +
		`for(var i=1;i<pts.length;i++){el.dispatchEvent(new PointerEvent('pointermove',at(pts[i])));}` +
		`var last=at(pts[pts.length-1]);last.buttons=0;el.dispatchEvent(new PointerEvent('pointerup',last));` +
		`el.dispatchEvent(new MouseEvent('click',last));return true})()`
	var ok bool
	e.s.waitFor("wait for "+e.what, `(function(){var el=`+e.js()+`;return !!el && el.getClientRects().length > 0})()`)
	e.s.do(step+" "+e.what, chromedp.Evaluate(js, &ok))
	if !ok {
		e.s.fail(step+" "+e.what, "element gone before the pointer")
	}
}

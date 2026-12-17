package apptest

// ExpectOption waits until the select named field offers an option whose visible text is text, as options loaded from
// the server arrive a moment later.
//
// Example: admin.ExpectOption("device_id", "PC reception")
func (s *Session) ExpectOption(field, text string) {
	s.app.t.Helper()
	s.waitFor("expect option "+text+" in "+field, selectOffers(s.scope, field, text, true))
}

// ExpectNoOption checks the select named field, already on the page, does not offer text (an inactive record is not
// offered). Wait first with ExpectOption for an option that is offered, so the list has arrived.
//
// Example: admin.ExpectOption("device_id", "PC reception"); admin.ExpectNoOption("device_id", "Hall laptop")
func (s *Session) ExpectNoOption(field, text string) {
	s.app.t.Helper()
	s.waitFor("expect no option "+text+" in "+field, selectOffers(s.scope, field, text, false))
}

// selectOffers is true when the select named field is on the page and offering text is want.
func selectOffers(scope, field, text string, want bool) string {
	offered := "true"
	if !want {
		offered = "false"
	}
	return `(function(){var el=document.querySelector(` + jsString(scope+`select[name="`+field+`"]`) + `);return !!el && ` +
		`Array.prototype.some.call(el.options,function(o){return o.text.trim()===` + jsString(text) + `}) === ` + offered + `})()`
}

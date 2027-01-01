package api

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/store"
)

func (b *browser) activity() []any {
	b.t.Helper()
	return b.want(200, "", "GET", "/api/activity", nil)["entries"].([]any)
}

// unlogged are the routes that are not a plain read and have no entry, and why.
var unlogged = map[string]string{
	"POST /api/setup/check":                           "changes nothing",
	"POST /api/join/check":                            "changes nothing",
	"POST /api/reset/check":                           "changes nothing",
	"DELETE /api/session":                             "someone leaves, which changes nothing for others",
	"POST /api/session/passkey":                       "changes nothing",
	"POST /api/account/two-step":                      "changes nothing until it is finished",
	"POST /api/account/passkeys":                      "changes nothing until it is finished",
	"POST /api/account/confirm/passkey":               "changes nothing",
	"POST /api/account/confirm/passkey/finish":        "what it allows has an entry",
	"POST /api/account/confirm":                       "what it allows has an entry, and so has a wrong password",
	"POST /api/settings/updates/check":                "changes nothing",
	"POST /api/backups":                               "the server makes the same every night",
	"POST /api/businesses/{business}/payments/search": "changes nothing",
	"POST /api/businesses/{business}/alerts/try":      "changes nothing",
}

// Every route that changes something, or gives away a file, leaves one entry with the right name. A
// new route fails here until it is in one of the two lists.
func TestEveryChangeIsInTheActivityLog(t *testing.T) {
	t.Parallel()
	s := newSiteAt(t, "")
	b := s.browser("203.0.113.1")
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer shop.Close()

	done := map[string]bool{}
	do := func(action, route string, form any, ids ...string) map[string]any {
		t.Helper()
		done[route] = true
		method, path, _ := strings.Cut(route, " ")
		for _, id := range ids {
			from, to := strings.Index(path, "{"), strings.Index(path, "}")
			path = path[:from] + id + path[to+1:]
		}
		before := 0
		if b.cookies[sessionCookie] != "" {
			before = len(b.activity())
		}
		res, answer := b.send(method, path, form)
		if res.StatusCode >= 300 {
			t.Fatal(route, res.StatusCode, answer)
		}
		all := b.activity()
		if before > 0 && len(all) != before+1 {
			t.Fatalf("%s made %d entries", route, len(all)-before)
		}
		e := all[0].(map[string]any)
		if e["action"] != action {
			t.Fatalf("%s is %v, not %s", route, e["action"], action)
		}
		if who, _ := e["by"].(map[string]any); who["name"] == nil {
			t.Fatalf("%s was done by nobody: %v", route, e)
		}
		return answer
	}
	do("server.set_up", "POST /api/setup", form{"code": s.setupCode(), "name": "Jane", "email": email, "password": password})
	do("person.signed_in", "POST /api/session", form{"email": email, "password": password})
	do("person.session_ended", "DELETE /api/account/devices", nil)
	other := s.browser("203.0.113.2")
	other.signIn(200, "", email, password)
	for _, d := range b.list("/api/account/devices") {
		if d["this"] == false {
			do("person.session_ended", "DELETE /api/account/devices/{device}", nil, d["id"].(string))
		}
	}
	do("person.renamed", "PATCH /api/account", form{"name": "Jane W"})
	do("person.email_changed", "POST /api/account/email", form{"email": "new@example.com", "current": password})
	do("person.password_changed", "POST /api/account/password", form{"password": password + " 2", "current": password})
	people, err := s.store.Owners(t.Context())
	must(t, err)
	code, err := s.store.NewResetLink(t.Context(), people[0].ID, s.now)
	must(t, err)
	do("person.password_reset", "POST /api/reset", form{"code": code, "password": password})

	eve := func() fields { return fields{"name": "Eve", "role": "owner", "current": password} }
	joined := codeIn(do("person.invited", "POST /api/invites", eve()))
	id := do("person.joined", "POST /api/join", form{"code": joined, "name": "Eve", "email": "s3cret@example.com", "password": password})["person"].(map[string]any)["id"].(string)
	b.signIn(200, "", "new@example.com", password)
	do("person.reset_link_made", "POST /api/people/{person}/reset", form{"current": password}, id)
	do("person.signed_out", "DELETE /api/people/{person}/devices", nil, id)
	shopped, err := s.store.CreateBusiness(t.Context(), "Shop")
	must(t, err)
	do("person.access_changed", "PATCH /api/people/{person}", fields{"role": "viewer", "businesses": []fields{{"id": shopped.ID, "every_number": true}}, "current": password}, id)
	do("person.second_step_reset", "POST /api/people/{person}/second-step", form{"current": password}, id)
	do("person.removed", "DELETE /api/people/{person}", nil, id)
	b.want(200, "", "POST", "/api/invites", eve())
	left := b.want(200, "", "GET", "/api/people", nil)["invites"].([]any)[0].(map[string]any)["id"].(string)
	do("person.invite_removed", "DELETE /api/invites/{invite}", nil, left)
	if b.activity(); strings.Contains(b.last, "s3cret") || strings.Contains(b.last, "join_") {
		t.Fatal(b.last)
	}

	// A new server, or the first page of the log would be full.
	s = newSiteAt(t, "")
	b = s.browser("203.0.113.1")
	b.want(200, "", "POST", "/api/setup", form{"code": s.setupCode(), "name": "Jane", "email": email, "password": password})
	do("server.address_changed", "POST /api/settings/address", form{"address": "https://pay.example.co.ke", "current": password})
	do("server.updates_off", "POST /api/settings/updates", fields{"automatic": false})
	pass := newPasskey()
	do("person.passkey_added", "POST /api/account/passkeys/finish", pass.made(b.want(200, "", "POST", "/api/account/passkeys", form{"current": password})))
	do("person.signed_in", "POST /api/session/passkey/finish", pass.used(b.want(200, "", "POST", "/api/session/passkey", nil)))
	do("server.second_step_needed", "POST /api/settings/second-step", fields{"needed": true, "current": password})
	do("server.second_step_optional", "POST /api/settings/second-step", fields{"needed": false, "current": password})
	do("server.sign_ins_changed", "POST /api/settings/sign-ins", fields{"days": 30, "shared_hours": 8, "current": password})
	do("person.passkey_removed", "POST /api/account/passkeys/{passkey}/remove", form{"current": password},
		b.want(200, "", "GET", "/api/account/sign-in", nil)["passkeys"].([]any)[0].(map[string]any)["id"].(string))
	var phone app
	setUp := func(action string, proof form) {
		start := b.want(200, "", "POST", "/api/account/two-step", proof)
		phone = app{s, start["secret"].(string)}
		do(action, "POST /api/account/two-step/finish", fields{"ticket": start["ticket"], "two_step": phone.code()})
	}
	proof := func() form { return form{"current": password, "two_step": phone.code()} }
	setUp("person.two_step_on", form{"current": password})
	setUp("person.two_step_moved", proof())
	do("person.recovery_codes_made", "POST /api/account/two-step/codes", proof())
	do("person.two_step_off", "POST /api/account/two-step/off", proof())
	b.want(200, "", "POST", "/api/backups", nil)
	backups, err := s.store.Backups()
	must(t, err)
	b.want(204, "", "POST", "/api/account/confirm", form{"current": password})
	do("backup.downloaded", "GET /api/backups/{backup}", nil, backups[0].Name)

	// A new server, or the first page of the log would be full.
	s, b = ready(t)
	inbox, gateway := newInbox(t), newGateway(t)
	do("server.email_set_up", "POST /api/settings/email", inbox.form())
	do("server.email_changed", "POST /api/settings/email", inbox.form())
	do("server.email_tested", "POST /api/settings/email/test", nil)
	do("server.email_off", "DELETE /api/settings/email", nil)
	do("server.sms_set_up", "POST /api/settings/sms", gateway.form())
	do("server.sms_changed", "POST /api/settings/sms", gateway.form().with("key", ""))
	do("server.sms_tested", "POST /api/settings/sms/test", form{"to": "0712345678"})
	do("server.sms_limit_changed", "POST /api/settings/sms/limit", fields{"daily_limit": 70})
	do("server.sms_off", "DELETE /api/settings/sms", nil)
	do("business.sms_sender_changed", "POST /api/businesses/{business}/sms-sender", form{"sender": "DUKA"}, string(s.till("Shop").business))
	for _, private := range []string{gatewayKey, gateway.URL, "pay@example.co.ke", "712345678", "127.0.0.1"} {
		if b.activity(); strings.Contains(b.last, private) {
			t.Fatalf("%q is in the activity log", private)
		}
	}

	// A new server, or the first page of the log would be full.
	_, b = ready(t)
	const at = "/api/businesses/{business}"
	h := string(do("business.added", "POST /api/businesses", form{"name": "Shop"})["id"].(string))
	do("business.renamed", "PATCH "+at, form{"name": "Shop 2"}, h)
	do("business.look_changed", "POST "+at+"/color", form{"color": "#007a2c"}, h)
	do("business.look_changed", "POST "+at+"/logo", form{"png": base64.StdEncoding.EncodeToString(aPNG(t, 8))}, h)
	do("business.look_changed", "DELETE "+at+"/logo", nil, h)
	do("business.payments_exported", "GET "+at+"/payments.csv", nil, h)
	n := do("number.added", "POST "+at+"/numbers", form{"name": "Till", "phone": "0712"}, h)["number"].(string)
	do("number.changed", "PATCH "+at+"/numbers/{number}", form{"name": "Till 2", "phone": "0712"}, h, n)
	do("number.phone_replaced", "POST "+at+"/numbers/{number}/replace", nil, h, n)
	k := do("key.added", "POST "+at+"/keys", everyNumber(), h)["id"].(string)
	do("key.removed", "DELETE "+at+"/keys/{key}", nil, h, k)
	hook := everyNumber().with("url", shop.URL+"/s3cret")
	w := do("webhook.added", "POST "+at+"/webhooks", hook, h)["id"].(string)
	do("webhook.started", "POST "+at+"/webhooks/{webhook}/start", nil, h, w)
	do("webhook.paused", "POST "+at+"/webhooks/{webhook}/pause", nil, h, w)
	do("webhook.changed", "PATCH "+at+"/webhooks/{webhook}", hook.with("money_out", true), h, w)
	do("webhook.redirected", "PATCH "+at+"/webhooks/{webhook}", hook.with("url", shop.URL+"/other"), h, w)
	do("webhook.secret_replaced", "POST "+at+"/webhooks/{webhook}/secret", form{"current": password}, h, w)
	do("webhook.sent_again", "POST "+at+"/webhooks/{webhook}/send-again", form{"payment": ""}, h, w)
	do("webhook.removed", "DELETE "+at+"/webhooks/{webhook}", nil, h, w)
	do("number.removed", "DELETE "+at+"/numbers/{number}", nil, h, n)
	for _, private := range []string{"s3cret", shop.URL, email, password, "pck_", "whs_"} {
		if b.activity(); strings.Contains(b.last, private) {
			t.Fatalf("%q is in the activity log", private)
		}
	}

	// A new server, or the first page of the log would be full.
	s, b = ready(t)
	h = string(s.till("Shop").business)
	gateway = newGateway(t)
	b.want(200, "", "POST", "/api/settings/sms", gateway.form())
	who := do("recipient.added", "POST "+at+"/recipients", fields{"people": []form{{"kind": "sms", "name": "s3cret Amina", "address": "0711 000 111"}}, "current": password}, h)["ids"].([]any)[0].(string)
	do("recipient.tested", "POST "+at+"/recipients/{recipient}/test", form{"name": "Big", "text": "s3cret [amount]"}, h, who)
	alert := fields{"name": "Big", "direction": "in", "word": "s3cret", "sms_limit": 20, "actions": []fields{{"recipient": who, "text": "s3cret"}}}
	big := do("alert.added", "POST "+at+"/alerts", alert, h)["id"].(string)
	do("alert.changed", "PATCH "+at+"/alerts/{alert}", alert.with("name", "Bigger"), h, big)
	do("alert.turned_off", "POST "+at+"/alerts/{alert}/pause", nil, h, big)
	do("alert.turned_on", "POST "+at+"/alerts/{alert}/start", nil, h, big)
	do("alert.removed", "DELETE "+at+"/alerts/{alert}", nil, h, big)
	do("recipient.removed", "DELETE "+at+"/recipients/{recipient}", nil, h, who)
	for _, private := range []string{"s3cret", "711000111", "Amina", gateway.URL} {
		if b.activity(); strings.Contains(b.last, private) {
			t.Fatalf("%q is in the activity log", private)
		}
	}

	for route := range (&admin{}).routes() {
		if !strings.HasPrefix(route, "GET ") && !done[route] && unlogged[route] == "" {
			t.Errorf("%s is not in the activity log. Note it, or say why not in unlogged", route)
		}
	}
}

func TestWrongPasswordsAreInTheActivityLog(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	stranger := s.browser("203.0.113.9")
	for range 3 {
		stranger.signIn(401, "wrong_password", email, "not this one")
		stranger.signIn(401, "wrong_password", "s3cret@example.com", "not this one")
	}
	b.want(422, "invalid", "POST", "/api/account/confirm", form{"current": "nor this one"})
	all := b.activity()
	if len(all) != 4 || strings.Contains(b.last, "s3cret") || strings.Contains(b.last, "this one") {
		t.Fatal(b.last)
	}
	for _, v := range all[:3] {
		e := v.(map[string]any)
		switch by := e["by"]; {
		case e["action"] == "person.password_wrong" && by != nil && e["times"] == 1.0:
		case e["action"] == "person.sign_in_failed" && by == nil && e["times"] == 3.0 && e["last_at"] != nil:
		default:
			t.Fatal(e)
		}
	}
}

func TestLeavingDoesNotKeepAWrongPasswordOutOfTheLog(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	people, err := s.store.Owners(t.Context())
	must(t, err)
	ctx, leave := context.WithCancel(t.Context())
	leave()
	a := &admin{Options: Options{Store: s.store, Log: logs.New(&s.log, slog.LevelInfo)}}
	a.wrongPassword(httptest.NewRequestWithContext(ctx, "POST", "/api/session", nil), people[0])
	if e := b.activity()[0].(map[string]any); e["action"] != "person.sign_in_failed" || e["item"] != "Jane" || e["last_at"] != nil {
		t.Fatal(e)
	}
}

func TestActivityComesInPages(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Shop")
	for range pageSize {
		must(t, s.store.Exported(store.By(t.Context(), store.Person{ID: "per_1", Name: "Eve"}), h.business))
	}
	first := b.want(200, "", "GET", "/api/activity", nil)
	entries := first["entries"].([]any)
	if len(entries) != pageSize || first["more"] != true {
		t.Fatal(len(entries))
	}
	last := b.want(200, "", "GET", "/api/activity?before="+entries[pageSize-1].(map[string]any)["id"].(string), nil)
	if rest := last["entries"].([]any); len(rest) != 3 || last["more"] != false { // set up, a business and a number
		t.Fatal(last)
	}
}

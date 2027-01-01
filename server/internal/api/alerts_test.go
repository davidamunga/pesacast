package api

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/alerts"
	"github.com/davidamunga/pesacast/server/internal/logs"
	"github.com/davidamunga/pesacast/server/internal/message"
	"github.com/davidamunga/pesacast/server/internal/store"
)

func amina() fields { return fields{"kind": "sms", "name": "Amina", "address": "0711 000 111"} }

func add(people ...fields) fields { return fields{"people": people, "current": password} }

func (s *site) runAlerts() {
	s.t.Helper()
	now := func() time.Time { return s.now }
	r := alerts.Runner{Store: s.store, Log: logs.New(&s.log, slog.LevelInfo), Now: now, Mail: message.Service{Store: s.store, AllowPrivate: true, Now: now}}
	must(s.t, r.Match(s.t.Context()))
	for _, kind := range []string{store.Email, store.SMS} {
		must(s.t, r.Empty(s.t.Context(), s.t.Context(), kind))
	}
}

func TestRecipients(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Shop")
	jane := fields{"kind": "email", "name": "Jane", "address": "jane@example.com"}
	for field, v := range map[string]any{"kind": "letter", "name": " ", "address": "12"} {
		if got := b.want(422, "invalid", "POST", h.path("/recipients"), add(jane, amina().with(field, v)))["field"]; got != "people.1."+field {
			t.Errorf("%s was blamed on %v", field, got)
		}
	}
	for field, v := range map[string]fields{"people": add(), "current": add(jane).with("current", "wrong"), "people.0.address": add(amina().with("kind", "email"))} {
		if got := b.want(422, "invalid", "POST", h.path("/recipients"), v)["field"]; got != field {
			t.Errorf("%s was blamed on %v", field, got)
		}
	}
	id := b.want(200, "", "POST", h.path("/recipients"), add(amina()))["ids"].([]any)[0].(string)
	if got := b.want(422, "invalid", "POST", h.path("/recipients"), add(jane, amina().with("address", "+254 711 000111"))); got["field"] != "people.1.address" {
		t.Fatal(got)
	}
	if got := b.want(200, "", "GET", h.path("/alerts"), nil)["recipients"].([]any); len(got) != 1 {
		t.Fatal("one of two was added", got)
	}
	test := h.path("/recipients/" + id + "/test")
	b.want(409, "not_set_up", "POST", test, form{"name": "", "text": "x"})
	gate := newGateway(t)
	b.want(200, "", "POST", "/api/settings/sms", gate.form())
	s.now = s.now.Add(time.Hour)
	if got := b.want(422, "invalid", "POST", test, form{"name": "", "text": "[nme]"}); got["field"] != "text" {
		t.Fatal(got)
	}
	if got := b.want(200, "", "POST", test, form{"name": "Big", "text": "[amount] from [name]"}); got["ok"] != true {
		t.Fatal(got)
	}
	last := gate.got[len(gate.got)-1]
	if last["phone"] != "254711000111" || last["message"] != "TEST. This is not a real payment.\n1,000.00 from Test Person" || last["from"] != "BARAKA" {
		t.Fatal(last)
	}
	gate.answers(401)
	s.now = s.now.Add(time.Hour)
	if got := b.want(200, "", "POST", test, form{"name": "", "text": "x"}); got["ok"] != false || got["problem"] != "sign_in" {
		t.Fatal(got)
	}
	r := b.want(200, "", "GET", h.path("/alerts"), nil)["recipients"].([]any)[0].(map[string]any)
	if r["address"] != "+254711000111" || r["tested_at"] == nil {
		t.Fatal(r)
	}
	for _, private := range []string{"711000111", "Amina", "Test Person"} {
		if strings.Contains(s.log.String(), private) {
			t.Errorf("%q is in the log", private)
		}
	}
}

func TestAlerts(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Shop")
	gate, in := newGateway(t), newInbox(t)
	b.want(200, "", "POST", "/api/settings/sms", gate.form())
	b.want(200, "", "POST", "/api/settings/email", in.form())
	ids := b.want(200, "", "POST", h.path("/recipients"), add(amina(), fields{"kind": "email", "name": "Jane", "address": "Jane@Example.com"}))["ids"].([]any)
	sms, mail := ids[0].(string), ids[1].(string)

	both := []fields{{"recipient": sms, "text": "KES [amount] from [name]"}, {"recipient": mail, "text": "[code]\r\nat [time]"}}
	big := fields{"name": "Big", "direction": "in", "lowest": 1_000_000, "sms_limit": 20, "actions": both}
	for what, v := range map[string]struct {
		name  string
		value any
		field string
	}{
		"no name":          {"name", "", "name"},
		"no direction":     {"direction", "", "direction"},
		"an odd account":   {"account", "bank", "account"},
		"no such number":   {"number", "num_none", "number"},
		"nothing":          {"lowest", 0, "lowest"},
		"a highest below":  {"highest", 999, "highest"},
		"the same hours":   {"hours", fields{"from": 8, "to": 8}, "hours"},
		"no such hour":     {"hours", fields{"from": 8, "to": 24}, "hours"},
		"no SMS":           {"sms_limit", 0, "sms_limit"},
		"too many SMS":     {"sms_limit", 51, "sms_limit"},
		"nobody":           {"actions", []fields{}, "actions"},
		"too many":         {"actions", []fields{both[0], both[0], both[0], both[0], both[0], both[0]}, "actions"},
		"a stranger":       {"actions", []fields{{"recipient": "rcp_none", "text": "x"}}, "actions.0.recipient"},
		"the same one":     {"actions", []fields{both[0], both[0]}, "actions.1.recipient"},
		"no text":          {"actions", []fields{both[0], {"recipient": mail, "text": " \n"}}, "actions.1.text"},
		"an unknown blank": {"actions", []fields{{"recipient": sms, "text": "[amont]"}}, "actions.0.text"},
		"a long text":      {"actions", []fields{{"recipient": sms, "text": strings.Repeat("x", maxText+1)}}, "actions.0.text"},
	} {
		if got := b.want(422, "invalid", "POST", h.path("/alerts"), big.with(v.name, v.value))["field"]; got != v.field {
			t.Errorf("%s was blamed on %v", what, got)
		}
	}

	large := func(ref string) func(*store.Payment) {
		return func(p *store.Payment) { p.Ref, p.Amount, p.Account = ref, 1_250_000, "till" }
	}
	h.receive(large("OLD"), as("SMALL"))
	try := fields{"direction": "in", "lowest": 1_000_000, "sms_limit": 20, "actions": []fields{{"kind": "sms", "text": "KES [amount] from [name]"}, {"kind": "email", "text": "[code] 🎉"}}}
	for field, actions := range map[string][]fields{"actions.0.kind": {{"kind": "letter", "text": "x"}}, "actions.0.text": {{"kind": "sms", "text": "[x]"}}, "actions": {{}, {}, {}, {}, {}, {}}} {
		if got := b.want(422, "invalid", "POST", h.path("/alerts/try"), try.with("actions", actions))["field"]; got != field {
			t.Errorf("%s was blamed on %v", field, got)
		}
	}
	if got := b.want(200, "", "POST", h.path("/alerts/try"), try.with("actions", []fields{})); got["matches"] != 1.0 || got["sms"] != 0.0 {
		t.Fatal(got)
	}
	if got := b.want(200, "", "POST", h.path("/alerts/try"), try.with("actions", []fields{{"kind": "sms", "text": "It’s [amount]"}, {"kind": "sms", "text": "🎉"}}))["actions"].([]any); got[0].(map[string]any)["unusual"] != false || got[1].(map[string]any)["unusual"] != true {
		t.Fatal(got)
	}
	got := b.want(200, "", "POST", h.path("/alerts/try"), try)
	if got["matches"] != 1.0 || got["sms"] != 1.0 || got["emails"] != 1.0 || got["actions"].([]any)[0].(map[string]any)["text"] != "KES 12,500.00 from TEST SENDER" {
		t.Fatal(got)
	}
	s.now = s.now.Add(time.Minute)
	id := b.want(200, "", "POST", h.path("/alerts"), big)["id"].(string)
	at := h.path("/alerts/" + id)
	if got := b.want(200, "", "GET", at, nil); got["lowest"] != 1_000_000.0 || got["hours"] != nil || got["paused"] != nil || got["last"] != nil || len(got["actions"].([]any)) != 2 {
		t.Fatal(got)
	}

	before := len(gate.got)
	h.receive(large("NEW"), as("SMALL2"))
	s.runAlerts()
	if len(gate.got) != before+1 || gate.got[before]["message"] != "KES 12,500.00 from TEST SENDER" {
		t.Fatal(gate.got[before:])
	}
	m, text := in.last(t)
	if m.Header.Get("Subject") != "Big" || !strings.Contains(text, "NEW") || !strings.Contains(text, "at 12:01") {
		t.Fatal(m.Header, text)
	}
	if r := b.list(at + "/results"); len(r) != 1 || r[0]["payment"].(map[string]any)["ref"] != "NEW" || len(r[0]["messages"].([]any)) != 2 {
		t.Fatal(r)
	}
	if r := b.list(at + "/results?show=problems"); len(r) != 0 {
		t.Fatal(r)
	}
	gate.answers(500)
	h.receive(large("NEW2"))
	s.runAlerts()
	if r := b.list(at + "/results?show=problems"); len(r) != 1 {
		t.Fatal(r)
	}
	all := b.want(200, "", "GET", h.path("/alerts"), nil)
	if last := all["alerts"].([]any)[0].(map[string]any)["last"].(map[string]any); last["state"] != "unsure" || last["problem"] != "no_receipt" || last["kind"] != "sms" {
		t.Fatal(last)
	}
	if c := all["sms"].(map[string]any); c["ready"] != true || c["daily_limit"] != 50.0 || c["sent_today"] != 3.0 {
		t.Fatal(c)
	}

	hours := fields{"from": 20, "to": 6}
	b.want(204, "", "PATCH", at, big.with("hours", hours).with("number", h.number.ID).with("account", "till"))
	b.want(204, "", "POST", at+"/pause", nil)
	if got := b.want(200, "", "GET", at, nil); got["paused"] != "person" || got["hours"].(map[string]any)["from"] != 20.0 || got["number"] != h.number.ID {
		t.Fatal(got)
	}
	b.want(204, "", "POST", at+"/start", nil)
	b.want(204, "", "DELETE", h.path("/recipients/"+sms), nil)
	b.want(204, "", "DELETE", h.path("/recipients/"+mail), nil)
	if got := b.want(200, "", "GET", at, nil); got["paused"] != "nobody" {
		t.Fatal(got)
	}
	b.want(409, "no_recipient", "POST", at+"/start", nil)
	b.want(204, "", "DELETE", at, nil)
	b.want(404, "not_found", "GET", at, nil)
	for _, private := range []string{"711000111", "Amina", "example.com", "TEST SENDER", "12,500", "NEW"} {
		if strings.Contains(s.log.String(), private) {
			t.Errorf("%q is in the log", private)
		}
	}
}

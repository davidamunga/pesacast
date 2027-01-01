package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// staff adds someone who is given one business, or only some of its numbers, and signs them in.
func (h till) staff(role string, numbers ...string) *browser {
	h.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(h.dir, "pesacast.db"))
	must(h.t, err)
	defer db.Close()
	id := fmt.Sprintf("per_%s_%s_%d", role, h.business, len(numbers))
	address := strings.ToLower(id) + "@example.com"
	do := func(query string, args ...any) {
		h.t.Helper()
		_, err := db.Exec(query, args...)
		must(h.t, err)
	}
	do(`INSERT INTO people (id, name, email, password_hash, role, created_at) SELECT ?, 'Sam', ?, password_hash, 'viewer', 1 FROM people WHERE role = 'owner' LIMIT 1`, id, address)
	do(`INSERT INTO person_businesses (person_id, business_id, every_number) VALUES (?, ?, ?)`, id, h.business, len(numbers) == 0)
	for _, n := range numbers {
		do(`INSERT INTO person_numbers (person_id, business_id, number_id) VALUES (?, ?, ?)`, id, h.business, n)
	}
	b := h.browser("203.0.113.40")
	b.signIn(200, "", address, password)
	do(`UPDATE people SET role = ? WHERE id = ?`, role, id) // after it, so that a role we do not know can be tried too
	return b
}

// everyRole says who may use each route: owner, manager, finance, viewer. "open" needs no sign-in.
// A new route fails the test until it is here.
var everyRole = map[string]string{
	"GET /api/session":                 "open",
	"POST /api/session":                "open",
	"DELETE /api/session":              "open",
	"POST /api/session/passkey":        "open",
	"POST /api/session/passkey/finish": "open",
	"POST /api/setup/check":            "open",
	"POST /api/setup":                  "open",
	"POST /api/reset/check":            "open",
	"POST /api/reset":                  "open",
	"POST /api/join/check":             "open",
	"POST /api/join":                   "open",

	"PATCH /api/account":                          "omfv",
	"POST /api/account/email":                     "omfv",
	"POST /api/account/password":                  "omfv",
	"POST /api/account/confirm":                   "omfv",
	"POST /api/account/confirm/passkey":           "omfv",
	"POST /api/account/confirm/passkey/finish":    "omfv",
	"GET /api/account/sign-in":                    "omfv",
	"POST /api/account/two-step":                  "omfv",
	"POST /api/account/two-step/finish":           "omfv",
	"POST /api/account/two-step/codes":            "omfv",
	"POST /api/account/two-step/off":              "omfv",
	"POST /api/account/passkeys":                  "omfv",
	"POST /api/account/passkeys/finish":           "omfv",
	"POST /api/account/passkeys/{passkey}/remove": "omfv",
	"GET /api/account/devices":                    "omfv",
	"DELETE /api/account/devices":                 "omfv",
	"DELETE /api/account/devices/{device}":        "omfv",

	"GET /api/businesses":                   "omfv",
	"POST /api/businesses":                  "o",
	"GET /api/people":                       "o",
	"PATCH /api/people/{person}":            "o",
	"DELETE /api/people/{person}":           "o",
	"POST /api/people/{person}/reset":       "o",
	"DELETE /api/people/{person}/devices":   "o",
	"POST /api/people/{person}/second-step": "o",
	"POST /api/invites":                     "o",
	"DELETE /api/invites/{invite}":          "o",
	"GET /api/activity":                     "o",
	"GET /api/settings":                     "o",
	"POST /api/settings/address":            "o",
	"POST /api/settings/updates":            "o",
	"POST /api/settings/second-step":        "o",
	"POST /api/settings/sign-ins":           "o",
	"POST /api/settings/updates/check":      "o",
	"GET /api/settings/messages":            "o",
	"POST /api/settings/email":              "o",
	"DELETE /api/settings/email":            "o",
	"POST /api/settings/email/test":         "o",
	"POST /api/settings/sms":                "o",
	"DELETE /api/settings/sms":              "o",
	"POST /api/settings/sms/test":           "o",
	"POST /api/settings/sms/limit":          "o",
	"POST /api/backups":                     "o",
	"GET /api/backups/{backup}":             "o",

	"PATCH /api/businesses/{business}":                         "om",
	"POST /api/businesses/{business}/sms-sender":               "o",
	"POST /api/businesses/{business}/color":                    "om",
	"GET /api/businesses/{business}/logo":                      "omfv",
	"POST /api/businesses/{business}/logo":                     "om",
	"DELETE /api/businesses/{business}/logo":                   "om",
	"GET /api/businesses/{business}/numbers":                   "omfv",
	"POST /api/businesses/{business}/numbers":                  "om",
	"GET /api/businesses/{business}/numbers/{number}":          "omfv",
	"PATCH /api/businesses/{business}/numbers/{number}":        "om",
	"POST /api/businesses/{business}/numbers/{number}/replace": "om",
	"DELETE /api/businesses/{business}/numbers/{number}":       "o",

	"GET /api/businesses/{business}/live":               "omfv",
	"GET /api/businesses/{business}/payments":           "omfv",
	"POST /api/businesses/{business}/payments/search":   "omfv",
	"GET /api/businesses/{business}/payments/{payment}": "omfv",
	"GET /api/businesses/{business}/totals":             "omf",
	"GET /api/businesses/{business}/payments.csv":       "omf",

	"GET /api/businesses/{business}/integrations":                   "o",
	"POST /api/businesses/{business}/keys":                          "o",
	"DELETE /api/businesses/{business}/keys/{key}":                  "o",
	"POST /api/businesses/{business}/webhooks":                      "o",
	"GET /api/businesses/{business}/webhooks/{webhook}":             "o",
	"PATCH /api/businesses/{business}/webhooks/{webhook}":           "o",
	"DELETE /api/businesses/{business}/webhooks/{webhook}":          "o",
	"POST /api/businesses/{business}/webhooks/{webhook}/secret":     "o",
	"POST /api/businesses/{business}/webhooks/{webhook}/start":      "o",
	"POST /api/businesses/{business}/webhooks/{webhook}/pause":      "o",
	"GET /api/businesses/{business}/webhooks/{webhook}/deliveries":  "o",
	"POST /api/businesses/{business}/webhooks/{webhook}/send-again": "o",
	"GET /api/businesses/{business}/alerts":                         "o",
	"POST /api/businesses/{business}/alerts":                        "o",
	"POST /api/businesses/{business}/alerts/try":                    "o",
	"GET /api/businesses/{business}/alerts/{alert}":                 "o",
	"PATCH /api/businesses/{business}/alerts/{alert}":               "o",
	"DELETE /api/businesses/{business}/alerts/{alert}":              "o",
	"POST /api/businesses/{business}/alerts/{alert}/start":          "o",
	"POST /api/businesses/{business}/alerts/{alert}/pause":          "o",
	"GET /api/businesses/{business}/alerts/{alert}/results":         "o",
	"POST /api/businesses/{business}/recipients":                    "o",
	"DELETE /api/businesses/{business}/recipients/{recipient}":      "o",
	"POST /api/businesses/{business}/recipients/{recipient}/test":   "o",
}

func TestEveryRouteAsEveryRole(t *testing.T) {
	t.Parallel()
	s, owner := ready(t)
	mine, other := s.till("Mine"), s.till("Other")
	people := map[string]*browser{"o": owner, "m": mine.staff(store.Manager), "f": mine.staff(store.Finance), "v": mine.staff(store.Viewer)}
	routes := (&admin{}).routes()
	for route := range everyRole {
		if routes[route] == nil {
			t.Errorf("%s is not a route", route)
		}
	}
	for route := range routes {
		who, known := everyRole[route]
		if !known {
			t.Errorf("say in everyRole who may use %s", route)
			continue
		}
		if who == "open" {
			continue
		}
		method, path, _ := strings.Cut(route, " ")
		// Those that would work with a name alone need a form that fits.
		var body any
		switch op, _ := s.contract.at("#/paths", path, strings.ToLower(method)); {
		case strings.HasSuffix(path, "/search"):
			body = form{"text": "x"}
		case strings.HasSuffix(path, "/color"):
			body = form{"color": "#007a2c"}
		case strings.HasSuffix(path, "/updates"):
			body = fields{"automatic": true}
		case strings.HasSuffix(path, "/sms-sender"):
			body = form{"sender": "x"}
		case op["requestBody"] != nil:
			body = form{"name": "x"}
		}
		s.browser("203.0.113.5").want(401, "signed_out", method, path, body)

		about := strings.Contains(path, "{business}")
		in := func(b store.BusinessID) string {
			return strings.NewReplacer("{business}", string(b), "{person}", "per_none", "{passkey}", "pk_none", "{", "", "}", "").Replace(path)
		}
		for role, b := range people {
			if !strings.Contains(who, role) {
				b.want(403, "not_allowed", method, in(mine.business), body)
				continue
			}
			if strings.HasSuffix(path, "/live") { // it goes on until the page leaves
				b.change = func(r *http.Request) {
					ctx, stop := context.WithTimeout(r.Context(), 200*time.Millisecond)
					t.Cleanup(stop)
					*r = *r.WithContext(ctx)
				}
			}
			res, answer := b.send(method, in(mine.business), body)
			if answer["code"] == "signed_out" || answer["code"] == "not_allowed" || res.StatusCode >= 500 {
				t.Errorf("%s as %s: %d %v", route, role, res.StatusCode, answer)
			}
			b.change = nil
			// A business they were not given looks like one that does not exist.
			if about && role != "o" {
				b.want(404, "not_found", method, in(other.business), body)
				b.want(404, "not_found", method, in("biz_none"), body)
			}
		}
	}
}

// One that this version does not know, for example after going back to it from a newer one.
func TestAnUnknownRoleCanDoNothing(t *testing.T) {
	t.Parallel()
	s, _ := ready(t)
	h := s.till("Shop")
	b := h.staff("unknown")
	for route, who := range everyRole {
		method, path, _ := strings.Cut(route, " ")
		if who != "open" && !strings.HasPrefix(path, "/api/account") {
			b.want(403, "not_allowed", method, strings.Replace(path, "{business}", string(h.business), 1), form{"name": "x"})
		}
	}
}

func TestStaffSeeOnlyTheirPayments(t *testing.T) {
	t.Parallel()
	s, owner := ready(t)
	h := s.till("Shop")
	second, err := s.store.AddNumber(t.Context(), h.business, "Till B", "2")
	must(t, err)
	sender, err := s.store.AddSender(t.Context(), h.business, second.ID)
	must(t, err)
	balance, cost := int64(777_700), int64(3_300)
	start := time.Date(2026, 12, 29, 0, 0, 0, 0, payment.Nairobi)
	pay := func(ref, direction string, at time.Time) func(*store.Payment) {
		return func(p *store.Payment) {
			p.Ref, p.Direction, p.Time, p.Balance, p.Cost = ref, direction, at, &balance, &cost
		}
	}
	h.receive(pay("NOW", "received", s.now), pay("SENT", "sent", s.now), pay("MOVED", "deposited", s.now),
		pay("WEEKAGO", "received", start.Add(-7*day)), pay("OLDER", "received", start.Add(-7*day-time.Second)))
	b := h
	b.sender = sender
	b.receive(pay("ELSEWHERE", "received", s.now))
	s.till("Another shop").receive(pay("STRANGER", "received", s.now))

	ids := map[string]string{}
	refs := func(b *browser, method, path string, body any) string {
		t.Helper()
		var out []string
		for _, p := range b.want(200, "", method, h.path(path), body)["payments"].([]any) {
			p := p.(map[string]any)
			ids[p["ref"].(string)] = p["id"].(string)
			out = append(out, p["ref"].(string))
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	if got := refs(owner, "GET", "/payments", nil); got != "ELSEWHERE MOVED NOW OLDER SENT WEEKAGO" {
		t.Fatal(got)
	}
	viewer, finance := h.staff(store.Viewer, h.number.ID), h.staff(store.Finance, h.number.ID)
	for _, c := range []struct {
		who  *browser
		sees string
	}{{viewer, "NOW WEEKAGO"}, {finance, "MOVED NOW OLDER SENT WEEKAGO"}} {
		// 500 finds all by their amount, through the OR in the query.
		for _, got := range []string{refs(c.who, "GET", "/payments", nil), refs(c.who, "POST", "/payments/search", form{"text": "500"})} {
			if got != c.sees {
				t.Errorf("%q, not %q", got, c.sees)
			}
		}
		for ref, id := range ids {
			if slices.Contains(strings.Fields(c.sees), ref) {
				c.who.want(200, "", "GET", h.path("/payments/"+id), nil)
			} else {
				c.who.want(404, "not_found", "GET", h.path("/payments/"+id), nil)
				if got := refs(c.who, "POST", "/payments/search", form{"text": ref}); got != "" {
					t.Error("found", got)
				}
			}
		}
		if got := refs(c.who, "GET", "/payments?number="+second.ID, nil); got != "" {
			t.Error(got)
		}
		if all := c.who.list(h.path("/numbers")); len(all) != 1 || all[0]["id"] != h.number.ID {
			t.Error(all)
		}
		c.who.want(404, "not_found", "GET", h.path("/numbers/"+second.ID), nil)
	}
	for _, path := range []string{"/payments", "/payments/" + ids["NOW"], "/numbers/" + h.number.ID} {
		if viewer.want(200, "", "GET", h.path(path), nil); !strings.Contains(viewer.last, "NOW") || strings.Contains(viewer.last, "balance") || strings.Contains(viewer.last, "cost") {
			t.Error(path, viewer.last)
		}
	}
	if finance.want(200, "", "GET", h.path("/payments/"+ids["NOW"]), nil); !strings.Contains(finance.last, `"balance":777700`) || !strings.Contains(finance.last, `"cost":3300`) {
		t.Error(finance.last)
	}

	// Totals, and the list of businesses, count only their number.
	total := finance.want(200, "", "GET", h.path("/totals"), nil)
	if total["received"] != 50_000.0 || total["before_so_far"] != 50_000.0 || len(total["numbers"].([]any)) != 1 || total["latest"].(map[string]any)["ref"] != "NOW" ||
		total["accounts"].([]any)[0].(map[string]any)["count"] != 1.0 {
		t.Error(finance.last)
	}
	if all := finance.list("/api/businesses"); len(all) != 1 || all[0]["received"] != 50_000.0 || all[0]["numbers"] != 1.0 {
		t.Error(all)
	}
	if all := viewer.list("/api/businesses"); len(all) != 1 || all[0]["received"] != nil || all[0]["till"] != nil {
		t.Error(all)
	}
	manager, _ := owner.joins("whole", "manager", sees(h.business))
	part, _ := owner.joins("part", "manager", sees(h.business, h.number.ID))
	for who, may := range map[*browser]bool{owner: true, manager: true, part: false, finance: false, viewer: false} {
		if all := who.list("/api/businesses"); all[0]["manage"] != may {
			t.Error("manage must be", may, all)
		}
	}
	if all := owner.list("/api/businesses"); len(all) != 2 || all[0]["received"] != 100_000.0 || all[0]["numbers"] != 2.0 {
		t.Error(all)
	}
	if _, file := finance.raw(h.path("/payments.csv")); !strings.Contains(file, "OLDER") || strings.Contains(file, "ELSEWHERE") {
		t.Error(file)
	}
}

func TestAManagerOfSomeNumbersDoesNotRunTheBusiness(t *testing.T) {
	t.Parallel()
	s, _ := ready(t)
	h := s.till("Shop")
	second, err := s.store.AddNumber(t.Context(), h.business, "Till B", "2")
	must(t, err)
	number := form{"name": "Till", "phone": "0712"}

	some := h.staff(store.Manager, h.number.ID)
	some.want(204, "", "PATCH", h.path("/numbers/"+h.number.ID), number)
	some.want(200, "", "POST", h.path("/numbers/"+h.number.ID+"/replace"), nil)
	some.want(404, "not_found", "PATCH", h.path("/numbers/"+second.ID), number)
	some.want(404, "not_found", "POST", h.path("/numbers/"+second.ID+"/replace"), nil)
	some.want(403, "not_allowed", "POST", h.path("/numbers"), number)
	some.want(403, "not_allowed", "PATCH", h.path(""), form{"name": "Mine"})
	if n, err := s.store.Number(t.Context(), h.business, second.ID); err != nil || n.Name != "Till B" || n.Waiting {
		t.Fatal(n, err)
	}

	all := h.staff(store.Manager)
	added := all.want(200, "", "POST", h.path("/numbers"), number)["number"].(string)
	all.want(200, "", "GET", h.path("/numbers/"+added), nil)
	all.want(204, "", "PATCH", h.path(""), form{"name": "Mine"})
}

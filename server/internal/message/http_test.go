package message

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/davidamunga/pesacast/server/internal/deliver"
)

var sms = SMS{To: "+254712345678", Text: `Karibu "Zoë" & co, {to} \ 100%`}

func gateway(t *testing.T, answer http.HandlerFunc) HTTP {
	t.Helper()
	s := httptest.NewServer(answer)
	t.Cleanup(s.Close)
	return HTTP{URL: s.URL + "/send", Format: JSON, Body: json.RawMessage(`{"phone": "{to}", "message": "{text}"}`), AllowPrivate: true}
}

func TestAnSMSGoesOutAsTheProviderWantsIt(t *testing.T) {
	var body []byte
	var r *http.Request
	h := gateway(t, func(_ http.ResponseWriter, in *http.Request) { r = in; body, _ = io.ReadAll(in.Body) })
	h.Headers, h.Key = map[string]string{"Authorization": "Bearer {key}"}, "k3y"
	h.Body = json.RawMessage(`{"sender": "SHOP", "id": 12345678901234567890, "to": ["+{to}"], "sms": {"text": "{text}"}}`)
	if got := h.SendSMS(t.Context(), sms); !got.OK || got.Status != 200 {
		t.Fatalf("%+v", got)
	}
	var sent struct {
		Sender string
		ID     json.Number
		To     []string
		SMS    struct{ Text string }
	}
	if err := json.Unmarshal(body, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Sender != "SHOP" || sent.ID != "12345678901234567890" || len(sent.To) != 1 || sent.To[0] != sms.To || sent.SMS.Text != sms.Text {
		t.Errorf("sent %s", body)
	}
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "Bearer k3y" {
		t.Errorf("%s %v", r.Method, r.Header)
	}

	h.Format, h.Body = Form, json.RawMessage(`{"to": "{to}", "message": "{text}"}`)
	if got := h.SendSMS(t.Context(), sms); !got.OK {
		t.Fatalf("%+v", got)
	}
	form, err := url.ParseQuery(string(body))
	if err != nil || len(form) != 2 || form.Get("to") != "254712345678" || form.Get("message") != sms.Text || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Errorf("sent %s, %v", body, err)
	}
}

func TestWhatAnSMSProviderAnswersCounts(t *testing.T) {
	yes := &Success{Field: "status", Is: []string{"true", "ok"}}
	deep := &Success{Field: "data.recipients.0.code", Is: []string{"101"}}
	for name, c := range map[string]struct {
		status  int
		answer  string
		success *Success
		want    Result
	}{
		"any 2xx":             {201, ``, nil, Result{OK: true, Status: 201}},
		"says yes":            {200, `{"status": true}`, yes, Result{OK: true, Status: 200}},
		"says yes, deep":      {200, `{"data": {"recipients": [{"code": 101}]}}`, deep, Result{OK: true, Status: 200}},
		"says no with a 200":  {200, `{"status": false}`, yes, Result{Status: 200, Problem: ProblemRefused}},
		"says something else": {200, `{"result": 1}`, yes, Result{Status: 200, Problem: ProblemNoReceipt}},
		"nobody in the list":  {200, `{"data": {"recipients": []}}`, deep, Result{Status: 200, Problem: ProblemNoReceipt}},
		"not json":            {200, `<html>`, yes, Result{Status: 200, Problem: ProblemNoReceipt}},
		"wrong key":           {401, ``, nil, Result{Status: 401, Problem: ProblemSignIn}},
		"bad number":          {422, ``, nil, Result{Status: 422, Problem: ProblemRefused}},
		"too many":            {429, ``, nil, Result{Status: 429, Problem: ProblemRefused, Again: true}},
		"broken":              {500, ``, nil, Result{Status: 500, Problem: ProblemNoReceipt}},
		"moved":               {302, ``, nil, Result{Status: 302, Problem: ProblemRefused}},
	} {
		t.Run(name, func(t *testing.T) {
			h := gateway(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(c.status)
				io.WriteString(w, c.answer)
			})
			h.Success = c.success
			if got := h.SendSMS(t.Context(), sms); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAnSMSThatMayHaveBeenSentIsNotSentAgain(t *testing.T) {
	h := gateway(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		panic(http.ErrAbortHandler) // hangs up without an answer
	})
	if got := h.SendSMS(t.Context(), sms); got != failed(ProblemNoReceipt) {
		t.Errorf("%+v", got)
	}

	gone := httptest.NewServer(nil)
	gone.Close()
	h.URL = gone.URL
	if got := h.SendSMS(t.Context(), sms); got != (Result{Problem: deliver.ProblemUnreachable, Again: true}) {
		t.Errorf("%+v", got)
	}
}

func TestSMSSettingsThatCannotWorkAreRefused(t *testing.T) {
	good := HTTP{URL: "https://sms.example.com/send", Format: JSON, Body: json.RawMessage(`{"to": "{to}", "text": "{text}"}`)}
	if good.Check() != nil {
		t.Fatal("the good one is refused")
	}
	for name, change := range map[string]func(*HTTP){
		"no encryption":    func(h *HTTP) { h.URL = "http://sms.example.com/send" },
		"private address":  func(h *HTTP) { h.URL = "https://10.0.0.1/send" },
		"cloud address":    func(h *HTTP) { h.URL, h.AllowPrivate = "http://169.254.169.254/", true },
		"no number":        func(h *HTTP) { h.Body = json.RawMessage(`{"text": "{text}"}`) },
		"no text":          func(h *HTTP) { h.Body = json.RawMessage(`{"to": "{to}"}`) },
		"not json":         func(h *HTTP) { h.Body = json.RawMessage(`to={to}&text={text}`) },
		"more after it":    func(h *HTTP) { h.Body = json.RawMessage(`{"to": "{to}", "text": "{text}"} {}`) },
		"a list in a form": func(h *HTTP) { h.Format, h.Body = Form, json.RawMessage(`{"to": ["{to}"], "text": "{text}"}`) },
		"format":           func(h *HTTP) { h.Format = "xml" },
		"adds a header":    func(h *HTTP) { h.Headers = map[string]string{"X-Key": "a\r\nX-Other: b"} },
		"our header":       func(h *HTTP) { h.Headers = map[string]string{"host": "other.example.com"} },
		"key is unused":    func(h *HTTP) { h.Key = "k3y" },
		"no key":           func(h *HTTP) { h.Headers = map[string]string{"X-Key": "{key}"} },
		"key and password": func(h *HTTP) { h.Key, h.Username, h.Password = "k3y", "njeri", "s3cret" },
		"no password":      func(h *HTTP) { h.Username = "njeri" },
		"two sign-ins": func(h *HTTP) {
			h.Username, h.Password, h.Headers = "njeri", "s3cret", map[string]string{"authorization": "x"}
		},
		"numbers":       func(h *HTTP) { h.Numbers = "roman" },
		"empty success": func(h *HTTP) { h.Success = &Success{Field: "status"} },
	} {
		h := good
		change(&h)
		if h.Check() == nil {
			t.Errorf("%s: taken", name)
		}
		if r := h.SendSMS(t.Context(), sms); r != failed(ProblemSettings) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	for _, m := range []SMS{{To: "0712345678", Text: "Hi"}, {To: "+254712345678"}, {To: "+254 712 345 678", Text: "Hi"}} {
		if r := good.SendSMS(t.Context(), m); r != failed(ProblemMessage) {
			t.Errorf("%+v: %+v", m, r)
		}
	}
}

func TestTheKeyAndSenderGoWhereTheyBelong(t *testing.T) {
	var body string
	var r *http.Request
	h := gateway(t, func(_ http.ResponseWriter, in *http.Request) { r = in; b, _ := io.ReadAll(in.Body); body = string(b) })
	h.Key = `k"3y`
	h.Body = json.RawMessage(`{"apikey": "{key}", "to": "{to}", "text": "{text}", "from": "{sender}"}`)
	m := SMS{To: "+254712345678", Text: "Hi {key} {sender} & <co>", Sender: "BARAKA"}
	for numbers, want := range map[string]string{Plain: "254712345678", Plus: "+254712345678", Local: "0712345678"} {
		h.Numbers = numbers
		if got := h.SendSMS(t.Context(), m); !got.OK {
			t.Fatalf("%q: %+v", numbers, got)
		}
		var sent map[string]string
		if err := json.Unmarshal([]byte(body), &sent); err != nil {
			t.Fatal(err)
		}
		if sent["to"] != want || sent["apikey"] != h.Key || sent["from"] != "BARAKA" || sent["text"] != m.Text {
			t.Errorf("%q: sent %s", numbers, body)
		}
	}
	h.Numbers = Local
	if got := h.SendSMS(t.Context(), SMS{To: "+256712345678", Text: "Hi", Sender: "BARAKA"}); got != failed(ProblemMessage) {
		t.Errorf("a number of another country: %+v", got)
	}
	if got := h.SendSMS(t.Context(), SMS{To: m.To, Text: "Hi"}); got != failed(ProblemMessage) {
		t.Errorf("no sender: %+v", got)
	}

	h.Key, h.Username, h.Password = "", "njeri", "s3cret"
	h.Body = json.RawMessage(`{"to": "{to}", "text": "{text}"}`)
	if got := h.SendSMS(t.Context(), m); !got.OK {
		t.Fatalf("%+v", got)
	}
	if user, password, _ := r.BasicAuth(); user != "njeri" || password != "s3cret" {
		t.Errorf("signed in as %q", user)
	}
}

func TestTheRequestIsShownWithoutItsSecrets(t *testing.T) {
	h := HTTP{URL: "https://sms.example.com/send", Key: "k3y-secret", Headers: map[string]string{"Authorization": "Bearer {key}"}, Format: JSON,
		Body: json.RawMessage(`{"phone": "{to}", "apikey": "{key}", "message": "{text}", "sender": "{sender}"}`)}
	m := SMS{To: "+254712345678", Text: "A & B", Sender: "BARAKA"}
	want := `POST https://sms.example.com/send
Authorization: Bearer [hidden]
Content-Type: application/json

{
  "apikey": "[hidden]",
  "message": "A & B",
  "phone": "254712345678",
  "sender": "BARAKA"
}`
	if got := h.Show(m); got != want {
		t.Errorf("got %s", got)
	}
	h.Format, h.Key, h.Username, h.Password, h.Headers = Form, "", "njeri", "s3cret", nil
	h.Body = json.RawMessage(`{"to": "{to}", "message": "{text}"}`)
	want = `POST https://sms.example.com/send
Authorization: Basic [hidden]
Content-Type: application/x-www-form-urlencoded

message = A & B
to = 254712345678`
	if got := h.Show(m); got != want {
		t.Errorf("got %s", got)
	}
}

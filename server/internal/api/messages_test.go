package api

import (
	"bufio"
	"encoding/json"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/pesacast/server/internal/store"
)

// inbox is an email server on this computer, without encryption. Package message tests the rest.
type inbox struct {
	port int
	mu   sync.Mutex
	got  []string
	no   string // what it answers after a recipient
}

func newInbox(t *testing.T) *inbox {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { l.Close() })
	in := &inbox{port: l.Addr().(*net.TCPAddr).Port}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go in.serve(c)
		}
	}()
	return in
}

func (in *inbox) serve(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(c)
	say := func(s string) { io.WriteString(c, s+"\r\n") }
	say("220 hello")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		in.mu.Lock()
		no := in.no
		in.mu.Unlock()
		switch verb := strings.ToUpper(strings.TrimSpace(line)); {
		case strings.HasPrefix(verb, "RCPT") && no != "":
			say(no)
		case verb == "DATA":
			say("354 go")
			var all strings.Builder
			for {
				line, err := r.ReadString('\n')
				if err != nil || line == ".\r\n" {
					break
				}
				all.WriteString(line)
			}
			in.mu.Lock()
			in.got = append(in.got, all.String())
			in.mu.Unlock()
			say("250 taken")
		case verb == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (in *inbox) refuse(with string) { in.mu.Lock(); in.no = with; in.mu.Unlock() }

func (in *inbox) last(t *testing.T) (*mail.Message, string) {
	t.Helper()
	in.mu.Lock()
	defer in.mu.Unlock()
	if len(in.got) == 0 {
		t.Fatal("no email arrived")
	}
	m, err := mail.ReadMessage(strings.NewReader(in.got[len(in.got)-1]))
	must(t, err)
	text, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	must(t, err)
	return m, strings.ReplaceAll(string(text), "\r\n", "\n")
}

func (in *inbox) form() fields {
	return fields{"host": "127.0.0.1", "port": in.port, "security": "none", "username": "", "password": "", "from_name": "Baraka", "from": "pay@example.co.ke", "to": "me@example.com", "current": password}
}

const gatewayKey = "s3cret-gateway-key"

// smsGateway takes SMS as a provider does.
type smsGateway struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	got    []map[string]string
	auth   []string
}

func newGateway(t *testing.T) *smsGateway {
	t.Helper()
	g := &smsGateway{status: 200}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		var m map[string]string
		json.NewDecoder(r.Body).Decode(&m)
		g.got, g.auth = append(g.got, m), append(g.auth, r.Header.Get("Authorization"))
		w.WriteHeader(g.status)
	}))
	t.Cleanup(g.Close)
	return g
}

func (g *smsGateway) answers(status int) { g.mu.Lock(); g.status = status; g.mu.Unlock() }

const typedBody = "{\n  \"phone\": \"{to}\",\n  \"message\": \"{text}\",\n  \"from\": \"{sender}\"\n}"

func (g *smsGateway) form() fields {
	return fields{"url": g.URL + "/send", "sign_in": "key", "key": gatewayKey, "username": "", "password": "", "key_in": "header", "header": "Authorization", "header_value": "Bearer {key}",
		"format": "json", "body": typedBody, "sender": "BARAKA", "success_field": "", "success_is": "", "numbers": "plain", "daily_limit": 50, "to": "0712 345 678", "current": password}
}

func (b *browser) messages(kind string) map[string]any {
	b.t.Helper()
	m, _ := b.want(200, "", "GET", "/api/settings/messages", nil)[kind].(map[string]any)
	return m
}

func TestSettingUpEmail(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	in := newInbox(t)
	if b.messages("email") != nil {
		t.Fatal(b.last)
	}
	b.want(404, "not_found", "POST", "/api/settings/email/test", nil)
	for field, v := range map[string]any{"host": "smtp.example.com/x", "port": 0, "security": "maybe", "username": "njeri", "from": "nobody", "to": "nobody", "current": "wrong"} {
		if got := b.want(422, "invalid", "POST", "/api/settings/email", in.form().with(field, v))["field"]; got != field {
			t.Errorf("%s was blamed on %v", field, got)
		}
	}

	in.refuse("550 no")
	if got := b.want(200, "", "POST", "/api/settings/email", in.form()); got["ok"] != false || got["problem"] != "refused" || got["status"] != 550.0 {
		t.Fatal(got)
	}
	if b.messages("email") != nil {
		t.Fatal("it was saved after a failed test")
	}
	in.refuse("")
	if got := b.want(200, "", "POST", "/api/settings/email", in.form()); got["ok"] != true {
		t.Fatal(got)
	}
	m, text := in.last(t)
	if m.Header.Get("To") != "<me@example.com>" && m.Header.Get("To") != "me@example.com" || !strings.Contains(text, "This is a test from PesaCast.") {
		t.Fatal(m.Header, text)
	}
	got := b.messages("email")
	if got["from"] != "pay@example.co.ke" || got["from_name"] != "Baraka" || got["sent_today"] != 1.0 || got["problem"] != nil {
		t.Fatal(got)
	}

	// A later test that fails is remembered, and one that works ends that.
	in.refuse("550 no")
	b.want(200, "", "POST", "/api/settings/email/test", nil)
	if got := b.messages("email"); got["problem"] != "refused" || got["sent_today"] != 1.0 {
		t.Fatal(got)
	}
	in.refuse("")
	b.want(200, "", "POST", "/api/settings/email/test", nil)
	if m, _ := in.last(t); !strings.Contains(m.Header.Get("To"), email) {
		t.Fatal(m.Header)
	}
	if got := b.messages("email"); got["problem"] != nil || got["sent_today"] != 2.0 {
		t.Fatal(got)
	}
	b.want(204, "", "DELETE", "/api/settings/email", nil)
	b.want(404, "not_found", "DELETE", "/api/settings/email", nil)
	for _, private := range []string{"example.co", "example.com", "127.0.0.1"} {
		if strings.Contains(s.log.String(), private) {
			t.Fatalf("%q is in the log", private)
		}
	}
}

func TestASavedEmailPasswordStaysWithItsServer(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	must(t, s.store.SetProvider(t.Context(), store.Provider{Kind: store.Email, Adapter: "smtp", Settings: []byte(`{"host":"smtp.example.com","port":587,"security":"starttls","username":"njeri","password":"s3cret","from":"pay@example.co.ke"}`)}, s.now))
	b.want(200, "", "GET", "/api/settings/messages", nil)
	if strings.Contains(b.last, "s3cret") {
		t.Fatal("the password was sent to the page")
	}
	form := fields{"host": "evil.example.com", "port": 587, "security": "starttls", "username": "njeri", "password": "", "from_name": "", "from": "pay@example.co.ke", "to": "me@example.com", "current": password}
	if got := b.want(422, "invalid", "POST", "/api/settings/email", form); got["field"] != "password" {
		t.Fatal(got)
	}
}

func TestSettingUpSMS(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	g := newGateway(t)
	h := s.till("Shop")
	long := strings.Repeat("x", 21)
	for _, c := range []struct {
		change string
		to     any
		field  string
	}{
		{"url", "sms.example.com", "url"}, {"key", "", "key"}, {"sign_in", "", "sign_in"}, {"sign_in", "password", "username"}, {"key_in", "", "key_in"}, {"key_in", "body", "body"},
		{"header", "Host", "header"}, {"header", "a b", "header"}, {"header_value", "Bearer", "header_value"}, {"header_value", "Bearer {key} " + gatewayKey, "header_value"},
		{"body", "{", "body"}, {"body", "null", "body"}, {"body", `{"text": "{text}"}`, "body"}, {"body", `{"to": "{to}"}`, "body"},
		{"body", `{"to": "{to}", "text": "{text}", "apikey": "` + gatewayKey + `"}`, "body"},
		{"sender", "", "sender"}, {"sender", long, "sender"}, {"success_field", "status", "success_is"}, {"numbers", "", "numbers"}, {"daily_limit", 0, "daily_limit"},
		{"to", "12", "to"}, {"to", "0712 E45 678", "to"}, {"current", "wrong", "current"},
	} {
		if got := b.want(422, "invalid", "POST", "/api/settings/sms", g.form().with(c.change, c.to))["field"]; got != c.field {
			t.Errorf("%s %v was blamed on %v", c.change, c.to, got)
		}
	}
	if len(g.got) != 0 {
		t.Fatal("something was sent")
	}

	g.answers(401)
	got := b.want(200, "", "POST", "/api/settings/sms", g.form())
	if got["ok"] != false || got["problem"] != "sign_in" || !strings.Contains(got["request"].(string), "Bearer [hidden]") || strings.Contains(b.last, gatewayKey) {
		t.Fatal(got)
	}
	if b.messages("sms") != nil {
		t.Fatal("it was saved after a failed test")
	}
	g.answers(200)
	if got := b.want(200, "", "POST", "/api/settings/sms", g.form()); got["ok"] != true || got["request"] != nil {
		t.Fatal(got)
	}
	if m, auth := g.got[1], g.auth[1]; m["phone"] != "254712345678" || m["message"] != "This is a test from PesaCast." || m["from"] != "BARAKA" || auth != "Bearer "+gatewayKey {
		t.Fatal(m, auth)
	}
	now := b.messages("sms")
	if now["body"] != typedBody || now["header_value"] != "Bearer {key}" || now["sent_today"] != 1.0 || now["numbers"] != "plain" || strings.Contains(b.last, gatewayKey) {
		t.Fatal(b.last)
	}

	// The saved key works for changes, but does not go to another address.
	if got := b.want(422, "invalid", "POST", "/api/settings/sms", g.form().with("key", "").with("url", "https://evil.example.com/send")); got["field"] != "key" {
		t.Fatal(got)
	}
	b.want(200, "", "POST", "/api/settings/sms", g.form().with("key", "").with("sender", "DUKA"))
	if g.auth[2] != "Bearer "+gatewayKey || g.got[2]["from"] != "DUKA" {
		t.Fatal(g.got[2], g.auth[2])
	}

	// A business can have its own name.
	b.want(422, "invalid", "POST", h.path("/sms-sender"), form{"sender": long})
	b.want(204, "", "POST", h.path("/sms-sender"), form{"sender": "SHOP"})
	b.want(422, "invalid", "POST", "/api/settings/sms/test", form{"to": ""})
	b.want(404, "not_found", "POST", "/api/settings/sms/test", form{"to": "0712345678", "business": "biz_none"})
	b.want(200, "", "POST", "/api/settings/sms/test", form{"to": "+256 712 345 678", "business": string(h.business)})
	if m := g.got[3]; m["from"] != "SHOP" || m["phone"] != "256712345678" {
		t.Fatal(m)
	}
	// Whole numbers, because the time of a log line can hold "712" too.
	for _, private := range []string{gatewayKey, "712345678", "712 345 678", "E45 678", g.URL, "SHOP", "DUKA"} {
		if strings.Contains(s.log.String(), private) {
			t.Fatalf("%q is in the log", private)
		}
	}
}

func TestTheDailyLimitOfSMS(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	g := newGateway(t)
	b.want(200, "", "POST", "/api/settings/sms", g.form().with("daily_limit", 2))
	try := form{"to": "0712345678"}
	g.answers(401) // did not go out, so it does not count
	b.want(200, "", "POST", "/api/settings/sms/test", try)
	g.answers(200)
	b.want(200, "", "POST", "/api/settings/sms/test", try)
	b.want(409, "limit", "POST", "/api/settings/sms/test", try)
	if got := b.want(422, "invalid", "POST", "/api/settings/sms", g.form().with("daily_limit", 2)); got["field"] != "daily_limit" {
		t.Fatal(got)
	}
	// Setting it up again is no way around it.
	b.want(204, "", "DELETE", "/api/settings/sms", nil)
	b.want(422, "invalid", "POST", "/api/settings/sms", g.form().with("daily_limit", 2))
	b.want(200, "", "POST", "/api/settings/sms", g.form().with("daily_limit", 3))
	b.want(422, "invalid", "POST", "/api/settings/sms/limit", fields{"daily_limit": 0})
	b.want(204, "", "POST", "/api/settings/sms/limit", fields{"daily_limit": 4})
	b.want(200, "", "POST", "/api/settings/sms/test", try)
	b.want(409, "limit", "POST", "/api/settings/sms/test", try)
	s.now = s.now.Add(12 * time.Hour) // 9 PM here, and midnight in Kenya
	b.signIn(200, "", email, password)
	b.want(200, "", "POST", "/api/settings/sms/test", try)
	if got := b.messages("sms"); got["sent_today"] != 1.0 || len(g.got) != 6 {
		t.Fatal(got, len(g.got))
	}
}

func TestInvitingByEmail(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	in := newInbox(t)
	one, two := s.till("Shop"), s.till("Kiosk")
	invite := gets("viewer", sees(one.business)).with("name", "Grace W").with("email", "grace@example.com")
	if got := b.want(422, "invalid", "POST", "/api/invites", invite); got["field"] != "email" {
		t.Fatal(got)
	}
	b.want(200, "", "POST", "/api/settings/email", in.form())
	if got := b.want(422, "invalid", "POST", "/api/invites", invite.with("email", "grace")); got["field"] != "email" {
		t.Fatal(got)
	}
	if _, invites := b.people(); len(invites) != 0 {
		t.Fatal(invites)
	}
	if got := b.want(200, "", "POST", "/api/invites", invite.with("email", "")); got["emailed"] != nil {
		t.Fatal(got)
	}

	made := b.want(200, "", "POST", "/api/invites", invite.with("businesses", append(sees(one.business), sees(two.business)...)))
	if made["emailed"].(map[string]any)["ok"] != true {
		t.Fatal(made)
	}
	m, text := in.last(t)
	want := "Hello Grace,\n\nJane invited you to see payments of Kiosk and Shop in PesaCast. Open this link to choose your password:\n\nhttps://pay.example.co.ke" + made["path"].(string) +
		"\n\nIt works once, until Wednesday 30 December at 12:00. If you didn’t expect this, you can ignore it."
	if m.Header.Get("Subject") != "Jane invited you to PesaCast" || strings.TrimSpace(text) != want {
		t.Fatalf("%s\n%s", m.Header.Get("Subject"), text)
	}
	s.browser("203.0.113.7").want(200, "", "POST", "/api/join/check", form{"code": codeIn(made)})

	// The link is there to pass on by hand if the email fails.
	in.refuse("550 no")
	made = b.want(200, "", "POST", "/api/invites", invite.with("role", "owner"))
	if got := made["emailed"].(map[string]any); got["ok"] != false || got["problem"] != "refused" || codeIn(made) == "" {
		t.Fatal(made)
	}
	if strings.Contains(s.log.String(), "grace") || strings.Contains(s.log.String(), "join_") {
		t.Fatal("something private is in the log")
	}
	b.want(200, "", "GET", "/api/activity", nil)
	if strings.Contains(b.last, "grace@") {
		t.Fatal("the email is in the activity log")
	}
}

func TestSMSNumbers(t *testing.T) {
	for typed, want := range map[string]string{
		"0712 345 678": "+254712345678", "0110-345-678": "+254110345678", "254712345678": "+254712345678", "+254 712 345678": "+254712345678", "+1 (415) 555 0100": "+14155550100",
		"712345678": "", "": "", "+": "", "0712": "", "+0712345678": "+254712345678", "0712345678 or so": "", "07123456789": "",
	} {
		if got := smsNumber(typed); got != want {
			t.Errorf("%q is %q, not %q", typed, got, want)
		}
	}
}

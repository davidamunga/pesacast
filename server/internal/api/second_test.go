package api

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// app is an authenticator app. It waits for the next code, because each works once.
type app struct {
	*site
	secret string
}

func (a app) code() string {
	a.now = a.now.Add(30 * time.Second)
	return auth.CodeNow(a.secret, a.now)
}

// twoStep turns it on, and returns the app and the recovery codes. The proof is what a form needs.
func (b *browser) twoStep(proof form) (app, []string) {
	b.t.Helper()
	start := b.want(200, "", "POST", "/api/account/two-step", proof)
	a := app{b.site, start["secret"].(string)}
	if !strings.Contains(start["address"].(string), "secret="+a.secret) {
		b.t.Fatal(start["address"])
	}
	var codes []string
	for _, c := range b.want(200, "", "POST", "/api/account/two-step/finish", fields{"ticket": start["ticket"], "two_step": a.code()})["codes"].([]any) {
		codes = append(codes, c.(string))
	}
	return a, codes
}

func (b *browser) signInCode(status int, code, typed string) map[string]any {
	b.t.Helper()
	return b.want(status, code, "POST", "/api/session", form{"email": email, "password": password, "two_step": typed})
}

func TestTurningTwoStepOn(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	mine := form{"current": password}
	b.want(422, "invalid", "POST", "/api/account/two-step", form{"current": "wrong"})
	start := b.want(200, "", "POST", "/api/account/two-step", mine)
	finish := func(ticket any, code string) fields { return fields{"ticket": ticket, "two_step": code} }
	b.want(422, "invalid", "POST", "/api/account/two-step/finish", finish(start["ticket"], "123"))
	s.browser("203.0.113.7").signIn(200, "", email, password) // nothing changed until it is finished

	_, codes := b.twoStep(mine)
	if len(codes) != 10 {
		t.Fatal(codes)
	}
	if v := b.want(200, "", "GET", "/api/session", nil); v["two_step"] != true || v["must_set_up"] != nil {
		t.Fatal(v)
	}
}

func TestACodeIsNeededToSignIn(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	phone, codes := b.twoStep(form{"current": password})
	other := s.browser("203.0.113.7")
	other.signIn(401, "code_needed", email, password)
	other.signIn(401, "wrong_password", email, "not my password")
	other.state("signed_out")
	other.signInCode(422, "invalid", "000000")
	used := phone.code()
	other.signInCode(200, "", used[:3]+" "+used[3:])
	other.state("signed_in")
	s.browser("203.0.113.8").signInCode(422, "invalid", used)

	// A recovery code works once, however it is typed.
	third := s.browser("203.0.113.9")
	third.signInCode(200, "", strings.ToLower(strings.ReplaceAll(codes[0], "-", " ")))
	third.signInCode(422, "invalid", codes[0])
	if left := b.want(200, "", "GET", "/api/account/sign-in", nil)["two_step"].(map[string]any)["codes_left"]; left != 9.0 {
		t.Fatal(left)
	}
	for _, private := range append(codes, phone.secret, used) {
		if b.activity(); strings.Contains(b.last, private) || strings.Contains(s.log.String(), private) {
			t.Fatal("a secret is in the activity log or the server's log")
		}
	}
}

func TestEveryFormThatAsksForThePasswordAsksForACode(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	phone, codes := b.twoStep(form{"current": password})
	change := func(extra form) form {
		f := form{"email": "new@example.com", "current": password}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	b.want(401, "code_needed", "POST", "/api/account/email", change(nil))
	b.want(422, "invalid", "POST", "/api/account/email", change(form{"two_step": "000000"}))
	if got := b.want(422, "invalid", "POST", "/api/account/email", change(form{"current": "x", "two_step": phone.code()})); got["field"] != "current" {
		t.Fatal(got)
	}
	b.want(204, "", "POST", "/api/account/email", change(form{"two_step": phone.code()}))
	b.want(401, "code_needed", "POST", "/api/account/confirm", form{"current": password})
	b.want(401, "code_needed", "POST", "/api/invites", fields{"name": "Eve", "role": "owner", "current": password})

	// Another app needs the old one, and the old one then stops working.
	b.want(401, "code_needed", "POST", "/api/account/two-step", form{"current": password})
	next, fresh := b.twoStep(form{"current": password, "two_step": codes[1]})
	b.want(422, "invalid", "POST", "/api/account/confirm", form{"current": password, "two_step": phone.code()})
	b.want(422, "invalid", "POST", "/api/account/confirm", form{"current": password, "two_step": codes[2]})
	b.want(204, "", "POST", "/api/account/confirm", form{"current": password, "two_step": next.code()})

	newer := b.want(200, "", "POST", "/api/account/two-step/codes", form{"current": password, "two_step": fresh[0]})["codes"].([]any)
	b.want(422, "invalid", "POST", "/api/account/confirm", form{"current": password, "two_step": fresh[1]})
	b.want(204, "", "POST", "/api/account/two-step/off", form{"current": password, "two_step": newer[0].(string)})
	b.want(404, "not_found", "POST", "/api/account/two-step/codes", form{"current": password})
	s.browser("203.0.113.7").signIn(200, "", "new@example.com", password)
}

func TestCodesCannotBeGuessed(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	phone, codes := b.twoStep(form{"current": password})
	for i := range 10 {
		s.browser("198.51.100."+string(rune('1'+i%9))).signInCode(422, "invalid", "000000")
	}
	stranger := s.browser("198.51.100.77")
	stranger.signInCode(429, "slow_down", "000000")
	stranger.signInCode(429, "slow_down", codes[0]) // which is not used up
	b.signInCode(200, "", phone.code())             // a browser of Jane's has its own tries
	wrong := 0.0
	for _, e := range b.activity() {
		if e := e.(map[string]any); e["action"] == "person.code_wrong" {
			wrong += e["times"].(float64)
		}
	}
	if wrong != 10 {
		t.Fatal(wrong)
	}
	s.now = s.now.Add(6 * time.Minute)
	stranger.signInCode(200, "", codes[0])
}

func TestATicketIsOnlyForWhoeverAskedForIt(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	start := b.want(200, "", "POST", "/api/account/two-step", form{"current": password})
	finish := func() fields {
		return fields{"ticket": start["ticket"], "two_step": auth.CodeNow(start["secret"].(string), s.now)}
	}
	other := s.browser("203.0.113.7")
	other.signIn(200, "", email, password)
	other.want(410, "link_ended", "POST", "/api/account/two-step/finish", finish())
	s.now = s.now.Add(31 * time.Minute)
	b.want(410, "link_ended", "POST", "/api/account/two-step/finish", finish())
	b.want(410, "link_ended", "POST", "/api/account/two-step/finish", fields{"ticket": "x", "two_step": "123456"})
}

func TestAResetLinkDoesNotReplaceTheSecondStep(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	eve := b.join("Eve", store.Owner)
	id := eve.id()
	phone, _ := eve.twoStep(form{"current": password})
	link := codeIn(b.want(200, "", "POST", "/api/people/"+id+"/reset", form{"current": password}))
	other := s.browser("203.0.113.7")
	if v := other.want(200, "", "POST", "/api/reset/check", form{"code": link}); v["two_step"] != true {
		t.Fatal(v)
	}
	next := password + " 2"
	other.want(401, "code_needed", "POST", "/api/reset", form{"code": link, "password": next})
	other.want(422, "invalid", "POST", "/api/reset", form{"code": link, "password": next, "two_step": "000000"})
	other.want(200, "", "POST", "/api/reset", form{"code": link, "password": next, "two_step": phone.code()})
	other.state("signed_in")

	// One that was made on the server itself is for an owner nobody can help.
	link, err := s.store.NewResetLink(t.Context(), id, s.now)
	must(t, err)
	if v := other.want(200, "", "POST", "/api/reset/check", form{"code": link}); v["two_step"] != false {
		t.Fatal(v)
	}
	other.want(200, "", "POST", "/api/reset", form{"code": link, "password": password})
	if v := other.want(200, "", "GET", "/api/session", nil); v["two_step"] != nil {
		t.Fatal(v)
	}
}

// join adds someone with an invite, in a browser of their own.
func (b *browser) join(name, role string, businesses ...fields) *browser {
	b.t.Helper()
	f := fields{"name": name, "role": role, "current": password}
	if len(businesses) > 0 {
		f["businesses"] = businesses
	}
	other := b.browser("203.0.113.60")
	other.want(200, "", "POST", "/api/join", form{"code": codeIn(b.want(200, "", "POST", "/api/invites", f)), "name": name, "email": strings.ToLower(name) + "@example.com", "password": password})
	return other
}

func (b *browser) id() string {
	b.t.Helper()
	return b.want(200, "", "GET", "/api/session", nil)["person"].(map[string]any)["id"].(string)
}

// key is a passkey, as a phone holds it.
type passkeyOf struct {
	id      []byte
	private *ecdsa.PrivateKey
	person  string
	origin  string
	domain  string
	count   uint32
	noLock  bool // it did not ask for a fingerprint
}

func newPasskey() *passkeyOf {
	private, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return &passkeyOf{id: []byte(rand.Text()), private: private, origin: "https://pay.example.co.ke", domain: "pay.example.co.ke"}
}

var b64 = base64.RawURLEncoding.EncodeToString

func (k *passkeyOf) data(kind, challenge string, added bool) (client, authenticator []byte) {
	client, _ = json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": k.origin})
	domain := sha256.Sum256([]byte(k.domain))
	flags := byte(1 | 4)
	if k.noLock {
		flags = 1
	}
	if added {
		flags |= 64
	}
	authenticator = binary.BigEndian.AppendUint32(append(domain[:], flags), k.count)
	return client, authenticator
}

func (k *passkeyOf) answer(response fields) fields {
	return fields{"id": b64(k.id), "rawId": b64(k.id), "type": "public-key", "response": response, "clientExtensionResults": fields{}}
}

func (k *passkeyOf) made(asked map[string]any) fields {
	options := asked["options"].(map[string]any)
	person, _ := base64.RawURLEncoding.DecodeString(options["user"].(map[string]any)["id"].(string))
	k.person = string(person)
	client, data := k.data("webauthn.create", options["challenge"].(string), true)
	point, _ := k.private.PublicKey.Bytes()
	public, _ := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]})
	data = append(data, make([]byte, 16)...)
	data = append(binary.BigEndian.AppendUint16(data, uint16(len(k.id))), k.id...)
	object, _ := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": append(data, public...)})
	return fields{"ticket": asked["ticket"], "answer": k.answer(fields{"clientDataJSON": b64(client), "attestationObject": b64(object)})}
}

func (k *passkeyOf) used(asked map[string]any) fields {
	client, data := k.data("webauthn.get", asked["options"].(map[string]any)["challenge"].(string), false)
	h := sha256.Sum256(client)
	h = sha256.Sum256(append(append([]byte{}, data...), h[:]...))
	signature, _ := ecdsa.SignASN1(rand.Reader, k.private, h[:])
	return fields{"ticket": asked["ticket"], "answer": k.answer(fields{"clientDataJSON": b64(client), "authenticatorData": b64(data), "signature": b64(signature), "userHandle": b64([]byte(k.person))})}
}

func (b *browser) addKey(proof form) *passkeyOf {
	b.t.Helper()
	k := newPasskey()
	b.want(204, "", "POST", "/api/account/passkeys/finish", k.made(b.want(200, "", "POST", "/api/account/passkeys", proof)))
	return k
}

func (b *browser) signInKey(status int, code string, k *passkeyOf) map[string]any {
	b.t.Helper()
	return b.want(status, code, "POST", "/api/session/passkey/finish", k.used(b.want(200, "", "POST", "/api/session/passkey", nil)))
}

func TestSigningInWithAPasskey(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	b.want(422, "invalid", "POST", "/api/account/passkeys", form{"current": "wrong"})
	k := b.addKey(form{"current": password})
	b.twoStep(form{"current": password})

	other := s.browser("203.0.113.7")
	if v := other.want(200, "", "GET", "/api/session", nil); v["passkeys_at"] != "https://pay.example.co.ke" {
		t.Fatal(v)
	}
	if v := other.signInKey(200, "", k); v["passkey"] != true || v["person"].(map[string]any)["email"] != email {
		t.Fatal(v)
	}
	other.state("signed_in")
	mine := b.want(200, "", "GET", "/api/account/sign-in", nil)["passkeys"].([]any)
	if first := mine[0].(map[string]any); len(mine) != 1 || first["works"] != true || first["used_at"] == nil {
		t.Fatal(mine)
	}

	// The same answer does not work again, and neither does an old one.
	asked := other.want(200, "", "POST", "/api/session/passkey", nil)
	answer := k.used(asked)
	other.want(200, "", "POST", "/api/session/passkey/finish", answer)
	other.want(410, "link_ended", "POST", "/api/session/passkey/finish", answer)
	asked = other.want(200, "", "POST", "/api/session/passkey", nil)
	s.now = s.now.Add(6 * time.Minute)
	other.want(410, "link_ended", "POST", "/api/session/passkey/finish", k.used(asked))

	shared := k.used(other.want(200, "", "POST", "/api/session/passkey", nil))
	shared["shared"] = true
	other.want(200, "", "POST", "/api/session/passkey/finish", shared)
	s.now = s.now.Add(13 * time.Hour)
	other.state("signed_out")

	b.want(204, "", "POST", "/api/account/passkeys/"+mine[0].(map[string]any)["id"].(string)+"/remove", form{"current": password, "two_step": b.recovery()})
	other.signInKey(401, "passkey_wrong", k)
}

// recovery makes new codes with the store, for a test that is not about them.
func (b *browser) recovery() string {
	b.t.Helper()
	codes, err := b.store.NewRecoveryCodes(b.t.Context(), b.id())
	must(b.t, err)
	return codes[0]
}

func TestPasskeysThatAreRefused(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*passkeyOf){
		"another website":    func(k *passkeyOf) { k.origin = "https://pay.example.co.ke.evil.example" },
		"another domain":     func(k *passkeyOf) { k.domain = "evil.example" },
		"no fingerprint":     func(k *passkeyOf) { k.noLock = true },
		"someone else's key": func(k *passkeyOf) { k.private = newPasskey().private },
		"someone else's id":  func(k *passkeyOf) { k.person = "per_other" },
		"a copy":             func(k *passkeyOf) { k.count = 3 },
		"unknown":            func(k *passkeyOf) { k.id = []byte("unknown") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, b := ready(t)
			k := b.addKey(form{"current": password})
			k.count = 5
			other := s.browser("203.0.113.7")
			other.signInKey(200, "", k)
			change(k)
			s.browser("203.0.113.8").signInKey(401, "passkey_wrong", k)
		})
	}
	_, b := ready(t)
	for name, change := range map[string]func(*passkeyOf){
		"another website": func(k *passkeyOf) { k.origin = "https://evil.example" },
		"no fingerprint":  func(k *passkeyOf) { k.noLock = true },
	} {
		k := newPasskey()
		change(k)
		if v := b.want(400, "passkey_wrong", "POST", "/api/account/passkeys/finish", k.made(b.want(200, "", "POST", "/api/account/passkeys", form{"current": password}))); v == nil {
			t.Fatal(name)
		}
	}
	// One that is Jane's cannot become Eve's too.
	k := b.addKey(form{"current": password})
	eve := b.join("Eve", store.Owner)
	eve.want(400, "passkey_wrong", "POST", "/api/account/passkeys/finish", k.made(eve.want(200, "", "POST", "/api/account/passkeys", form{"current": password})))
	b.want(400, "bad_request", "POST", "/api/session/passkey/finish", "x")
	b.want(410, "link_ended", "POST", "/api/session/passkey/finish", fields{"ticket": "x", "answer": fields{}})
}

func TestAPasskeyConfirmsInPlaceOfThePassword(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	k := b.addKey(form{"current": password})
	b.twoStep(form{"current": password})
	rename := func(to string) form { return form{"email": to, "current": ""} }
	b.want(422, "invalid", "POST", "/api/account/email", rename("a@example.com"))
	confirm := func(b *browser) fields { return k.used(b.want(200, "", "POST", "/api/account/confirm/passkey", nil)) }

	// Not with the passkey of someone else, nor with an answer that was meant for signing in.
	eve := b.join2("Eve", k)
	eve.want(404, "not_found", "POST", "/api/account/confirm/passkey", nil)
	signIn := k.used(b.want(200, "", "POST", "/api/session/passkey", nil))
	b.want(410, "link_ended", "POST", "/api/account/confirm/passkey/finish", signIn)
	eve.addKey(form{"current": password})
	eve.want(401, "passkey_wrong", "POST", "/api/account/confirm/passkey/finish", confirm(eve))

	b.want(204, "", "POST", "/api/account/confirm/passkey/finish", confirm(b))
	b.want(204, "", "POST", "/api/account/email", rename("b@example.com"))
	b.want(204, "", "POST", "/api/account/email", rename("c@example.com"))
	b.want(422, "invalid", "POST", "/api/account/email", form{"email": "d@example.com", "current": "wrong"})
	other := s.browser("203.0.113.7")
	other.signInKey(200, "", k)
	other.want(422, "invalid", "POST", "/api/account/email", rename("e@example.com")) // only there
	s.now = s.now.Add(11 * time.Minute)
	b.want(422, "invalid", "POST", "/api/account/email", rename("f@example.com"))
}

// join2 is join for an owner who confirms with a passkey.
func (b *browser) join2(name string, k *passkeyOf) *browser {
	b.t.Helper()
	b.want(204, "", "POST", "/api/account/confirm/passkey/finish", k.used(b.want(200, "", "POST", "/api/account/confirm/passkey", nil)))
	other := b.browser("203.0.113.60")
	other.want(200, "", "POST", "/api/join", form{"code": codeIn(b.want(200, "", "POST", "/api/invites", fields{"name": name, "role": "owner", "current": ""})), "name": name, "email": strings.ToLower(name) + "@example.com", "password": password})
	b.now = b.now.Add(11 * time.Minute) // so that it does not last
	return other
}

func TestPasskeysNeedTheServersOwnAddress(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"", "https://192.168.1.20", "https://[fd00::1]:8443"} {
		s := newSiteAt(t, address)
		b := s.browser("203.0.113.1")
		b.want(200, "", "POST", "/api/setup", form{"code": s.setupCode(), "name": "Jane", "email": email, "password": password})
		if v := b.want(200, "", "GET", "/api/session", nil); v["passkeys_at"] != nil {
			t.Fatal(address, v)
		}
		b.want(409, "no_passkeys", "POST", "/api/account/passkeys", form{"current": password})
		b.want(409, "no_passkeys", "POST", "/api/session/passkey", nil)
	}
	// After the address changes, those of the old one are only listed.
	s := newSiteAt(t, "")
	must(t, s.store.SetPublicAddress(t.Context(), "https://pay.example.co.ke"))
	b := s.browser("203.0.113.1")
	b.want(200, "", "POST", "/api/setup", form{"code": s.setupCode(), "name": "Jane", "email": email, "password": password})
	k := b.addKey(form{"current": password})
	if n := b.want(200, "", "GET", "/api/settings", nil)["passkeys"]; n != 1.0 {
		t.Fatal(n)
	}
	b.want(204, "", "POST", "/api/settings/address", form{"address": "https://new.example.co.ke", "current": password})
	if v := b.want(200, "", "GET", "/api/session", nil); v["passkey"] != nil {
		t.Fatal(v)
	}
	if v := b.want(200, "", "GET", "/api/account/sign-in", nil)["passkeys"].([]any)[0].(map[string]any); v["works"] != false {
		t.Fatal(v)
	}
	k.origin, k.domain = "https://new.example.co.ke", "new.example.co.ke"
	s.browser("203.0.113.7").signInKey(401, "passkey_wrong", k)
}

func TestOwnersAndManagersCanBeMadeToUseMoreThanAPassword(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	shop := s.till("Shop")
	all := fields{"id": shop.business, "every_number": true}
	manager, viewer := b.join("Peter", store.Manager, all), b.join("Grace", store.Viewer, all)
	rule := func(on bool, code string) fields { return fields{"needed": on, "current": password, "two_step": code} }
	b.want(409, "set_up_first", "POST", "/api/settings/second-step", rule(true, "")) // not even for the owner
	phone, _ := b.twoStep(form{"current": password})
	b.want(401, "code_needed", "POST", "/api/settings/second-step", rule(true, ""))

	// A page that shows payments closes at once.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name, value := range manager.cookies {
			r.AddCookie(&http.Cookie{Name: name, Value: value})
		}
		s.handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	res, err := http.Get(server.URL + shop.path("/live"))
	must(t, err)
	defer res.Body.Close()
	live := bufio.NewReader(res.Body)
	if line, err := live.ReadString('\n'); err != nil || res.StatusCode != 200 {
		t.Fatal(line, err, res.StatusCode)
	}
	b.want(204, "", "POST", "/api/settings/second-step", rule(true, phone.code()))
	closed := make(chan bool)
	go func() {
		for {
			if _, err := live.ReadString('\n'); err != nil {
				close(closed)
				return
			}
		}
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the page is still open")
	}

	needsMore := func(b *browser, path string) {
		t.Helper()
		b.want(403, "set_up_first", "GET", path, nil)
	}
	needsMore(manager, "/api/businesses")
	needsMore(manager, shop.path("/payments"))
	viewer.want(200, "", "GET", shop.path("/payments"), nil)
	b.want(200, "", "GET", shop.path("/payments"), nil)
	if v := manager.want(200, "", "GET", "/api/session", nil); v["must_set_up"] != true {
		t.Fatal(v)
	}
	list := b.want(200, "", "GET", "/api/people", nil)
	if list["second_step_needed"] != true {
		t.Fatal(list)
	}
	for _, p := range list["people"].([]any) {
		if p := p.(map[string]any); p["to_set_up"] != (p["name"] == "Peter") {
			t.Fatal(p)
		}
	}

	// A passkey is enough, and then the password alone is not.
	k := manager.addKey(form{"current": password})
	manager.want(200, "", "GET", shop.path("/payments"), nil)
	other := s.browser("203.0.113.7")
	other.signIn(401, "passkey_needed", "peter@example.com", password)
	other.signInKey(200, "", k)
	other.want(200, "", "GET", shop.path("/payments"), nil)
	mine := manager.want(200, "", "GET", "/api/account/sign-in", nil)
	if mine["needed"] != true {
		t.Fatal(mine)
	}
	id := mine["passkeys"].([]any)[0].(map[string]any)["id"].(string)
	manager.want(409, "still_needed", "POST", "/api/account/passkeys/"+id+"/remove", form{"current": password})
	b.want(409, "still_needed", "POST", "/api/account/two-step/off", form{"current": password, "two_step": phone.code()})

	// A new password does not sign them in either.
	peter := manager.id()
	link := codeIn(b.want(200, "", "POST", "/api/people/"+peter+"/reset", form{"current": password, "two_step": phone.code()}))
	fresh := s.browser("203.0.113.8")
	if v := fresh.want(200, "", "POST", "/api/reset", form{"code": link, "password": password + " 2"}); v["state"] != "signed_out" {
		t.Fatal(v)
	}
	fresh.signIn(401, "passkey_needed", "peter@example.com", password+" 2")

	// They lost the phone: an owner resets it, and they start again.
	b.want(403, "not_allowed", "POST", "/api/people/"+b.id()+"/second-step", form{"current": password})
	b.want(204, "", "POST", "/api/people/"+peter+"/second-step", form{"current": password, "two_step": phone.code()})
	other.state("signed_out")
	other.signInKey(401, "passkey_wrong", k)
	fresh.signIn(200, "", "peter@example.com", password+" 2")
	needsMore(fresh, "/api/businesses")
	fresh.twoStep(form{"current": password + " 2"})
	fresh.want(200, "", "GET", "/api/businesses", nil)

	b.want(204, "", "POST", "/api/settings/second-step", rule(false, phone.code()))
	b.want(204, "", "POST", "/api/account/two-step/off", form{"current": password, "two_step": phone.code()})
	b.want(200, "", "GET", "/api/businesses", nil)
}

// Someone with a stolen password may be signed in before its owner adds more.
func TestASignInWithOnlyThePasswordEndsWhenMoreIsNeeded(t *testing.T) {
	t.Parallel()
	mine := form{"current": password}
	for name, add := range map[string]func(*browser){
		"app":     func(b *browser) { b.twoStep(mine) },
		"passkey": func(b *browser) { b.addKey(mine) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, b := ready(t)
			thief := s.browser("203.0.113.7")
			thief.signIn(200, "", email, password)
			add(b)
			thief.state("signed_out")
			b.state("signed_in")
		})
	}

	// With a passkey the password still works, until an owner asks for more.
	s, b := ready(t)
	phone, _ := b.twoStep(mine)
	peter := b.joinWith("Peter", store.Manager, phone)
	k := peter.addKey(mine)
	thief := s.browser("203.0.113.7")
	thief.want(200, "", "POST", "/api/session", form{"email": "peter@example.com", "password": password, "two_step": "123456"})
	b.want(204, "", "POST", "/api/settings/second-step", fields{"needed": true, "current": password, "two_step": phone.code()})
	thief.state("signed_out")
	peter.state("signed_in")
	other := s.browser("203.0.113.8")
	other.signInKey(200, "", k)
	other.state("signed_in")
	peter.addKey(mine) // does not end those that used one
	other.state("signed_in")
}

func (b *browser) joinWith(name, role string, phone app) *browser {
	b.t.Helper()
	other := b.browser("203.0.113.60")
	shop := phone.till("Shop")
	made := b.want(200, "", "POST", "/api/invites", fields{"name": name, "role": role, "current": password, "two_step": phone.code(), "businesses": []fields{{"id": shop.business, "every_number": true}}})
	other.want(200, "", "POST", "/api/join", form{"code": codeIn(made), "name": name, "email": strings.ToLower(name) + "@example.com", "password": password})
	return other
}

func TestAPasskeyAnswerWorksOnceHoweverItIsWritten(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	k := b.addKey(form{"current": password})
	other := s.browser("203.0.113.7")
	answer := k.used(other.want(200, "", "POST", "/api/session/passkey", nil))
	other.want(200, "", "POST", "/api/session/passkey/finish", answer)
	answer["ticket"] = answer["ticket"].(string) + "\n"
	s.browser("203.0.113.8").want(410, "link_ended", "POST", "/api/session/passkey/finish", answer)
}

func TestNobodyResetsThemselves(t *testing.T) {
	t.Parallel()
	_, b := ready(t)
	phone, _ := b.twoStep(form{"current": password})
	b.want(403, "not_allowed", "POST", "/api/people/"+b.id()+"%00/second-step", form{"current": password, "two_step": phone.code()})
	b.state("signed_in")
}

func TestAnOwnerDecidesHowLongSignInsLast(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	shared := func(address string) *browser {
		other := s.browser(address)
		other.want(200, "", "POST", "/api/session", fields{"email": email, "password": password, "shared": true})
		return other
	}
	set := func(status int, code string, days, hours int) {
		t.Helper()
		b.want(status, code, "POST", "/api/settings/sign-ins", fields{"days": days, "shared_hours": hours, "current": password})
	}
	for _, bad := range [][2]int{{0, 12}, {91, 12}, {90, 0}, {90, 25}, {-1, -1}} {
		set(422, "invalid", bad[0], bad[1])
	}
	b.want(422, "invalid", "POST", "/api/settings/sign-ins", fields{"days": 7, "shared_hours": 1, "current": "wrong"})
	if v := s.browser("203.0.113.6").want(200, "", "GET", "/api/session", nil); v["shared_hours"] != 12.0 {
		t.Fatal(v)
	}

	// A shorter time counts for those who are signed in, and a longer one does not bring them back.
	counter := shared("203.0.113.7")
	s.now = s.now.Add(3 * time.Hour)
	later := shared("203.0.113.8")
	set(204, "", 7, 2)
	counter.state("signed_out")
	later.state("signed_in")
	set(204, "", 7, 24)
	counter.state("signed_out")
	s.now = s.now.Add(23 * time.Hour)
	later.state("signed_in")
	s.now = s.now.Add(time.Hour)
	later.state("signed_out")
	if v := later.want(200, "", "GET", "/api/session", nil); v["shared_hours"] != 24.0 {
		t.Fatal(v)
	}
	if v := b.want(200, "", "GET", "/api/settings", nil)["sign_ins"].(map[string]any); v["days"] != 7.0 || v["shared_hours"] != 24.0 {
		t.Fatal(v)
	}
	s.now = s.now.Add(6 * 24 * time.Hour)
	b.state("signed_out")
}

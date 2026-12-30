package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/deliver"
	"github.com/davidamunga/pesacast/server/internal/payment"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// Whoever has a key, or gets a webhook, sees a business's payments from then on. So making one, and
// changing where one goes, needs the password: a browser left open is not enough.

type access struct {
	EveryNumber bool     `json:"every_number"`
	Numbers     []string `json:"numbers"`           // ids, if not every one
	Account     string   `json:"account,omitempty"` // only this one
	MoneyOut    bool     `json:"money_out"`
	Balances    bool     `json:"balances"`
}

func accessOut(a store.Access) access {
	return access{a.EveryNumber, append([]string{}, a.Numbers...), a.Account, a.MoneyOut, a.Balances}
}

type key struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	End  string `json:"end"`
	access
	CreatedAt time.Time  `json:"created_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
}

type webhook struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	access
	Paused       string     `json:"paused,omitempty"`
	Problem      string     `json:"problem,omitempty"`
	Status       int        `json:"status,omitempty"`
	FailingSince *time.Time `json:"failing_since,omitempty"`
	NextAt       *time.Time `json:"next_at,omitempty"`
	DeliveredAt  *time.Time `json:"delivered_at,omitempty"`
	Waiting      int        `json:"waiting"`
	Failed       int        `json:"failed"`
	HasSecret    bool       `json:"has_secret"`
}

func at(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func webhookOut(w store.Webhook) webhook {
	return webhook{w.ID, w.Name, w.URL, accessOut(w.Access), w.Paused, w.Problem, w.Status, at(w.FailingSince), at(w.NextAt), at(w.DeliveredAt),
		w.Waiting, w.Failed, w.HasSecret}
}

type integrations struct {
	Address  string    `json:"address"` // of the API, or empty if the server was not told
	Webhooks []webhook `json:"webhooks"`
	Keys     []key     `json:"keys"`
}

func (a *admin) integrations(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	address, err := a.publicAddress(r)
	if err != nil {
		return nil, err
	}
	webhooks, err := a.Store.Webhooks(r.Context(), b)
	if err != nil {
		return nil, err
	}
	keys, err := a.Store.Keys(r.Context(), b)
	if err != nil {
		return nil, err
	}
	out := integrations{address, make([]webhook, len(webhooks)), make([]key, len(keys))}
	for i, w := range webhooks {
		out.Webhooks[i] = webhookOut(w)
	}
	for i, k := range keys {
		out.Keys[i] = key{k.ID, k.Name, k.End, accessOut(k.Access), k.Created, at(k.Used)}
	}
	return out, nil
}

type accessForm struct {
	Name        string
	EveryNumber bool `json:"every_number"`
	Numbers     []string
	Account     string
	MoneyOut    bool `json:"money_out"`
	Balances    bool
	Current     string
}

func (a *admin) readAccess(r *http.Request, b store.BusinessID, f *accessForm) (store.Access, error) {
	f.Name = cleanName(f.Name)
	if why := badName(f.Name); why != "" {
		return store.Access{}, invalid("name", why)
	}
	if f.Account != "" && f.Account != payment.MPESA && f.Account != payment.Till {
		return store.Access{}, invalid("account", "Choose the till, M-PESA or both.")
	}
	out := store.Access{EveryNumber: f.EveryNumber, Account: f.Account, MoneyOut: f.MoneyOut, Balances: f.Balances}
	if f.EveryNumber {
		return out, nil
	}
	all, err := a.Store.Numbers(r.Context(), b)
	if err != nil {
		return out, err
	}
	for _, n := range all { // one that was removed a moment ago is left out
		if slices.Contains(f.Numbers, n.ID) {
			out.Numbers = append(out.Numbers, n.ID)
		}
	}
	if len(out.Numbers) == 0 {
		return out, invalid("numbers", "Choose at least one number.")
	}
	return out, nil
}

type newKey struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

func (a *admin) addKey(w http.ResponseWriter, r *http.Request, b store.BusinessID, p store.Person) (any, error) {
	var form accessForm
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	may, err := a.readAccess(r, b, &form)
	if err != nil {
		return nil, err
	}
	if _, err := a.confirm(r, p, form.Current); err != nil {
		return nil, err
	}
	id, token, err := a.Store.AddKey(r.Context(), b, form.Name, may)
	if err != nil {
		return nil, err
	}
	a.Log.Info("an API key was made", "key", id, "person", p.ID)
	return newKey{id, token}, nil
}

func (a *admin) removeKey(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	if err := a.Store.RemoveKey(r.Context(), b, r.PathValue("key")); err != nil {
		return nil, err
	}
	a.Log.Info("an API key was removed")
	return nil, nil
}

type newSecret struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

type webhookForm struct {
	accessForm
	URL string
}

func (a *admin) readWebhook(w http.ResponseWriter, r *http.Request, b store.BusinessID, p store.Person) (f webhookForm, may store.Access, err error) {
	if err := read(w, r, &f); err != nil {
		return f, may, err
	}
	f.URL = strings.TrimSpace(f.URL)
	if err := deliver.CheckURL(f.URL, a.Deliver.AllowPrivate); err != nil {
		if deliver.CheckURL(f.URL, true) == nil {
			return f, may, invalid("url", "This server sends only to https:// addresses on the internet. To use one on your own network, set PESACAST_ALLOW_PRIVATE_WEBHOOKS on the server.")
		}
		return f, may, invalid("url", "Enter an address that starts with https://, like https://shop.example.com/payments.")
	}
	if may, err = a.readAccess(r, b, &f.accessForm); err != nil {
		return f, may, err
	}
	_, err = a.confirm(r, p, f.Current)
	return f, may, err
}

func (a *admin) addWebhook(w http.ResponseWriter, r *http.Request, b store.BusinessID, p store.Person) (any, error) {
	form, may, err := a.readWebhook(w, r, b, p)
	if err != nil {
		return nil, err
	}
	id, secret, err := a.Store.AddWebhook(r.Context(), b, form.Name, form.URL, may)
	if err != nil {
		return nil, err
	}
	a.Log.Info("a webhook was made", "webhook", id, "person", p.ID)
	return newSecret{id, secret}, nil
}

func (a *admin) webhook(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	w, err := a.Store.Webhook(r.Context(), b, r.PathValue("webhook"))
	if err != nil {
		return nil, err
	}
	return webhookOut(w), nil
}

func (a *admin) changeWebhook(w http.ResponseWriter, r *http.Request, b store.BusinessID, p store.Person) (any, error) {
	form, may, err := a.readWebhook(w, r, b, p)
	if err != nil {
		return nil, err
	}
	if err := a.Store.ChangeWebhook(r.Context(), b, r.PathValue("webhook"), form.Name, form.URL, may); err != nil {
		return nil, err
	}
	a.Log.Info("a webhook was changed", "person", p.ID)
	return nil, nil
}

func (a *admin) removeWebhook(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	if err := a.Store.RemoveWebhook(r.Context(), b, r.PathValue("webhook")); err != nil {
		return nil, err
	}
	a.Log.Info("a webhook was removed")
	return nil, nil
}

func (a *admin) replaceSecret(w http.ResponseWriter, r *http.Request, b store.BusinessID, p store.Person) (any, error) {
	var form struct{ Current string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	if _, err := a.confirm(r, p, form.Current); err != nil {
		return nil, err
	}
	webhook, err := a.Store.Webhook(r.Context(), b, r.PathValue("webhook"))
	if err != nil {
		return nil, err
	}
	secret, err := a.Store.NewWebhookSecret(r.Context(), b, webhook.ID)
	if err != nil {
		return nil, err
	}
	a.Log.Info("a webhook got a new secret", "webhook", webhook.ID, "person", p.ID)
	return newSecret{webhook.ID, secret}, nil
}

type testResult struct {
	Started bool   `json:"started"`
	Problem string `json:"problem,omitempty"`
	Status  int    `json:"status,omitempty"`
}

// startWebhook sends a test, and starts the webhook only if that is accepted.
func (a *admin) startWebhook(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	t, err := a.Store.Target(r.Context(), b, r.PathValue("webhook"))
	if errors.Is(err, store.ErrNoSecret) {
		return nil, &refusal{Status: http.StatusConflict, Code: "no_secret", Message: "Its signing secret was lost with the server’s key. Make a new one first."}
	}
	if err != nil {
		return nil, err
	}
	if wait := a.tests.Take(t.ID, a.Now()); wait > 0 {
		return nil, tooSoon(wait)
	}
	got := a.Deliver.Test(r.Context(), t)
	if !got.OK {
		a.Log.Warn("a webhook did not pass its test", "webhook", t.ID, "problem", got.Problem, "status", got.Status)
		return testResult{Problem: got.Problem, Status: got.Status}, nil
	}
	// It is not found if its address was changed during the test.
	if err := a.Store.StartWebhook(r.Context(), b, t.ID, t.URL); err != nil {
		return nil, err
	}
	a.Log.Info("a webhook was started", "webhook", t.ID)
	return testResult{Started: true}, nil
}

func (a *admin) pauseWebhook(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	return nil, a.Store.PauseWebhook(r.Context(), b, r.PathValue("webhook"))
}

type delivery struct {
	Payment paymentOut `json:"payment"`
	State   string     `json:"state"`
	Tries   int        `json:"tries"`
	Status  int        `json:"status,omitempty"`
	Problem string     `json:"problem,omitempty"`
	TriedAt *time.Time `json:"tried_at,omitempty"`
}

const maxDeliveries = 50

func (a *admin) deliveries(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	all, err := a.Store.Deliveries(r.Context(), b, r.PathValue("webhook"), r.URL.Query().Get("show") == store.Failed, maxDeliveries)
	if err != nil {
		return nil, err
	}
	list := make([]delivery, len(all))
	for i, d := range all {
		list[i] = delivery{out(d.Payment), d.State, d.Tries, d.Status, d.Problem, at(d.TriedAt)}
	}
	return list, nil
}

func (a *admin) sendAgain(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	var form struct{ Payment string } // empty for every one that failed
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	return nil, a.Store.SendAgain(r.Context(), b, r.PathValue("webhook"), form.Payment)
}

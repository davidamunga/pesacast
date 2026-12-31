package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
	"github.com/davidamunga/pesacast/server/internal/store"
)

// maxClaim is far more than the app sends.
const maxClaim = 200

// newConnect answers a phone that opened a setup link: it changes the link's code for what the phone
// needs to send payments here. Other people's servers answer in the same way, so this is a promise
// too. See ADR-0044 and docs/webhooks.md.
func newConnect(o Options, from *visitors) http.Handler {
	a := &admin{Options: o, from: from}
	h := a.answer(a.connect)
	return refusals(from, &auth.Limit{Burst: 20, Every: 10 * time.Second}, o.Now, h)
}

type phoneSettings struct {
	Address string `json:"address"`
	Token   string `json:"token"`
	Secret  string `json:"secret"`
}

func (a *admin) connect(w http.ResponseWriter, r *http.Request) (any, error) {
	var form struct{ Code, Claim string }
	if err := readUpTo(w, r, &form, 4<<10); err != nil {
		return nil, err
	}
	if form.Code == "" || form.Claim == "" || len(form.Code) > maxClaim || len(form.Claim) > maxClaim {
		return nil, errNotJSON
	}
	number, d, err := a.Store.UseConnectCode(r.Context(), form.Code, form.Claim, a.Now())
	if errors.Is(err, store.ErrNotFound) {
		return nil, errLinkEnded
	}
	if err != nil {
		return nil, err
	}
	address, err := a.publicAddress(r)
	if err != nil {
		return nil, err
	}
	if address == "" {
		// The page made the link with its own address. The phone refuses any other than the one it asked.
		address = "https://" + r.Host
	}
	a.Log.Info("a phone used a setup link", "number", number, "sender", d.ID)
	return phoneSettings{address + "/in/" + number, d.Token, d.Secret}, nil
}

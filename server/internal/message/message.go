// Package message sends an email or an SMS through a provider that an owner chose. See ADR-0047.
//
// Each kind of provider is one adapter. An adapter tries once: when to try again, and whether a
// message is worth sending at all, is up to the caller.
package message

import (
	"context"
	"errors"

	"github.com/davidamunga/pesacast/server/internal/deliver"
)

type Email struct {
	To      string // one address, without a name
	Subject string
	Text    string // plain text
}

type SMS struct {
	To     string // with the country, like +254712345678
	Text   string
	Sender string // the name it comes from, for a provider that is told one
}

// EmailSender and SMSSender are what an adapter has to be.
type (
	EmailSender interface {
		// Check says whether the settings could work, without connecting.
		Check() error
		SendEmail(context.Context, Email) Result
	}
	SMSSender interface {
		Check() error
		SendSMS(context.Context, SMS) Result
	}
)

// Why a message was not sent, next to the reasons in deliver.
const (
	ProblemSettings  = "settings"   // they could never work
	ProblemMessage   = "message"    // the message itself could never be sent
	ProblemInsecure  = "insecure"   // the provider offers no encryption
	ProblemSignIn    = "sign_in"    // wrong username, password or key
	ProblemRefused   = "refused"    // the provider said no
	ProblemNoReceipt = "no_receipt" // it may have been sent: the answer never came, or made no sense
)

// Result is how one try went. It never holds what the provider wrote, because that can repeat the
// message, the number or the key.
type Result struct {
	OK      bool
	Status  int    // the provider's code, from SMTP or HTTP, or 0
	Problem string // empty if OK
	// Again is true only if the message was surely not sent, and a later try could work. An SMS costs
	// money, so one that may have been sent is not sent twice.
	Again bool
}

// ErrSettings is for settings that could never work.
var ErrSettings = errors.New("these settings cannot work")

// WrongSetting is an ErrSettings that knows which one is wrong.
type WrongSetting struct{ Setting string }

func (e *WrongSetting) Error() string { return ErrSettings.Error() + ": " + e.Setting }
func (e *WrongSetting) Unwrap() error { return ErrSettings }

func failed(problem string) Result { return Result{Problem: problem} }

// notConnected is for an error from before anything was sent.
func notConnected(err error) Result {
	why := deliver.Why(err)
	return Result{Problem: why, Again: why == deliver.ProblemTimeout || why == deliver.ProblemUnreachable || why == deliver.ProblemName}
}

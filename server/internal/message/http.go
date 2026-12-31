package message

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/davidamunga/pesacast/server/internal/deliver"
)

// How to write the body of a request.
const (
	JSON = "json"
	Form = "form"
)

// How to write a number.
const (
	Plain = ""      // 254712345678
	Plus  = "plus"  // +254712345678
	Local = "local" // 0712345678, for numbers in Kenya only
)

const kenya = "+254"

const hidden = "[hidden]"

// HTTP sends an SMS through any provider that takes it as one POST request.
type HTTP struct {
	URL string `json:"url"`
	// Key is what the provider knows us by. It takes the place of {key} in the headers and the body, so
	// that those two can be shown to an owner.
	Key string `json:"key,omitempty"`
	// Username and Password are for a provider that wants these instead of a key.
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	// Headers are like Authorization: Bearer {key}.
	Headers map[string]string `json:"headers,omitempty"`
	Format  string            `json:"format"`
	// Body is a JSON object, also for a form, whose values must then be text. In its texts, {to} becomes
	// the number, {text} the message and {sender} the name it comes from:
	// {"phone": "{to}", "message": "{text}", "from": "{sender}"}.
	Body json.RawMessage `json:"body"`
	// Numbers is how the provider wants them.
	Numbers string `json:"numbers,omitempty"`
	// Success is for providers that answer 200 also when they refuse. Without it, any 2xx will do.
	Success *Success `json:"success,omitempty"`

	// AllowPrivate is for a gateway on the same computer or network. It is the server's own setting,
	// not the owner's.
	AllowPrivate bool `json:"-"`
}

// Success says which part of a JSON answer means that the message was taken.
type Success struct {
	Field string   `json:"field"` // like status, or recipients.0.code
	Is    []string `json:"is"`    // any of these, like true or 101
}

var (
	phone       = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
	headerName  = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	headerValue = regexp.MustCompile(`^[ -~]+$`) // no new lines, which could add a header
)

func (h HTTP) Check() error {
	wrong := func(setting string) error { return &WrongSetting{setting} }
	if deliver.CheckURL(h.URL, h.AllowPrivate) != nil {
		return wrong("url")
	}
	if h.Key != "" && (h.Username != "" || h.Password != "") || (h.Username == "") != (h.Password == "") {
		return wrong("key")
	}
	if h.Key != "" && !headerValue.MatchString(h.Key) || strings.Contains(h.Username, ":") {
		return wrong("key")
	}
	usesKey := false
	for name, value := range h.Headers {
		if !headerName.MatchString(name) || !headerValue.MatchString(value) {
			return wrong("headers")
		}
		switch http.CanonicalHeaderKey(name) {
		case "Host", "Content-Length", "Content-Type", "Transfer-Encoding", "Connection":
			return wrong("headers") // these are ours to say
		case "Authorization":
			if h.Username != "" {
				return wrong("headers")
			}
		}
		usesKey = usesKey || strings.Contains(value, "{key}")
	}
	if h.Success != nil && (h.Success.Field == "" || len(h.Success.Is) == 0) {
		return wrong("success")
	}
	switch h.Numbers {
	case Plain, Plus, Local:
	default:
		return wrong("numbers")
	}
	var text, to bool
	body, err := h.read()
	if err != nil {
		return wrong("body")
	}
	fill(body, func(s string) string {
		to, text, usesKey = to || strings.Contains(s, "{to}"), text || strings.Contains(s, "{text}"), usesKey || strings.Contains(s, "{key}")
		return s
	})
	if !to || !text {
		return wrong("body")
	}
	if usesKey != (h.Key != "") {
		return wrong("key")
	}
	return nil
}

// NeedsSender says whether the provider is told a name that the message comes from.
func (h HTTP) NeedsSender() bool {
	body, err := h.read()
	needs := false
	if err == nil {
		fill(body, func(s string) string { needs = needs || strings.Contains(s, "{sender}"); return s })
	}
	return needs
}

func (h HTTP) read() (map[string]any, error) {
	d := json.NewDecoder(bytes.NewReader(h.Body))
	d.UseNumber() // so that a long number stays as it was typed
	var body map[string]any
	if err := d.Decode(&body); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, ErrSettings
	}
	switch h.Format {
	case JSON:
		return body, nil
	case Form:
		for _, v := range body {
			if _, ok := v.(string); !ok {
				return nil, ErrSettings
			}
		}
		return body, nil
	}
	return nil, ErrSettings
}

// fill changes every text in a JSON value, but not the names of its fields. The message is put in
// after reading the JSON, so nothing in it can change the request.
func fill(v any, with func(string) string) any {
	switch v := v.(type) {
	case string:
		return with(v)
	case []any:
		for i := range v {
			v[i] = fill(v[i], with)
		}
	case map[string]any:
		for k := range v {
			v[k] = fill(v[k], with)
		}
	}
	return v
}

// number writes one as the provider wants it, or gives nothing if it cannot.
func (h HTTP) number(to string) string {
	switch h.Numbers {
	case Plus:
		return to
	case Local:
		if rest, ok := strings.CutPrefix(to, kenya); ok && len(rest) == 9 {
			return "0" + rest
		}
		return ""
	}
	return to[1:]
}

// fields is the body with everything in its place.
func (h HTTP) fields(m SMS) (map[string]any, bool) {
	if !phone.MatchString(m.To) || strings.TrimSpace(m.Text) == "" || m.Sender == "" && h.NeedsSender() {
		return nil, false
	}
	to := h.number(m.To)
	if to == "" {
		return nil, false
	}
	fields, err := h.read()
	if err != nil {
		return nil, false
	}
	// One pass, so that a message with {to} in it stays as it is.
	fill(fields, strings.NewReplacer("{to}", to, "{text}", m.Text, "{sender}", m.Sender, "{key}", h.Key).Replace)
	return fields, true
}

// Show is the request for a message as text, to compare with a provider's guide. The key and the
// password are not in it.
func (h HTTP) Show(m SMS) string {
	if h.Key != "" {
		h.Key = hidden
	}
	fields, ok := h.fields(m)
	if !ok {
		return ""
	}
	var out strings.Builder
	fmt.Fprintf(&out, "POST %s\n", h.URL)
	if h.Username != "" {
		fmt.Fprintf(&out, "Authorization: Basic %s\n", hidden)
	}
	for _, name := range slices.Sorted(maps.Keys(h.Headers)) {
		fmt.Fprintf(&out, "%s: %s\n", name, strings.ReplaceAll(h.Headers[name], "{key}", h.Key))
	}
	if h.Format == Form {
		out.WriteString("Content-Type: application/x-www-form-urlencoded\n")
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			fmt.Fprintf(&out, "\n%s = %s", name, fields[name])
		}
		return out.String()
	}
	out.WriteString("Content-Type: application/json\n\n")
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if e.Encode(fields) != nil {
		return ""
	}
	return strings.TrimRight(out.String(), "\n")
}

func (h HTTP) SendSMS(ctx context.Context, m SMS) Result {
	if h.Check() != nil {
		return failed(ProblemSettings)
	}
	fields, ok := h.fields(m)
	if !ok {
		return failed(ProblemMessage)
	}
	var body []byte
	kind := "application/json"
	if h.Format == Form {
		kind = "application/x-www-form-urlencoded"
		form := url.Values{}
		for k, v := range fields {
			form.Set(k, v.(string))
		}
		body = []byte(form.Encode())
	} else {
		var err error
		if body, err = json.Marshal(fields); err != nil {
			return failed(ProblemMessage)
		}
	}

	var began atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteHeaders: func() { began.Store(true) }})
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return failed(ProblemSettings)
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("User-Agent", "PesaCast-Server")
	for name, value := range h.Headers {
		r.Header.Set(name, strings.ReplaceAll(value, "{key}", h.Key))
	}
	if h.Username != "" {
		r.SetBasicAuth(h.Username, h.Password)
	}
	r.Header.Set("Content-Type", kind)
	client := deliver.Client(h.AllowPrivate, r.URL.Scheme == "http")
	defer client.CloseIdleConnections()
	res, err := client.Do(r)
	if err != nil {
		if began.Load() {
			return failed(ProblemNoReceipt)
		}
		return notConnected(err)
	}
	defer res.Body.Close()
	return h.judge(res)
}

func (h HTTP) judge(res *http.Response) Result {
	out := Result{Status: res.StatusCode, Problem: ProblemRefused}
	switch {
	case res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusForbidden:
		out.Problem = ProblemSignIn
	case res.StatusCode == http.StatusTooManyRequests, res.StatusCode == http.StatusServiceUnavailable:
		out.Again = true
	case res.StatusCode >= 500:
		out.Problem = ProblemNoReceipt // it may have failed after sending
	case res.StatusCode < 200 || res.StatusCode >= 300:
	case h.Success == nil:
		return Result{OK: true, Status: res.StatusCode}
	default:
		d := json.NewDecoder(io.LimitReader(res.Body, 64<<10))
		d.UseNumber()
		var answer any
		if d.Decode(&answer) != nil {
			out.Problem = ProblemNoReceipt
			return out
		}
		value, ok := at(answer, h.Success.Field)
		if !ok {
			out.Problem = ProblemNoReceipt
		} else if slices.Contains(h.Success.Is, value) {
			return Result{OK: true, Status: res.StatusCode}
		}
	}
	return out
}

// at finds a plain value in a JSON answer, and gives it as text.
func at(v any, path string) (string, bool) {
	for step := range strings.SplitSeq(path, ".") {
		switch in := v.(type) {
		case map[string]any:
			v = in[step]
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 || i >= len(in) {
				return "", false
			}
			v = in[i]
		default:
			return "", false
		}
	}
	switch v.(type) {
	case string, bool, json.Number:
		return fmt.Sprint(v), true
	}
	return "", false
}

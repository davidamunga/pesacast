package api

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"
)

func aPNG(t *testing.T, side int) []byte {
	t.Helper()
	var b bytes.Buffer
	must(t, png.Encode(&b, image.NewGray(image.Rect(0, 0, side, side))))
	return b.Bytes()
}

func TestLooks(t *testing.T) {
	t.Parallel()
	s, b := ready(t)
	h := s.till("Mama Njeri Stores")
	mine := func() map[string]any { return b.list("/api/businesses")[0] }
	if got := mine(); got["color"] != "" || got["logo"] != "" {
		t.Fatal(got)
	}

	for _, wrong := range []string{"red", "#fff", "#12345g", "#1234567", "url(x)"} {
		if no := b.want(422, "invalid", "POST", h.path("/color"), form{"color": wrong}); no["field"] != "color" {
			t.Fatal(wrong, no)
		}
	}
	b.want(204, "", "POST", h.path("/color"), form{"color": "#B91C1C"})
	if got := mine(); got["color"] != "#b91c1c" {
		t.Fatal(got)
	}
	b.want(204, "", "POST", h.path("/color"), form{"color": ""})
	if got := mine(); got["color"] != "" {
		t.Fatal(got)
	}

	b.want(404, "not_found", "GET", h.path("/logo"), nil)
	good := aPNG(t, 192)
	send := func(picture []byte) form { return form{"png": base64.StdEncoding.EncodeToString(picture)} }
	for name, wrong := range map[string][]byte{
		"nothing": nil, "no picture": []byte("<svg onload=alert(1)>"), "too large": aPNG(t, 513), "cut off": good[:len(good)/2],
	} {
		if no := b.want(422, "invalid", "POST", h.path("/logo"), send(wrong)); no["field"] != "logo" {
			t.Fatal(name, no)
		}
	}
	b.want(400, "bad_request", "POST", h.path("/logo"), form{"png": "not base64!"})
	b.want(400, "bad_request", "POST", h.path("/logo"), send(make([]byte, maxLogoForm)))
	b.want(204, "", "POST", h.path("/logo"), send(append(bytes.Clone(good), "<script>"...)))
	first := mine()["logo"]
	res, body := b.raw(h.path("/logo"))
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || strings.Contains(body, "script") {
		t.Fatal(res.Status, res.Header)
	}
	if size, err := png.DecodeConfig(strings.NewReader(body)); err != nil || size.Width != 192 {
		t.Fatal(size, err)
	}
	b.want(204, "", "POST", h.path("/logo"), send(good))
	if second := mine()["logo"]; first == "" || second == first {
		t.Fatal(first, second)
	}
	b.want(204, "", "DELETE", h.path("/logo"), nil)
	b.want(204, "", "DELETE", h.path("/logo"), nil)
	b.want(404, "not_found", "GET", h.path("/logo"), nil)

	stranger := s.browser("203.0.113.2")
	stranger.want(401, "signed_out", "GET", h.path("/logo"), nil)
	stranger.want(401, "signed_out", "POST", h.path("/logo"), send(good))
}

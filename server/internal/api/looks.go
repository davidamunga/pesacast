package api

import (
	"bytes"
	"image/png"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/davidamunga/pesacast/server/internal/store"
)

const (
	maxLogo     = 512       // pixels on a side. The pages make it 192 before they send it
	maxLogoForm = 512 << 10 // the PNG as base64
)

var aColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func (a *admin) changeColor(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	var form struct{ Color string }
	if err := read(w, r, &form); err != nil {
		return nil, err
	}
	color := strings.ToLower(form.Color)
	if color != "" && !aColor.MatchString(color) {
		return nil, invalid("color", "Choose a color like #007a2c.")
	}
	return nil, a.Store.SetColor(r.Context(), b, color)
}

func (a *admin) changeLogo(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	var form struct{ PNG []byte }
	if err := readUpTo(w, r, &form, maxLogoForm); err != nil {
		return nil, err
	}
	bad := invalid("logo", "This picture can't be used. Try another PNG or JPEG.")
	// Its size comes first: a small file can hold a picture that fills the memory.
	size, err := png.DecodeConfig(bytes.NewReader(form.PNG))
	if err != nil || size.Width > maxLogo || size.Height > maxLogo {
		return nil, bad
	}
	picture, err := png.Decode(bytes.NewReader(form.PNG))
	if err != nil {
		return nil, bad
	}
	// Written again, so that only a picture is kept, and nothing that was hidden in the file.
	var clean bytes.Buffer
	if err := png.Encode(&clean, picture); err != nil {
		return nil, err
	}
	return nil, a.Store.SetLogo(r.Context(), b, clean.Bytes())
}

func (a *admin) removeLogo(_ http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	return nil, a.Store.RemoveLogo(r.Context(), b)
}

func (a *admin) logo(w http.ResponseWriter, r *http.Request, b store.BusinessID) (any, error) {
	picture, err := a.Store.Logo(r.Context(), b)
	if err != nil {
		return nil, err
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // its address changes with it
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(picture))
	return written{}, nil
}

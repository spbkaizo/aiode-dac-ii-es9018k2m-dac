// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func newWeb(t *testing.T) (http.Handler, *fake) {
	t.Helper()
	a, f, _ := newApp(t)
	for _, c := range []string{"DAC Locked", "DAC Measured Sample Rate", "DSP Filter Shape", "Oversampling Filter Switch"} {
		f.values[c] = "0"
	}
	f.values["Custom Filter Stage 1 Coefficients"] = "0x00,0x1f,0x00"
	w := &web{app: a, maxDB: -6, hosts: []string{"localhost", "pi", "pi.local"}}
	return w.handler(), f
}

// A path such as "/control?DPLL+Bandwidth" also sends that control name.
func request(h http.Handler, method, host, path, value string, header ...string) *httptest.ResponseRecorder {
	path, name, _ := strings.Cut(path, "?")
	name, _ = url.QueryUnescape(name)
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(url.Values{"name": {name}, "value": {value}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestWebPage(t *testing.T) {
	h, _ := newWeb(t)
	rec := request(h, "GET", "pi.local:8032", "/", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "-18.00 dB") || !strings.Contains(rec.Body.String(), "Load sharp-44") {
		t.Fatalf("%d: %s", rec.Code, rec.Body)
	}
}

func TestWebChanges(t *testing.T) {
	for _, c := range []struct{ path, value, call string }{
		{"/volume", "-20", "-q -- sset Digital -20.0dB"},
		{"/volume", "-6", "-q -- sset Digital -6.0dB"},
		{"/control?DSP+Filter+Shape", "2", "DSP Filter Shape=2"},
		{"/control?THD+3rd+Harmonic+Coefficient", "-40", "THD 3rd Harmonic Coefficient=-40"},
		{"/control?Phase+Invert+Switch", "on,off", "Phase Invert Switch=on,off"},
		{"/filter", "off", "Custom Filter Switch=off"},
		{"/filter", "on", "Custom Filter Switch=on"},
		{"/preset", "vendor", "THD 2nd Harmonic Coefficient=272"},
	} {
		h, f := newWeb(t)
		rec := request(h, "POST", "192.168.1.5:8032", c.path, c.value)
		if rec.Code != http.StatusSeeOther || !slices.Contains(f.calls, c.call) {
			t.Errorf("%s %s: %d, calls %q", c.path, c.value, rec.Code, f.calls)
		}
	}
}

func TestWebNothingLoaded(t *testing.T) {
	h, f := newWeb(t)
	f.values["Custom Filter Stage 1 Coefficients"] = "0x00,0x00,0x00"
	rec := request(h, "POST", "pi", "/filter", "on")
	if rec.Code != 400 || slices.Contains(f.calls, "Custom Filter Switch=on") {
		t.Fatalf("%d, calls %q", rec.Code, f.calls)
	}
}

func TestWebRefuses(t *testing.T) {
	for _, c := range []struct {
		name, method, host, path, value string
		code                            int
		header                          []string
	}{
		{"above the limit", "POST", "pi", "/volume", "-5.5", 400, nil},
		{"not a number", "POST", "pi", "/volume", "NaN", 400, nil},
		{"bad shape", "POST", "pi", "/control?DSP+Filter+Shape", "3", 400, nil},
		{"out of range", "POST", "pi", "/control?DPLL+Bandwidth", "15", 400, nil},
		{"volume past its limit", "POST", "pi", "/control?Digital+Playback+Volume", "255,255", 400, nil},
		{"unchecked custom switch", "POST", "pi", "/control?Custom+Filter+Switch", "on", 400, nil},
		{"bad filter", "POST", "pi", "/filter", "../x", 400, nil},
		{"bad preset", "POST", "pi", "/preset", "loud", 400, nil},
		{"GET changes nothing", "GET", "pi", "/volume", "-20", 405, nil},
		{"other origin", "POST", "pi", "/volume", "-20", 403, []string{"Sec-Fetch-Site", "cross-site"}},
		{"rebound name", "POST", "evil.example", "/volume", "-20", 403, nil},
	} {
		h, f := newWeb(t)
		rec := request(h, c.method, c.host, c.path, c.value, c.header...)
		if rec.Code != c.code || len(f.calls) > 1 || (len(f.calls) == 1 && !strings.HasPrefix(f.calls[0], "sget")) {
			t.Errorf("%s: %d, calls %q", c.name, rec.Code, f.calls)
		}
	}
}

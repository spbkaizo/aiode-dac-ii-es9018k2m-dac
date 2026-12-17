// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web.html
var webPage string

var webTemplate = template.Must(template.New("web").Parse(webPage))

const (
	defaultListen = "127.0.0.1:8032"
	defaultMaxDB  = -6.0 // the RCA outputs clip near full scale
)

type web struct {
	app   app
	maxDB float64
	hosts []string   // host names accepted besides IP addresses
	mu    sync.Mutex // one mixer operation at a time
}

type webData struct {
	Locked, Rate, Volume, Shape, Custom, Oversampling string
	MaxDB                                             float64
	Filters                                           []string
	Error                                             string
}

// serveWeb serves the control page until it fails.
func (a app) serveWeb() error {
	conf, err := readConfig(a.config)
	if err != nil {
		return err
	}
	listen, maxDB := defaultListen, defaultMaxDB
	if v := conf["web_listen"]; v != "" {
		listen = v
	}
	if v := conf["web_max_db"]; v != "" {
		if maxDB, err = strconv.ParseFloat(v, 64); err != nil || !(maxDB >= -127.5 && maxDB <= 0) {
			return fmt.Errorf("web_max_db must be between -127.5 and 0")
		}
	}
	name, err := os.Hostname()
	if err != nil {
		return err
	}
	hosts := []string{"localhost", name, name + ".local"}
	// Other names this machine is known by, such as its full DNS name
	hosts = append(hosts, strings.Fields(strings.ReplaceAll(conf["web_hosts"], ",", " "))...)
	w := &web{app: a, maxDB: maxDB, hosts: hosts}
	server := &http.Server{
		Addr:         listen,
		Handler:      w.handler(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second, // loading a filter takes a while
	}
	fmt.Fprintf(a.out, "listening on http://%s\n", listen)
	return server.ListenAndServe()
}

func (w *web) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", w.page)
	mux.HandleFunc("POST /volume", w.action(w.setVolume))
	mux.HandleFunc("POST /shape", w.action(w.setShape))
	mux.HandleFunc("POST /filter", w.action(w.setFilter))
	mux.HandleFunc("POST /preset", w.action(func(a app, v string) error { return a.preset([]string{v}) }))
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		// A web site can point its own name at this address (DNS rebinding)
		if !w.knownHost(r.Host) {
			http.Error(rw, "unknown host name", http.StatusForbidden)
			return
		}
		protected.ServeHTTP(rw, r)
	})
}

func (w *web) knownHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.Trim(hostport, "[]")
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, h := range w.hosts {
		if strings.EqualFold(host, h) {
			return true
		}
	}
	return false
}

// action runs one change for the form field "value", then shows the page again.
func (w *web) action(change func(app, string) error) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(rw, r.Body, 1<<10)
		value := r.PostFormValue("value")
		w.mu.Lock()
		a := w.app
		a.out = io.Discard // the commands print for the terminal
		err := change(a, value)
		w.mu.Unlock()
		if errors.Is(err, errUsage) {
			err = fmt.Errorf("bad value %q", value)
		}
		if err != nil {
			w.render(rw, http.StatusBadRequest, err)
			return
		}
		http.Redirect(rw, r, "/", http.StatusSeeOther)
	}
}

func (w *web) setVolume(a app, value string) error {
	db, err := strconv.ParseFloat(value, 64)
	if err == nil && db > w.maxDB {
		return fmt.Errorf("the web page is limited to %g dB", w.maxDB)
	}
	return a.volume([]string{value})
}

func (w *web) setShape(a app, value string) error {
	if value != "0" && value != "1" && value != "2" {
		return errUsage
	}
	return a.mixer.set("DSP Filter Shape", value)
}

func (w *web) setFilter(a app, value string) error {
	// "on" returns to the filter already loaded, for comparing by ear
	if value == "on" {
		// The coefficient RAM is empty after power on
		c, err := a.mixer.get("Custom Filter Stage 1 Coefficients")
		if err != nil {
			return err
		}
		if strings.Trim(c, "0x,") == "" {
			return errors.New("no custom filter has been loaded yet")
		}
		return a.mixer.set("Custom Filter Switch", "on")
	}
	return a.load(value)
}

func (w *web) page(rw http.ResponseWriter, _ *http.Request) {
	w.render(rw, http.StatusOK, nil)
}

func (w *web) render(rw http.ResponseWriter, code int, failure error) {
	w.mu.Lock()
	data, err := w.read()
	w.mu.Unlock()
	if failure == nil {
		failure = err
	} else if err != nil {
		failure = errors.Join(failure, err)
	}
	if failure != nil {
		data.Error = failure.Error()
		if code == http.StatusOK {
			code = http.StatusInternalServerError
		}
	}
	var buf bytes.Buffer
	if err := webTemplate.Execute(&buf, data); err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	rw.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	rw.WriteHeader(code)
	rw.Write(buf.Bytes())
}

// read gathers what the page shows.  Caller holds mu.
func (w *web) read() (webData, error) {
	d := webData{MaxDB: w.maxDB}
	var errs []error
	get := func(control string) string {
		v, err := w.app.mixer.get(control)
		if err != nil {
			errs = append(errs, err)
		}
		return v
	}
	d.Locked = get("DAC Locked")
	d.Rate = get("DAC Measured Sample Rate")
	d.Shape = get("DSP Filter Shape")
	d.Custom = get("Custom Filter Switch")
	d.Oversampling = get("Oversampling Filter Switch")
	var err error
	if d.Volume, err = w.app.currentVolume(); err != nil {
		errs = append(errs, err)
	}
	// A missing filter directory only hides the filter buttons
	d.Filters, _ = w.app.filters()
	if len(errs) > 0 {
		return d, errs[0]
	}
	return d, nil
}

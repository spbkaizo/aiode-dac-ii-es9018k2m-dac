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
	"path/filepath"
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
	app    app
	maxDB  float64
	params string     // ALSA's hw_params file for the playback stream
	hosts  []string   // host names accepted besides IP addresses
	mu     sync.Mutex // one mixer operation at a time
}

type webData struct {
	Locked, Automuted, Rate, Stream, Volume string
	Custom                                  bool
	ReadOnly                                bool
	Loaded                                  string
	MaxDB                                   float64
	Filters                                 []string
	Groups                                  []group
	Error                                   string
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
	params := filepath.Join("/proc/asound", a.mixer.cardName(), "pcm0p/sub0/hw_params")
	w := &web{app: a, maxDB: maxDB, hosts: hosts, params: params}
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
	mux.HandleFunc("POST /control", w.action(w.setControl))
	mux.HandleFunc("POST /filter", w.action(w.setFilter))
	mux.HandleFunc("POST /preset", w.action(func(a app, r *http.Request) error {
		return a.preset([]string{r.PostFormValue("value")})
	}))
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

// action runs one change for a submitted form, then shows the page again.
func (w *web) action(change func(app, *http.Request) error) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(rw, r.Body, 1<<10)
		w.mu.Lock()
		a := w.app
		a.out = io.Discard // the commands print for the terminal
		err := change(a, r)
		w.mu.Unlock()
		if errors.Is(err, errUsage) {
			err = fmt.Errorf("bad value %q", r.PostFormValue("value"))
		}
		if err != nil {
			w.render(rw, http.StatusBadRequest, err)
			return
		}
		http.Redirect(rw, r, "/", http.StatusSeeOther)
	}
}

func (w *web) setVolume(a app, r *http.Request) error {
	value := r.PostFormValue("value")
	db, err := strconv.ParseFloat(value, 64)
	if err == nil && db > w.maxDB {
		return fmt.Errorf("the web page is limited to %g dB", w.maxDB)
	}
	return a.volume([]string{value})
}

func (w *web) setControl(a app, r *http.Request) error {
	out, err := a.mixer.contents()
	if err != nil {
		return err
	}
	name, value := r.PostFormValue("name"), r.PostFormValue("value")
	if err := check(parseContents(out), name, value); err != nil {
		return err
	}
	return a.mixer.set(name, value)
}

func (w *web) setFilter(a app, r *http.Request) error {
	value := r.PostFormValue("value")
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
	d := webData{MaxDB: w.maxDB, Stream: stream(w.params), ReadOnly: readOnlyRoot()}
	// A missing filter directory only hides the filter buttons
	d.Filters, _ = w.app.filters()
	out, err := w.app.mixer.contents()
	if err != nil {
		return d, err
	}
	all := parseContents(out)
	d.Locked = all["DAC Locked"].value
	d.Automuted = all["DAC Automuted"].value
	d.Rate = all["DAC Measured Sample Rate"].value
	d.Custom = all["Custom Filter Switch"].value == "on"
	d.Loaded = loadedFilter(w.app.filterDir, all)
	d.Groups = groups(all)
	d.Volume, err = w.app.currentVolume()
	return d, err
}

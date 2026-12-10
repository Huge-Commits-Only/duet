// Package server is the HTTP side of Duet: the pages, the live event stream
// and the endpoints the phones call. The game itself lives in internal/game.
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"

	"duet/internal/game"
	"duet/web"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

// app adds the HTTP handlers to a game.
type app struct {
	*game.Game
	joins *joinLimit
}

// maxBadJoins is how many joins with a wrong code one address may try per badJoinsFor: the code has
// only 16.7 million values, so a script on the network could otherwise find it in under an hour.
const maxBadJoins = 20

var badJoinsFor = 10 * time.Minute

// joinLimit counts joins with a wrong code per client address. The whole count starts over every badJoinsFor.
type joinLimit struct {
	mu    sync.Mutex
	since time.Time
	bad   map[string]int
}

// blocked reports whether ip used up its wrong codes; bad adds one more.
func (l *joinLimit) blocked(ip string, bad bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.since) >= badJoinsFor {
		l.since, l.bad = time.Now(), map[string]int{}
	}
	if bad {
		l.bad[ip]++
	}
	return l.bad[ip] >= maxBadJoins
}

// clientIP is the phone's address. Behind Nginx Proxy Manager every request comes from the proxy, which
// puts the real one in X-Real-IP; the header is trusted only from a home or local address, where such a proxy runs.
func clientIP(r *http.Request) string {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	peer := net.ParseIP(ip)
	if real := net.ParseIP(r.Header.Get("X-Real-IP")); real != nil && peer != nil && (peer.IsLoopback() || peer.IsPrivate()) {
		return real.String()
	}
	return ip
}

// bodyTime is how long a phone may take to send what it taps; a stalled upload must not hold a connection.
var bodyTime = 30 * time.Second

// maxStreams caps the open event streams: each holds a connection and a goroutine for the whole evening,
// and a projector with a few phones needs a handful.
const maxStreams = 32

// homeSuffixes end the names a home network gives its machines; nobody can register one on the internet.
var homeSuffixes = []string{".local", ".lan", ".home.arpa", ".internal", ".home", ".localdomain"}

// knownHost tells whether a request is addressed to the game itself: by an IP address, a home network
// name or the PUBLIC_URL domain. A web page on any other domain may point its name at this server
// (DNS rebinding) and play along with the join code from /events, so every other name is turned away.
func knownHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if u, err := url.Parse(os.Getenv("PUBLIC_URL")); err == nil && u.Hostname() != "" && strings.EqualFold(u.Hostname(), host) {
		return true
	}
	return net.ParseIP(host) != nil || !strings.Contains(host, ".") ||
		slices.ContainsFunc(homeSuffixes, func(s string) bool { return strings.HasSuffix(host, s) })
}

func (g app) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "ta przeglądarka nie obsługuje podglądu na żywo", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // nginx (Nginx Proxy Manager) must not buffer the stream
	ch := g.Subscribe(r.URL.Query().Get("id"))
	defer g.Unsubscribe(ch)
	ping := time.NewTicker(25 * time.Second) // keeps the proxy from timing out an idle stream
	defer ping.Stop()
	rc := http.NewResponseController(w)
	for {
		var msg []byte
		select {
		case b := <-ch:
			msg = fmt.Appendf(nil, "data: %s\n\n", b)
		case <-ping.C:
			msg = []byte(": ping\n\n")
		case <-r.Context().Done():
			return
		}
		// a phone that stopped reading frees its stream instead of blocking it for good
		_ = rc.SetWriteDeadline(time.Now().Add(bodyTime))
		if _, err := w.Write(msg); err != nil {
			return // client went away
		}
		fl.Flush()
	}
}

func (g app) handleJoin(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyTime))
	var in struct {
		ID, Name, Color, Form, Key string
		Pair                       int
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil {
		http.Error(w, game.ErrBad.Error(), http.StatusBadRequest)
		return
	}
	ip := clientIP(r)
	if g.joins.blocked(ip, false) {
		in.Key = "" // no more guessing; a phone that already has a seat needs no code and still gets in
	}
	err := g.JoinAs(in.ID, in.Name, in.Color, in.Form, in.Key, in.Pair)
	if err == game.ErrKey {
		g.joins.blocked(ip, true)
	}
	switch err {
	case nil:
		w.WriteHeader(http.StatusNoContent)
	case game.ErrKey:
		http.Error(w, err.Error(), http.StatusForbidden)
	case game.ErrFull, game.ErrColor, game.ErrTaken:
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func (g app) handleAct(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyTime))
	var in struct{ ID, Act, Key, Value, Step string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
		http.Error(w, game.ErrBad.Error(), http.StatusBadRequest)
		return
	}
	if err := g.ActAt(in.Step, in.ID, in.Act, in.Key, in.Value); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleBackup hands a seated player everything saved between evenings as one file.
func (g app) handleBackup(w http.ResponseWriter, r *http.Request) {
	data, err := g.Backup(r.URL.Query().Get("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="duet-kopia-`+time.Now().Format(time.DateOnly)+`.json"`)
	_, _ = w.Write(data) // nothing to do if the client went away
}

// handleRestore replaces the saved data with an uploaded backup file.
func (g app) handleRestore(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyTime))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
	if err == nil {
		err = g.Restore(r.URL.Query().Get("id"), data)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// baseURL is the address phones should open: PUBLIC_URL, or whatever the screen was opened with.
func baseURL(r *http.Request) string {
	if u := os.Getenv("PUBLIC_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// joinURL is what the QR code holds; the projector also prints it under the code.
func (g app) joinURL(r *http.Request) string { return baseURL(r) + "/play?k=" + g.Key() } // key never changes after start

func (g app) handleQR(w http.ResponseWriter, r *http.Request) {
	png, err := qrcode.Encode(g.joinURL(r), qrcode.Medium, 512)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png) // nothing to do if the client went away
}

// Handler serves one game: the pages, their assets and the API.
func Handler(gm *game.Game) http.Handler {
	g := app{gm, &joinLimit{}}
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, web.FS, name) }
	}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/screen", http.StatusFound))
	mux.HandleFunc("GET /screen", page("screen.html"))
	mux.HandleFunc("GET /play", page("play.html"))
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(web.FS)))
	mux.HandleFunc("GET /qr.png", g.handleQR)
	mux.HandleFunc("GET /link", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, g.joinURL(r)) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		if err := g.Healthy(); err != nil { // the data volume is full or read-only: the evening is not being saved
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok")
	})
	streams := make(chan struct{}, maxStreams)
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		select {
		case streams <- struct{}{}:
			defer func() { <-streams }()
			g.handleEvents(w, r)
		default:
			http.Error(w, "za dużo otwartych ekranów: zamknij niepotrzebne karty z grą i odśwież stronę", http.StatusServiceUnavailable)
		}
	})
	mux.HandleFunc("POST /api/join", g.handleJoin)
	mux.HandleFunc("POST /api/act", g.handleAct)
	mux.HandleFunc("GET /api/backup", g.handleBackup)
	mux.HandleFunc("POST /api/restore", g.handleRestore)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !knownHost(r.Host) {
			http.Error(w, "Duet nie zna adresu "+r.Host+": ustaw PUBLIC_URL na adres, pod którym otwierasz grę", http.StatusMisdirectedRequest)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer") // the join code is in the /play address
		h.Set("X-Frame-Options", "DENY")
		// scripts only from files of the game; styles stay inline: the pages set colors per player in style=""
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	})
}

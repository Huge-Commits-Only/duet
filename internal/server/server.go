// Package server is the HTTP side of Duet: the pages, the live event stream
// and the endpoints the phones call. The game itself lives in internal/game.
package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"duet/internal/game"
	"duet/web"

	qrcode "github.com/skip2/go-qrcode"
)

// app adds the HTTP handlers to a game.
type app struct{ *game.Game }

// bodyTime is how long a phone may take to send what it taps; a stalled upload must not hold a connection.
var bodyTime = 30 * time.Second

// maxBackup is the largest backup file taken: at some 300 bytes a round, a game every evening for over four years.
// shortcut: the file is held in memory whole, and mem_limit in docker-compose.yml has room for this much; raise both.
const maxBackup = 10 << 20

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
	if u, err := url.Parse(publicURL()); err == nil && u.Hostname() != "" && strings.EqualFold(u.Hostname(), host) {
		return true
	}
	return net.ParseIP(host) != nil || !strings.Contains(host, ".") ||
		slices.ContainsFunc(homeSuffixes, func(s string) bool { return strings.HasSuffix(host, s) })
}

func (g app) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // nginx (Nginx Proxy Manager) must not buffer the stream
	ch := g.Subscribe(r.URL.Query().Get("id"))
	defer g.Unsubscribe(ch)
	ping := time.NewTicker(25 * time.Second) // keeps the proxy from timing out an idle stream; a page that misses them opens a new one
	defer ping.Stop()
	rc := http.NewResponseController(w)
	// a page left open through an update of the game (a projector that is never closed) sees another tag and reloads
	_, _ = fmt.Fprintf(w, "event: version\ndata: %s\n\n", webTag()) // a client already gone shows up on the next write
	for {
		var msg []byte
		select {
		case b := <-ch:
			msg = fmt.Appendf(nil, "data: %s\n\n", b)
		case <-ping.C:
			msg = []byte("event: ping\ndata: 1\n\n")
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
	switch err := g.JoinAs(in.ID, in.Name, in.Color, in.Form, in.Key, in.Pair); err {
	case nil:
		w.WriteHeader(http.StatusNoContent)
	case game.ErrKey:
		http.Error(w, err.Error(), http.StatusForbidden)
	case game.ErrFull, game.ErrNoSeat, game.ErrColor, game.ErrTaken:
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
	id := r.URL.Query().Get("id")
	if !g.MayRestore(id) { // asked before the file is taken in: anyone at home could fill the memory with a few
		http.Error(w, game.ErrBad.Error(), http.StatusForbidden)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBackup))
	if err != nil {
		http.Error(w, "plik nie dotarł w całości albo jest za duży jak na kopię Duet", http.StatusBadRequest)
		return
	}
	if err := g.Restore(id, data); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// publicURL is the address set in PUBLIC_URL, if any; one typed without http:// gets it, as phones and the QR code need it.
func publicURL() string {
	u := strings.TrimRight(os.Getenv("PUBLIC_URL"), "/")
	if u != "" && !strings.Contains(u, "://") {
		u = "http://" + u
	}
	return u
}

// baseURL is the address phones should open: PUBLIC_URL, or whatever the screen was opened with.
func baseURL(r *http.Request) string {
	if u := publicURL(); u != "" {
		return u
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// joinURL is the address that seats a phone: the projector prints it under the code. Short, to type it by hand.
func (g app) joinURL(r *http.Request) string { return baseURL(r) + "/j/" + g.Key() } // key never changes after start

// qrURL is joinURL as the QR code holds it. Capitals take fewer squares in a QR code than small letters, and the
// fewer there are, the bigger each one is on the wall: that is what a phone across the room needs.
func (g app) qrURL(r *http.Request) string {
	scheme, rest, _ := strings.Cut(g.joinURL(r), "://")
	return scheme + "://" + strings.ToUpper(rest)
}

// handleQR draws the code as vector squares, sharp at any size. They stand on light grey, not white: in a dark room
// a camera sees a white square on the wall as one bright blur.
func (g app) handleQR(w http.ResponseWriter, r *http.Request) {
	qr, err := qrcode.New(g.qrURL(r), qrcode.Low) // no dirt or folds on a wall to correct for
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var path strings.Builder
	dots := qr.Bitmap() // with the quiet zone of four squares around it
	for y, row := range dots {
		for x, dark := range row {
			if dark {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	// nothing to do if the client went away
	_, _ = fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %[1]d" shape-rendering="crispEdges"><path fill="#dcdcdc" d="M0 0h%[1]dv%[1]dH0z"/><path d="%s"/></svg>`, len(dots), path.String())
}

// webTag changes with the pages and their assets, that is only with the binary.
var webTag = sync.OnceValue(func() string {
	sum := sha256.New()
	files, _ := fs.Glob(web.FS, "*") // the pattern is valid and the files are in the binary
	for _, name := range files {
		b, _ := web.FS.ReadFile(name)
		_, _ = sum.Write(b)
	}
	return fmt.Sprintf("%x", sum.Sum(nil)[:8])
})

// embedded serves the pages and their assets, all under one tag: a phone opening the page again asks for them and
// is told to use what it has, fonts included.
func embedded(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"`+webTag()+`"`)
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

// Handler serves one game: the pages, their assets and the API.
func Handler(gm *game.Game) http.Handler {
	g := app{gm}
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, web.FS, name) }
	}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/screen", http.StatusFound))
	mux.Handle("GET /screen", embedded(page("screen.html")))
	mux.Handle("GET /play", embedded(page("play.html")))
	mux.Handle("GET /static/", embedded(http.StripPrefix("/static/", http.FileServerFS(web.FS))))
	mux.HandleFunc("GET /qr.svg", g.handleQR)
	join := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/play?k="+url.QueryEscape(strings.ToLower(r.PathValue("key"))), http.StatusFound)
	}
	mux.HandleFunc("GET /j/{key}", join)
	mux.HandleFunc("GET /J/{key}", join) // from the QR code, see qrURL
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
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Referrer-Policy", "no-referrer") // the join code is in the /play address
		h.Set("X-Frame-Options", "DENY")
		// scripts only from files of the game; styles stay inline: the pages set colors per player in style=""
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	})
}

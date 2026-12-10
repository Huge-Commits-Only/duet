package server

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"duet/internal/game"
)

func TestBaseURL(t *testing.T) {
	r := httptest.NewRequest("GET", "http://duet.example.duckdns.org/qr.png", nil)
	if got := baseURL(r); got != "http://duet.example.duckdns.org" {
		t.Error(got)
	}
	r.Header.Set("X-Forwarded-Proto", "https")
	if got := baseURL(r); got != "https://duet.example.duckdns.org" {
		t.Error(got)
	}
	t.Setenv("PUBLIC_URL", "http://10.0.0.5:8080/")
	if got := baseURL(r); got != "http://10.0.0.5:8080" {
		t.Error(got)
	}
}

// The whole HTTP surface, the way a projector and a phone use it.
func TestAPI(t *testing.T) {
	g := game.New(t.TempDir())
	srv := httptest.NewServer(Handler(g))
	defer srv.Close()
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(method, path, body string) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		resp, err := noRedirect.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b := make([]byte, 1<<16)
		n, _ := resp.Body.Read(b)
		return resp.StatusCode, string(b[:n]), resp.Header
	}
	expect := func(what string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s: status %d, want %d", what, got, want)
		}
	}

	// pages and assets
	code, _, h := do("GET", "/", "")
	expect("root redirects to the projector", code, http.StatusFound)
	if h.Get("Location") != "/screen" {
		t.Errorf("redirect to %q", h.Get("Location"))
	}
	for _, path := range []string{"/screen", "/play", "/static/style.css", "/static/common.js", "/static/play.js", "/static/screen.js", "/static/icon-180.png", "/static/manifest.json", "/healthz"} {
		code, _, _ := do("GET", path, "")
		expect(path, code, http.StatusOK)
	}
	if _, _, h := do("GET", "/play", ""); h.Get("X-Frame-Options") != "DENY" || h.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("security headers missing: %v", h)
	}
	// no inline script may run: the pages load theirs from files
	for _, page := range []string{"/play", "/screen"} {
		_, body, h := do("GET", page, "")
		if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self';") || !strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(body, "<script>") {
			t.Errorf("%s: inline scripts allowed or present: %s", page, csp)
		}
	}
	code, _, h = do("GET", "/qr.png", "")
	expect("qr", code, http.StatusOK)
	if h.Get("Content-Type") != "image/png" {
		t.Errorf("qr content type %q", h.Get("Content-Type"))
	}

	t.Setenv("PUBLIC_URL", "https://duet.example.duckdns.org")
	if code, body, _ := do("GET", "/link", ""); code != http.StatusOK || body != "https://duet.example.duckdns.org/play?k="+g.Key() {
		t.Errorf("the address under the QR code must be the one in it: %d %q", code, body)
	}

	// joining needs the code from the QR link
	join := func(id, name, color, key string) int {
		body, _ := json.Marshal(map[string]any{"id": id, "name": name, "color": color, "key": key})
		code, _, _ := do("POST", "/api/join", string(body))
		return code
	}
	expect("join without the code", join("a", "Natalia", "#ff00aa", ""), http.StatusForbidden)
	expect("join", join("a", "Natalia", "#ff00aa", g.Key()), http.StatusNoContent)
	expect("join with bad data", join("b", "", "#ff00aa", g.Key()), http.StatusBadRequest)
	code, _, _ = do("POST", "/api/join", "not json")
	expect("join with a broken body", code, http.StatusBadRequest)

	// actions
	code, _, _ = do("POST", "/api/act", `{"id":"a","act":"config","key":"tone","value":"romantycznie"}`)
	expect("act", code, http.StatusNoContent)
	code, msg, _ := do("POST", "/api/act", `{"id":"a","act":"start"}`)
	expect("start alone", code, http.StatusBadRequest)
	if msg == "" {
		t.Error("a refused action must say why")
	}
	code, _, _ = do("POST", "/api/act", "not json")
	expect("act with a broken body", code, http.StatusBadRequest)

	// the live stream starts with the current state
	resp, err := http.Get(srv.URL + "/events?id=a")
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" || resp.Header.Get("X-Accel-Buffering") != "no" ||
		!strings.HasPrefix(string(buf[:n]), "data: {") || !strings.Contains(string(buf[:n]), `"romantycznie"`) {
		t.Errorf("event stream: %q", buf[:n])
	}

	// backup and restore
	code, _, _ = do("GET", "/api/backup?id=stranger", "")
	expect("backup for a stranger", code, http.StatusForbidden)
	code, backup, h := do("GET", "/api/backup?id=a", "")
	expect("backup", code, http.StatusOK)
	if !strings.Contains(h.Get("Content-Disposition"), "duet-kopia-") || !strings.Contains(backup, `"history"`) {
		t.Errorf("backup: %q %q", h.Get("Content-Disposition"), backup)
	}
	code, _, _ = do("POST", "/api/restore?id=a", backup)
	expect("restore", code, http.StatusNoContent)
	code, _, _ = do("POST", "/api/restore?id=a", `{"unrelated":true}`)
	expect("restore of a foreign file", code, http.StatusBadRequest)
}

// Guessing the join code stops after maxBadJoins wrong ones, the right code included; a seated phone still gets in.
func TestWrongCodesRunOut(t *testing.T) {
	g := game.New(t.TempDir())
	srv := httptest.NewServer(Handler(g))
	defer srv.Close()
	join := func(id, key string) int {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"ID": id, "Name": "Gracz " + id, "Color": "#123456", "Key": key})
		resp, err := http.Post(srv.URL+"/api/join", "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if join("a", g.Key()) != http.StatusNoContent {
		t.Fatal("the right code seats a phone")
	}
	for range maxBadJoins {
		if join("x", "zgaduję") != http.StatusForbidden {
			t.Fatal("a wrong code is turned away")
		}
	}
	if join("b", g.Key()) != http.StatusForbidden {
		t.Fatal("after too many wrong codes even the right one is turned away")
	}
	if join("a", "") != http.StatusNoContent {
		t.Fatal("a phone with a seat needs no code")
	}
}

// Behind Nginx Proxy Manager all requests come from the proxy: the limit goes by X-Real-IP,
// so one guesser does not lock everybody else out.
func TestWrongCodesPerPhoneBehindProxy(t *testing.T) {
	g := game.New(t.TempDir())
	srv := httptest.NewServer(Handler(g))
	defer srv.Close()
	join := func(id, key, ip string) int {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"ID": id, "Name": "Gracz " + id, "Color": "#123456", "Key": key})
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/join", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Real-IP", ip)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for range maxBadJoins {
		join("x", "zgaduję", "203.0.113.7")
	}
	if join("x", g.Key(), "203.0.113.7") != http.StatusForbidden {
		t.Fatal("the guesser is turned away")
	}
	if join("b", g.Key(), "203.0.113.8") != http.StatusNoContent {
		t.Fatal("another phone behind the same proxy still gets in")
	}
}

func TestKnownHost(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://Duet.Example.duckdns.org/")
	for host, want := range map[string]bool{
		"192.168.1.10:8080": true, "[::1]:8080": true, "localhost:8080": true, "raspberrypi": true, "duet.local": true,
		"pi.lan:8080": true, "duet.home.arpa": true, "box.internal": true, "pi.home": true, "pi.localdomain:8080": true, "duet.example.duckdns.org": true, "duet.example.duckdns.org.": true,
		"evil.example": false, "evil.example:8080": false, "duet.example.duckdns.org.evil.example": false, "local.evil.example": false, "home.evil.example": false,
	} {
		if knownHost(host) != want {
			t.Errorf("knownHost(%q) = %v", host, !want)
		}
	}
}

// A page on a foreign domain pointed at the game (DNS rebinding) gets nothing, not even the join code.
func TestForeignHost(t *testing.T) {
	srv := httptest.NewServer(Handler(game.New(t.TempDir())))
	defer srv.Close()
	for _, path := range []string{"/screen", "/link", "/events", "/healthz"} {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.Host = "evil.example:8080"
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMisdirectedRequest {
			t.Errorf("%s: status %d", path, resp.StatusCode)
		}
	}
}

// Streams are capped, a body that never arrives frees its connection, and a failed save turns the health check red.
func TestLimitsAndHealth(t *testing.T) {
	defer func(was time.Duration) { bodyTime = was }(bodyTime) // runs last, once the server has stopped
	bodyTime = 100 * time.Millisecond
	dir := t.TempDir()
	g := game.New(dir)
	srv := httptest.NewServer(Handler(g))
	defer srv.Close()

	var open []io.Closer
	defer func() {
		for _, c := range open {
			c.Close()
		}
	}()
	for i := 0; i <= maxStreams; i++ {
		resp, err := http.Get(srv.URL + "/events")
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, resp.Body)
		if want := map[bool]int{true: http.StatusServiceUnavailable, false: http.StatusOK}[i == maxStreams]; resp.StatusCode != want {
			t.Fatalf("stream %d: status %d, want %d", i+1, resp.StatusCode, want)
		}
	}

	stalled, _ := io.Pipe() // sends nothing, ever
	start := time.Now()
	resp, err := http.Post(srv.URL+"/api/act", "application/json", stalled)
	if err != nil || resp.StatusCode != http.StatusBadRequest || time.Since(start) > 5*time.Second {
		t.Fatalf("a stalled body must be cut off: %v %v", err, resp)
	}
	resp.Body.Close()

	if err := os.Mkdir(filepath.Join(dir, "game.json.tmp"), 0o755); err != nil { // the next save fails
		t.Fatal(err)
	}
	g.Subscribe("a")
	if err := g.JoinAs("a", "Natalia", "#ff00aa", "", g.Key(), 0); err != nil {
		t.Fatal(err)
	}
	g.Flush()
	resp, err = http.Get(srv.URL + "/healthz")
	if err != nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("health with a failed save: %v %v", err, resp)
	}
	resp.Body.Close()

	// the body time limit never cuts a stream: the first one still gets the news, long after it
	stop := time.AfterFunc(5*time.Second, func() { open[0].Close() })
	defer stop.Stop()
	sc := bufio.NewScanner(open[0].(io.Reader))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() && !strings.Contains(sc.Text(), "Natalia") {
	}
	if !strings.Contains(sc.Text(), "Natalia") {
		t.Fatalf("the stream missed the update: %v", sc.Err())
	}
}

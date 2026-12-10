// Command duet runs the Duet game server.
//
// Configuration (environment): PORT (default 8080), PUBLIC_URL (optional, the address put
// into the QR code; needed to play under a domain name), DATA_DIR (default /data; where questions
// asked, the saved list and the running game are kept), TZ (the image sets Europe/Warsaw: when an
// evening and a month end).
package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // the scratch image has no zone files: without these TZ is ignored and the clock runs in UTC

	"duet/internal/game"
	"duet/internal/server"
)

func main() { os.Exit(run(os.Args[1:], os.Getenv)) }

// run is the whole program, arguments and environment in, exit code out, so a test can drive it.
func run(args []string, getenv func(string) string) int {
	port := getenv("PORT")
	if port == "" {
		port = "8080"
	}
	// `duet -health` is the container health check: the image has no shell or curl to do it with.
	if len(args) > 0 && args[0] == "-health" {
		client := http.Client{Timeout: 2 * time.Second} // Docker gives the check 3 s
		resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
		if err != nil {
			return 1
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return 1
		}
		return 0
	}
	dataDir := getenv("DATA_DIR") // for running outside the container; the image always uses /data
	if dataDir == "" {
		dataDir = "/data"
	}
	log.Printf("duet: http://0.0.0.0:%s/screen", port)
	// no WriteTimeout: it would cut the long-lived event streams; IdleTimeout: otherwise an idle keep-alive connection is held forever
	g := game.New(dataDir)
	go func() { // docker stop: the last changes are still waiting for their save (see game.Flush)
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM, os.Interrupt)
		<-stop
		g.Flush()
		os.Exit(0)
	}()
	srv := &http.Server{Addr: ":" + port, Handler: server.Handler(g), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	log.Print(srv.ListenAndServe())
	return 1
}

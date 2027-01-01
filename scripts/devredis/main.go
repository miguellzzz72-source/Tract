// Command devredis runs an in-process Redis for the test suite.
//
// The unit tests connect to 127.0.0.1:6379, so without a Redis the root and api
// packages cannot run at all — which is why they looked broken on a machine that
// had simply never started one. miniredis is already a test dependency, so this
// binary is the whole requirement: no install, no Docker.
//
//	go run ./scripts/devredis &
//	go test ./...
//
// It is a development aid, not a production component: miniredis keeps
// everything in memory and drops it on exit.
package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:6379", "address to listen on")
	flag.Parse()

	server := miniredis.NewMiniRedis()
	if err := server.StartAddr(*addr); err != nil {
		log.Fatalf("devredis: cannot listen on %s: %v", *addr, err)
	}
	defer server.Close()

	log.Printf("devredis: listening on %s (in-memory, discarded on exit)", server.Addr())

	// The clock of miniredis stands still, so a key with a lifetime would never go away.
	go func() {
		for range time.Tick(time.Second) {
			server.FastForward(time.Second)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Print("devredis: shutting down")
}

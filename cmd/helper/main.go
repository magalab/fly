package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/magalab/fly/internal/helper"
)

func main() {
	sockFlag := flag.String("socket", helper.DefaultSocketPath, "Unix domain socket path (macOS/Linux)")
	addrFlag := flag.String("addr", helper.DefaultWindowsAddr, "Loopback TCP address (Windows)")
	flag.Parse()

	var (
		ln  net.Listener
		err error
	)
	if runtime.GOOS == "windows" {
		ln, err = net.Listen("tcp", *addrFlag)
		if err != nil {
			log.Fatalf("listen %s: %v", *addrFlag, err)
		}
		log.Printf("fly-helper listening on tcp://%s", *addrFlag)
	} else {
		_ = os.Remove(*sockFlag)
		ln, err = net.Listen("unix", *sockFlag)
		if err != nil {
			log.Fatalf("listen unix %s: %v", *sockFlag, err)
		}
		// Allow unprivileged desktop UI user to connect to the local helper socket.
		_ = os.Chmod(*sockFlag, 0o666)
		defer os.Remove(*sockFlag)
		log.Printf("fly-helper listening on unix://%s", *sockFlag)
	}

	srv := helper.NewServer(nil)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		log.Println("fly-helper shutting down...")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	if err := srv.Serve(ln); err != nil {
		log.Printf("fly-helper exited: %v", err)
	}
}

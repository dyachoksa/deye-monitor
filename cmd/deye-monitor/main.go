package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sdyachok.dev/deye-monitor/internal/cli"
)

func main() {
	signal.Ignore(syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	result := make(chan int, 1)
	go func() { result <- cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr) }()
	select {
	case code := <-result:
		stop()
		os.Exit(code)
	case <-ctx.Done():
		stop()
	}
	// Cancellation closes the bus independently of output. An inherited
	// blocking pipe may not support write deadlines. Give normal cleanup a
	// chance, but don't let an unread pipe keep the process alive forever.
	select {
	case code := <-result:
		os.Exit(code)
	case <-time.After(time.Second):
		if len(os.Args) < 2 || os.Args[1] != "watch" {
			os.Exit(1)
		}
	}
}

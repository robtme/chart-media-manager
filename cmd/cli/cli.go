package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/robtme/chart-media-manager/internal/cli"
)

// version is overridden at build time via -ldflags "-X main.version=<tag>".
var version = "vDEV"

func main() {
	// An interrupt cancels the command's context, so it stops at its next check and deferred cleanup runs.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// The first signal cancels the context; stopping here restores default handling so a second one kills.
	context.AfterFunc(ctx, stop)

	// Cobra prints the error itself; the exit code is what scripts and health checks read.
	err := cli.New(version).ExecuteContext(ctx)

	stop()

	if err != nil {
		os.Exit(1)
	}
}

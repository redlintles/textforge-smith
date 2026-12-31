// Command txfs downloads, publishes and runs TextForge pipelines.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/redlintles/textforge-smith/cmd"
	"github.com/redlintles/textforge-smith/internal/txf"
)

func main() {
	os.Exit(run())
}

// run is separate from main because os.Exit does not run deferred calls.
func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	err := cmd.NewRootCmd().ExecuteContext(ctx)
	if err == nil {
		return 0
	}

	// txf has already explained its error: only pass its exit status on.
	var exit *txf.ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}

	fmt.Fprintln(os.Stderr, "error:", err)
	return 1
}

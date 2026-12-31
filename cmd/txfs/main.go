// O comando txfs baixa, publica e executa pipelines do TextForge.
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

// run existe separada de main porque os.Exit não executa os defers.
func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	err := cmd.NewRootCmd().ExecuteContext(ctx)
	if err == nil {
		return 0
	}

	// O txf já explicou o próprio erro: só repassamos o código de saída.
	var exit *txf.ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}

	fmt.Fprintln(os.Stderr, "erro:", err)
	return 1
}

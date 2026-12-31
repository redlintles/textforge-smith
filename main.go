package main

import (
	"os"

	"github.com/redlintles/textforge-smith/cmd"
)

func main() {
	cmd.InitCmd()
	if err := cmd.RootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

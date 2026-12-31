package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var uploadUrl string

var uploadCmd = &cobra.Command{
	Use:   "upload",
	Short: "Mostra informações sobre um pipeline",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("Pipeline: ", uploadUrl)
		return nil
	},
}

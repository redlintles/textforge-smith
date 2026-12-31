package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var downloadUrl string

var downloadCmd = &cobra.Command{
	Use:   "download",
	Short: "Mostra informações sobre um pipeline",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("Pipeline: ", downloadUrl)
		return nil
	},
}

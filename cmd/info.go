package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/redlintles/textforge-smith/internal/data"
	"github.com/redlintles/textforge-smith/internal/github"
	"github.com/spf13/cobra"
)

var pipeline string

var infoCmd = &cobra.Command{
	Use:   "info",
	Short: "Mostra informações sobre um pipeline",
	RunE: func(cmd *cobra.Command, args []string) error {

		ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)

		defer cancel()

		var result data.PipelineInfo

		result, err := github.GetPipelineInfo(ctx, pipeline, os.Getenv("GITHUB_TOKEN"))

		fmt.Printf("Getting info about %s pipeline: \n ", pipeline)
		fmt.Printf("\t Name: %s\n", result.Name)
		fmt.Printf("\t Author: %s\n", result.Author)
		fmt.Printf("\t Description: %s\n", result.Description)
		fmt.Printf("\t Min Version: %s\n", result.MinVersion)
		fmt.Printf("\t Version: %s\n", result.Version)

		if err != nil {

			fmt.Println(err)
		}
		return nil
	},
}

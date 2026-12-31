package cmd

import (
	"github.com/spf13/cobra"
)

var RootCmd = &cobra.Command{
	Use:     "txfs",
	Short:   "Manages Textforge pipelines",
	Version: "0.1.0",
}

func InitCmd() {
	infoCmd.Flags().StringVarP(&pipeline, "pipeline", "p", "", "pipeline_name")
	infoCmd.MarkFlagRequired("pipeline")
	downloadCmd.Flags().StringVarP(&downloadUrl, "download", "d", "", "pipeline_name")
	downloadCmd.MarkFlagRequired("download")
	uploadCmd.Flags().StringVarP(&uploadUrl, "upload", "u", "", "pipeline_name")
	uploadCmd.MarkFlagRequired("upload")
	RootCmd.AddCommand(infoCmd)
	RootCmd.AddCommand(downloadCmd)
	RootCmd.AddCommand(uploadCmd)
}

package github

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/redlintles/textforge-smith/internal/requests"
)

func makeSrcFiles() (*os.File, error) {
	info, stat_err := os.Stat("./pipelines")

	if stat_err != nil {
		return &os.File{}, stat_err
	}

	if !info.IsDir() {
		os.Mkdir("./pipelines", os.ModeDir)
	}

	var file *os.File

	file, err := os.Create("smith.json")

	if err != nil {
		return &os.File{}, err
	}

	return file, nil
}

func DownloadPipeline(ctx context.Context, pipelineName string, token string) error {

	makeSrcFiles()



	return nil

}

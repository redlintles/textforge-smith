package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/redlintles/textforge-smith/internal/data"
	"github.com/redlintles/textforge-smith/internal/requests"
)

func ListDir(pipelineName string, ctx context.Context) ([]data.Entry, error) {
	var url string

	url = fmt.Sprintf("https://api.github.com/repos/redlintles/textforge-smith-index/contents/pipelines/%s", pipelineName)

	client := requests.GetHttpClient()

	resp, _ := requests.DoHttpGetRequest(url, ctx, client)

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%s pipeline not found in index", pipelineName)
	} else if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Searching %s: status %d", pipelineName, resp.StatusCode)
	}

	var entries []data.Entry

	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, err
	}

	return entries, nil
}

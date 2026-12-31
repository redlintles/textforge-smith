package github

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/redlintles/textforge-smith/internal/data"
)

func GetPipelineInfo(ctx context.Context, pplName string, token string) (data.PipelineInfo, error) {

	url := fmt.Sprintf("https://api.github.com/repos/redlintles/textforge-smith-index/contents/pipelines/%s/meta.toml", pplName)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		return data.PipelineInfo{}, err
	}

	req.Header.Set("Accept", "application/vnd.github.raw+json")

	req.Header.Set("X-Github-Api-Version", "2022-11-28")

	if token != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	}

	client := http.Client{Timeout: 10 * time.Second}

	resp, err := client.Do(req)

	if err != nil {
		return data.PipelineInfo{}, fmt.Errorf("Searching %s: %w", pplName, err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return data.PipelineInfo{}, fmt.Errorf("Searching %s: status %d", pplName, resp.StatusCode)
	}

	var info data.PipelineInfo

	if _, err := toml.NewDecoder(resp.Body).Decode(&info); err != nil {
		return data.PipelineInfo{}, fmt.Errorf("Decoding meta.toml of pipeline %s: %w", pplName, err)
	}

	return info, nil

}

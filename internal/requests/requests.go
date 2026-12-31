package requests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"
)

func GetHttpClient() http.Client {
	client := http.Client{Timeout: 10 * time.Second}

	return client

}

func DoHttpGetRequest(url string, ctx context.Context, client http.Client) (*http.Response, error) {

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		return &http.Response{}, err
	}

	req.Header.Set("Accept", "application/vnd.github.raw+json")
	req.Header.Set("X-Github-Api-Version", "2022-11-28")

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", os.Getenv("GITHUB_TOKEN")))

	resp, err := client.Do(req)

	if err != nil {
		return &http.Response{}, err
	}

	defer resp.Body.Close()

	return resp, nil

}

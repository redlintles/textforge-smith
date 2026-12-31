package data

type PipelineInfo struct {
	Name        string `toml:"name"`
	Version     string `toml:"version"`
	Author      string `toml:"author"`
	Description string `toml:"description"`
	MinVersion  string `toml:"min_version"`
}

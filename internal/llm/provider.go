package llm

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type API string

const (
	APIAnthropic API = "anthropic-messages"
	APIOpenAI    API = "openai-completions"
)

const (
	DefaultContextWindow   = 128000
	DefaultMaxOutputTokens = 8192
)

const modelsFileName = ".golite-models.json"

// Model 是目录里的一个可选项。ID 使用 provider/model，避免不同厂商撞名。
type Model struct {
	ID              string
	Name            string
	API             API
	BaseURL         string
	EnvKey          string
	ContextWindow   int
	MaxOutputTokens int
}

func builtinModels() []Model {
	return []Model{
		{
			ID:              "zai-coding-cn/glm-5.3-flash",
			Name:            "glm-5.3-flash",
			API:             APIOpenAI,
			BaseURL:         "https://open.bigmodel.cn/api/paas/v4/",
			EnvKey:          "ZAI_CODING_CN_API_KEY",
			ContextWindow:   DefaultContextWindow,
			MaxOutputTokens: DefaultMaxOutputTokens,
		},
		{
			ID:              "zai-coding-cn/glm-5.4",
			Name:            "glm-5.4",
			API:             APIAnthropic,
			BaseURL:         "https://open.bigmodel.cn/api/anthropic",
			EnvKey:          "ZAI_CODING_CN_API_KEY",
			ContextWindow:   DefaultContextWindow,
			MaxOutputTokens: DefaultMaxOutputTokens,
		},
	}
}

type modelConfig struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	API             API    `json:"api"`
	BaseURL         string `json:"base_url"`
	EnvKey          string `json:"env_key"`
	ContextWindow   int    `json:"context_window,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens,omitempty"`
}

// Models 返回内置模型与配置文件合并后的目录。
// 配置文件缺失时只用内置模型；相同 ID 由配置文件覆盖。
func Models() ([]Model, error) {
	out := builtinModels()
	path := os.Getenv("MODELS_FILE")
	if path == "" {
		path = modelsFileName
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && os.Getenv("MODELS_FILE") == "" {
			return out, nil
		}
		return nil, fmt.Errorf("read models file: %w", err)
	}

	var configs []modelConfig
	if err := json.Unmarshal(data, &configs); err != nil {
		return nil, fmt.Errorf("parse models file %s: %w", path, err)
	}

	seen := map[string]bool{}
	for i, c := range configs {
		m, err := c.model()
		if err != nil {
			return nil, fmt.Errorf("models file %s: item %d: %w", path, i, err)
		}
		if seen[m.ID] {
			return nil, fmt.Errorf("models file %s: duplicate id %q", path, m.ID)
		}
		seen[m.ID] = true
		replaced := false
		for j := range out {
			if out[j].ID == m.ID {
				out[j] = m
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, m)
		}
	}
	return out, nil
}

func (c modelConfig) model() (Model, error) {
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Name) == "" ||
		strings.TrimSpace(c.BaseURL) == "" || strings.TrimSpace(c.EnvKey) == "" {
		return Model{}, fmt.Errorf("id, name, base_url, and env_key are required")
	}
	if c.API != APIAnthropic && c.API != APIOpenAI {
		return Model{}, fmt.Errorf("api must be %q or %q", APIAnthropic, APIOpenAI)
	}

	contextWindow := c.ContextWindow
	if contextWindow <= 0 {
		contextWindow = DefaultContextWindow
	}
	maxOutputTokens := c.MaxOutputTokens
	if maxOutputTokens <= 0 {
		maxOutputTokens = DefaultMaxOutputTokens
	}
	if maxOutputTokens >= contextWindow {
		return Model{}, fmt.Errorf("max_output_tokens must be smaller than context_window")
	}

	return Model{
		ID:              c.ID,
		Name:            c.Name,
		API:             c.API,
		BaseURL:         c.BaseURL,
		EnvKey:          c.EnvKey,
		ContextWindow:   contextWindow,
		MaxOutputTokens: maxOutputTokens,
	}, nil
}

func LookupModel(id string) (Model, bool) {
	all, err := Models()
	if err != nil {
		return Model{}, false
	}
	for _, m := range all {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

func DefaultModel() (Model, error) {
	all, err := Models()
	if err != nil {
		return Model{}, err
	}
	id := os.Getenv("MODEL")
	if id == "" {
		id = "zai-coding-cn/glm-5.3-flash"
	}
	for _, m := range all {
		if m.ID == id {
			if os.Getenv(m.EnvKey) == "" {
				return Model{}, fmt.Errorf("set %s for model %s", m.EnvKey, m.ID)
			}
			return m, nil
		}
	}
	return Model{}, fmt.Errorf("unknown model %q", id)
}

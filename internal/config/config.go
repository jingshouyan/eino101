package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server          ServerConfig          `yaml:"server"`
	DeepSeek        DeepSeekConfig        `yaml:"deepseek"`
	OpenAIEmbedding OpenAIEmbeddingConfig `yaml:"openai_embedding"`
	Elasticsearch   ElasticsearchConfig   `yaml:"elasticsearch"`
	Indexer         IndexerConfig         `yaml:"indexer"`
	Retriever       RetrieverConfig       `yaml:"retriever"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
}

type DeepSeekConfig struct {
	APIKey      string  `yaml:"api_key"`
	Model       string  `yaml:"model"`
	Temperature float32 `yaml:"temperature"`
	MaxTokens   int     `yaml:"max_tokens"`
}

type OpenAIEmbeddingConfig struct {
	APIKey     string `yaml:"api_key"`
	Model      string `yaml:"model"`
	Dimensions int    `yaml:"dimensions"`
}

type ElasticsearchConfig struct {
	Addresses []string `yaml:"addresses"`
	Username  string   `yaml:"username"`
	Password  string   `yaml:"password"`
}

type IndexerConfig struct {
	Index     string `yaml:"index"`
	BatchSize int    `yaml:"batch_size"`
}

type RetrieverConfig struct {
	Index           string  `yaml:"index"`
	TopK            int     `yaml:"top_k"`
	ScoreThreshold  float64 `yaml:"score_threshold"`
	Similarity      string  `yaml:"similarity"`
	VectorFieldName string  `yaml:"vector_field"`
}

// Load reads config.yaml and expands ${VAR} environment variables.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Expand environment variables
	expanded := os.ExpandEnv(string(raw))

	cfg := &Config{}
	if err := yaml.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, err
	}

	// Defaults
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Indexer.BatchSize == 0 {
		cfg.Indexer.BatchSize = 10
	}
	if cfg.Retriever.TopK == 0 {
		cfg.Retriever.TopK = 5
	}
	if cfg.Retriever.ScoreThreshold == 0 {
		cfg.Retriever.ScoreThreshold = 0.5
	}
	if cfg.Retriever.Similarity == "" {
		cfg.Retriever.Similarity = "cosineSimilarity"
	}
	if cfg.Retriever.VectorFieldName == "" {
		cfg.Retriever.VectorFieldName = "vector"
	}

	return cfg, nil
}

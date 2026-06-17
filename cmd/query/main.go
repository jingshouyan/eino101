package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/cloudwego/eino-ext/components/embedding/openai"
	"github.com/cloudwego/eino-ext/components/model/deepseek"
	es_retriever "github.com/cloudwego/eino-ext/components/retriever/es8"
	"github.com/elastic/go-elasticsearch/v8"

	"github.com/jingshouyan/eino101/internal/config"
	"github.com/jingshouyan/eino101/internal/pipeline"
)

func main() {
	var (
		configPath = flag.String("config", "config.yaml", "config file path")
		tenantID   = flag.String("tenant", "", "tenant ID for multi-tenant isolation")
		query      = flag.String("query", "", "query string (omit for interactive mode)")
	)
	flag.Parse()

	ctx := context.Background()

	// Load config
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// --- Initialize Embedding (OpenAI, for retrieval) ---
	embedder, err := openai.NewEmbedder(ctx, &openai.EmbeddingConfig{
		APIKey:     cfg.OpenAIEmbedding.APIKey,
		Model:      cfg.OpenAIEmbedding.Model,
		Dimensions: &cfg.OpenAIEmbedding.Dimensions,
	})
	if err != nil {
		log.Fatalf("init embedder: %v", err)
	}

	// --- Initialize ES Client ---
	esClient, err := elasticsearch.NewClient(elasticsearch.Config{
		Addresses: cfg.Elasticsearch.Addresses,
		Username:  cfg.Elasticsearch.Username,
		Password:  cfg.Elasticsearch.Password,
	})
	if err != nil {
		log.Fatalf("init ES client: %v", err)
	}

	// --- Initialize ES Retriever ---
	retrieverCfg := pipeline.BuildRetrieverConfig(&cfg.Retriever, embedder)
	retrieverCfg.Client = esClient

	ret, err := es_retriever.NewRetriever(ctx, &retrieverCfg)
	if err != nil {
		log.Fatalf("init retriever: %v", err)
	}

	// --- Initialize DeepSeek ChatModel ---
	llm, err := deepseek.NewChatModel(ctx, &deepseek.ChatModelConfig{
		APIKey:      cfg.DeepSeek.APIKey,
		Model:       cfg.DeepSeek.Model,
		Temperature: cfg.DeepSeek.Temperature,
		MaxTokens:   cfg.DeepSeek.MaxTokens,
	})
	if err != nil {
		log.Fatalf("init deepseek: %v", err)
	}

	rag := &pipeline.RAGPipeline{
		Retriever: ret,
		LLM:       llm,
	}

	// --- Interactive or one-shot query ---
	if *query != "" {
		resp, err := ask(ctx, rag, retrieverCfg, *query, *tenantID)
		if err != nil {
			log.Fatalf("query: %v", err)
		}
		fmt.Println(resp)
		return
	}

	// Interactive mode
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Println("🔍 Eino 知识库问答 (输入 /quit 退出)")
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━")
	for {
		fmt.Print("\n❓ 问题: ")
		if !scanner.Scan() {
			break
		}
		q := strings.TrimSpace(scanner.Text())
		if q == "" {
			continue
		}
		if q == "/quit" {
			break
		}

		resp, err := ask(ctx, rag, retrieverCfg, q, *tenantID)
		if err != nil {
			fmt.Printf("❌ 错误: %v\n", err)
			continue
		}
		fmt.Printf("\n🤖 回答:\n%s\n", resp)
	}
}

func ask(ctx context.Context, rag *pipeline.RAGPipeline, retrieverCfg es_retriever.RetrieverConfig, query string, tenantID string) (string, error) {
	req := &pipeline.RAGRequest{
		Query:    query,
		TenantID: tenantID,
	}

	// For MVP: use Retrieve directly without full Graph
	docs, err := pipeline.RetrieveDocs(ctx, rag, retrieverCfg, req)
	if err != nil {
		return "", err
	}

	messages := pipeline.BuildPrompt(req, docs)

	result, err := rag.LLM.Generate(ctx, messages)
	if err != nil {
		return "", fmt.Errorf("generate: %w", err)
	}

	return result.Content, nil
}

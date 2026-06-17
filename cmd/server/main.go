package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/cloudwego/eino-ext/components/embedding/openai"
	"github.com/cloudwego/eino-ext/components/model/deepseek"
	es_retriever "github.com/cloudwego/eino-ext/components/retriever/es8"
	"github.com/elastic/go-elasticsearch/v8"

	"github.com/jingshouyan/eino101/internal/config"
	"github.com/jingshouyan/eino101/internal/pipeline"
)

func main() {
	configPath := flag.String("config", "config.yaml", "config file path")
	flag.Parse()

	ctx := context.Background()
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// --- Embedding ---
	embedder, err := openai.NewEmbedder(ctx, &openai.EmbeddingConfig{
		APIKey:     cfg.OpenAIEmbedding.APIKey,
		Model:      cfg.OpenAIEmbedding.Model,
		Dimensions: &cfg.OpenAIEmbedding.Dimensions,
	})
	if err != nil {
		log.Fatalf("init embedder: %v", err)
	}

	// --- ES Client ---
	esClient, err := elasticsearch.NewClient(elasticsearch.Config{
		Addresses: cfg.Elasticsearch.Addresses,
		Username:  cfg.Elasticsearch.Username,
		Password:  cfg.Elasticsearch.Password,
	})
	if err != nil {
		log.Fatalf("init ES client: %v", err)
	}

	// --- Retriever ---
	retrieverCfg := pipeline.BuildRetrieverConfig(&cfg.Retriever, embedder)
	retrieverCfg.Client = esClient

	ret, err := es_retriever.NewRetriever(ctx, &retrieverCfg)
	if err != nil {
		log.Fatalf("init retriever: %v", err)
	}

	// --- DeepSeek LLM ---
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

	// --- HTTP Handler ---
	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// Query endpoint
	mux.HandleFunc("POST /api/query", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query    string `json:"query"`
			TenantID string `json:"tenant_id,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
			return
		}
		if req.Query == "" {
			http.Error(w, `{"error":"query is required"}`, http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		ragReq := &pipeline.RAGRequest{
			Query:    req.Query,
			TenantID: req.TenantID,
		}

		docs, err := pipeline.RetrieveDocs(ctx, rag, retrieverCfg, ragReq)
		if err != nil {
			log.Printf("retrieve error: %v", err)
			http.Error(w, fmt.Sprintf(`{"error":"retrieval failed: %%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}

		messages := pipeline.BuildPrompt(ragReq, docs)

		result, err := rag.LLM.Generate(ctx, messages)
		if err != nil {
			log.Printf("generate error: %v", err)
			http.Error(w, fmt.Sprintf(`{"error":"generation failed: %%s"}`, err.Error()), http.StatusInternalServerError)
			return
		}

		resp := map[string]any{
			"answer":   result.Content,
			"sources":  len(docs),
		}
		if result.ResponseMeta != nil && result.ResponseMeta.Usage != nil {
			resp["usage"] = result.ResponseMeta.Usage
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("🚀 Eino 知识库服务启动于 %s", addr)
	log.Printf("    POST /api/query  —  RAG 问答")
	log.Printf("    GET  /health     —  健康检查")

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

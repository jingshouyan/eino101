package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/cloudwego/eino-ext/components/embedding/openai"
	es_indexer "github.com/cloudwego/eino-ext/components/indexer/es8"
	"github.com/elastic/go-elasticsearch/v8"

	"github.com/jingshouyan/eino101/internal/config"
	"github.com/jingshouyan/eino101/internal/loader"
	"github.com/jingshouyan/eino101/internal/pipeline"
	"github.com/jingshouyan/eino101/internal/tenant"
)

func main() {
	var (
		configPath = flag.String("config", "config.yaml", "config file path")
		docDir     = flag.String("dir", "./docs", "directory containing documents to ingest")
		tenantID   = flag.String("tenant", "", "tenant ID for multi-tenant isolation")
	)
	flag.Parse()

	ctx := context.Background()

	// Load config
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// Set tenant
	if *tenantID != "" {
		ctx = tenant.WithTenant(ctx, *tenantID)
	}

	// --- Initialize Embedding (OpenAI) ---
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

	// --- Initialize ES Indexer ---
	idx, err := es_indexer.NewIndexer(ctx, &es_indexer.IndexerConfig{
		Client:           esClient,
		Index:            cfg.Indexer.Index,
		BatchSize:        cfg.Indexer.BatchSize,
		DocumentToFields: pipeline.DocumentToFields,
		Embedding:        embedder,
	})
	if err != nil {
		log.Fatalf("init indexer: %v", err)
	}

	ingestPipeline := &pipeline.IngestPipeline{
		Embedder: embedder,
		Indexer:  idx,
	}

	// --- Load documents ---
	absDir, err := filepath.Abs(*docDir)
	if err != nil {
		log.Fatalf("resolve doc dir: %v", err)
	}
	log.Printf("loading documents from: %s", absDir)

	docs, err := loader.LoadLocalFiles(ctx, absDir)
	if err != nil {
		log.Fatalf("load files: %v", err)
	}

	if len(docs) == 0 {
		log.Println("no documents found to ingest")
		return
	}

	// Attach tenant_id to each document
	for _, doc := range docs {
		if doc.MetaData == nil {
			doc.MetaData = make(map[string]any)
		}
		if *tenantID != "" {
			doc.MetaData["tenant_id"] = *tenantID
		}
	}

	// --- Store to ES ---
	ids, err := ingestPipeline.StoreDocs(ctx, docs)
	if err != nil {
		log.Fatalf("store docs: %v", err)
	}

	log.Printf("✅ ingested %d documents", len(ids))
	for _, id := range ids {
		log.Printf("  └─ id: %s", id)
	}
}

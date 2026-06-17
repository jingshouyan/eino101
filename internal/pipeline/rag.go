package pipeline

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/components/embedding"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"

	es_retriever "github.com/cloudwego/eino-ext/components/retriever/es8"
	"github.com/cloudwego/eino-ext/components/retriever/es8/search_mode"

	"github.com/jingshouyan/eino101/internal/config"
	"github.com/jingshouyan/eino101/internal/tenant"
)

// NewRAGGraph creates a compose.Graph for the RAG pipeline:
// Query → Retriever → (Query + Context) → ChatModel → Answer
//
// Graph inputs:  RAGRequest
// Graph outputs: *schema.Message
func NewRAGGraph(p *RAGPipeline, retrieverCfg es_retriever.RetrieverConfig) (*compose.Graph[*RAGRequest, *schema.Message], error) {
	g := compose.NewGraph[*RAGRequest, *schema.Message]()

	// Node 1: Retrieve relevant documents
	_ = g.AddRetrieverNode("retriever", p.Retriever, func(ctx context.Context, input *RAGRequest) (string, error) {
		return input.Query, nil
	})

	// Node 2: Build prompt with context, then call ChatModel
	_ = g.AddChatModelNode("chat", p.LLM, func(ctx context.Context, input *RAGRequest) ([]*schema.Message, error) {
		// Retrieve docs first
		docs, err := RetrieveDocs(ctx, p, retrieverCfg, input)
		if err != nil {
			return nil, err
		}

		messages := BuildPrompt(input, docs)
		return messages, nil
	})

	// Wire: start → chat → end
	_ = g.AddEdge(compose.START, "chat")
	_ = g.AddEdge("chat", compose.END)

	return g, nil
}

// RetrieveDocs runs the ES retriever, applying tenant filter if set.
func RetrieveDocs(ctx context.Context, p *RAGPipeline, cfg es_retriever.RetrieverConfig, input *RAGRequest) ([]*schema.Document, error) {
	opts := make([]retriever.Option, 0)

	// Multi-tenant filter
	if input.TenantID != "" {
		filters := tenant.ESFilter(input.TenantID)
		if len(filters) > 0 {
			opts = append(opts, es_retriever.WithFilters(filters))
			log.Printf("[rag] tenant filter applied: %s", input.TenantID)
		}
	}

	docs, err := p.Retriever.Retrieve(ctx, input.Query, opts...)
	if err != nil {
		return nil, fmt.Errorf("retrieve: %w", err)
	}

	log.Printf("[rag] retrieved %d documents", len(docs))
	return docs, nil
}

// BuildPrompt constructs the chat messages for the LLM.
func BuildPrompt(input *RAGRequest, docs []*schema.Document) []*schema.Message {
	// Build context string from retrieved documents
	var contextBuilder strings.Builder
	for i, doc := range docs {
		contextBuilder.WriteString(fmt.Sprintf("=== 文档 %d ===\n%s\n\n", i+1, doc.Content))
	}

	systemPrompt := fmt.Sprintf(`你是一个企业知识库助手。请基于以下参考文档回答问题。
如果你不确定答案，请直接说明"找不到相关信息"。

参考文档：
%s`, contextBuilder.String())

	msg := []*schema.Message{
		{
			Role:    schema.System,
			Content: systemPrompt,
		},
	}

	// Append conversation history
	msg = append(msg, input.History...)

	// Append current query
	msg = append(msg, &schema.Message{
		Role:    schema.User,
		Content: input.Query,
	})

	return msg
}

// BuildRetrieverConfig creates the es8 RetrieverConfig from application config.
func BuildRetrieverConfig(cfg *config.RetrieverConfig, emb embedding.Embedder) es_retriever.RetrieverConfig {
	return es_retriever.RetrieverConfig{
		Index:           cfg.Index,
		TopK:            cfg.TopK,
		ScoreThreshold:  &cfg.ScoreThreshold,
		Embedding:       emb,
		SearchMode: search_mode.SearchModeDenseVectorSimilarity(
			search_mode.DenseVectorSimilarityType(cfg.Similarity),
			cfg.VectorFieldName,
		),
	}
}

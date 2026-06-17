package pipeline

import (
	"github.com/cloudwego/eino/components/embedding"
	"github.com/cloudwego/eino/components/indexer"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
)

// IngestPipeline holds the components for the ingestion pipeline.
type IngestPipeline struct {
	Embedder embedding.Embedder
	Indexer  indexer.Indexer
}

// RAGPipeline holds the components for the RAG query pipeline.
type RAGPipeline struct {
	Retriever retriever.Retriever
	LLM       model.ChatModel
}

// RAGRequest is the input to the RAG pipeline.
type RAGRequest struct {
	Query    string
	TenantID string // empty for cross-tenant
	History  []*schema.Message
}

// RAGResponse is the output of the RAG pipeline.
type RAGResponse struct {
	Answer      string
	Documents   []*schema.Document
	TokenUsage  *schema.TokenUsage
}

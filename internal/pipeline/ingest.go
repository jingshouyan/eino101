package pipeline

import (
	"context"
	"fmt"
	"log"

	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	es_indexer "github.com/cloudwego/eino-ext/components/indexer/es8"
)

// DocumentToFields maps an Eino Document to ES fields for the indexer.
// This function is used by the ES8 indexer's DocumentToFields config.
func DocumentToFields(ctx context.Context, doc *schema.Document) (map[string]es_indexer.FieldValue, error) {
	// tenant_id from MetaData, empty string if not set
	tenantID := ""
	if v, ok := doc.MetaData["tenant_id"]; ok {
		tenantID = fmt.Sprint(v)
	}

	fields := map[string]es_indexer.FieldValue{
		"content": {
			Value:    doc.Content,
			EmbedKey: "vector",
		},
		"tenant_id": {
			Value: tenantID,
		},
	}

	// Forward all MetaData fields (except content which is the main field)
	for k, v := range doc.MetaData {
		if k == "tenant_id" {
			continue // already set
		}
		fields[k] = es_indexer.FieldValue{Value: v}
	}

	return fields, nil
}

// StoreDocs writes documents into ES via the indexer.
func (p *IngestPipeline) StoreDocs(ctx context.Context, docs []*schema.Document) ([]string, error) {
	log.Printf("[ingest] storing %d documents...", len(docs))
	ids, err := p.Indexer.Store(ctx, docs)
	if err != nil {
		return nil, fmt.Errorf("indexer store: %w", err)
	}
	log.Printf("[ingest] stored %d documents successfully", len(ids))
	return ids, nil
}

// NewIngestGraph creates a compose.Graph for ingestion:
// Document → [Splitter] → Embedding → ES Indexer
// This enables streaming ingestion pipelines in the future.
func NewIngestGraph(embedder es_indexer.Embedding) (*compose.Graph[string, []string], error) {
	g := compose.NewGraph[string, []string]()

	// For MVP: simple pass-through.
	// In Phase 2, add Splitter/Transformer nodes here.
	_ = embedder

	return g, nil
}

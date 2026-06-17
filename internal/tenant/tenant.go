package tenant

import (
	"context"
	"encoding/json"

	"github.com/elastic/go-elasticsearch/v8/typedapi/types"
)

// ContextKey is the key used to store tenant_id in context.
type ContextKey struct{}

// WithTenant stores tenant_id into context.
func WithTenant(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, ContextKey{}, tenantID)
}

// FromContext extracts tenant_id from context.
// Returns empty string if not set.
func FromContext(ctx context.Context) string {
	v, _ := ctx.Value(ContextKey{}).(string)
	return v
}

// ESFilter creates an ES term filter for the given tenant_id.
// Used with es8.WithFilters to scope retrieval by tenant.
func ESFilter(tenantID string) []types.Query {
	if tenantID == "" {
		return nil
	}
	return []types.Query{
		{
			Term: map[string]types.TermQuery{
				"tenant_id": {
					Value: json.RawMessage(`"` + tenantID + `"`),
				},
			},
		},
	}
}

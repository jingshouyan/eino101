package loader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudwego/eino/schema"
)

// LoadLocalFiles loads documents from a local directory.
// Supports: .md, .txt, .go, .py, .java, .ts, .js, .yaml, .yml, .json, .csv
// For PDF/Word/Excel, use eino-ext's Document Loader File or a dedicated parser.
func LoadLocalFiles(ctx context.Context, dir string) ([]*schema.Document, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read dir %s: %w", dir, err)
	}

	var docs []*schema.Document
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if !supportedExt(ext) {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}

		doc := &schema.Document{
			ID:      entry.Name(),
			Content: string(content),
			MetaData: map[string]any{
				"filename":   entry.Name(),
				"extension":  ext,
				"source_dir": dir,
			},
		}
		docs = append(docs, doc)
	}

	return docs, nil
}

func supportedExt(ext string) bool {
	switch ext {
	case ".md", ".txt", ".go", ".py", ".java", ".ts", ".js",
		".yaml", ".yml", ".json", ".csv", ".xml", ".html", ".sql":
		return true
	}
	return false
}

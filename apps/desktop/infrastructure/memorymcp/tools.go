package memorymcp

func tools() []tool {
	query := map[string]any{"type": "object", "properties": map[string]any{
		"query":      map[string]any{"type": "string"},
		"app_id":     map[string]any{"type": "string"},
		"host":       map[string]any{"type": "string"},
		"repository": map[string]any{"type": "string"},
	}, "required": []string{"query"}}
	recall := map[string]any{"type": "object", "properties": map[string]any{
		"query":      map[string]any{"type": "string"},
		"app_id":     map[string]any{"type": "string"},
		"host":       map[string]any{"type": "string"},
		"repository": map[string]any{"type": "string"},
		"target":     map[string]any{"type": "string"},
	}, "required": []string{"query"}}
	return []tool{
		{Name: "search_evidence", Description: "search_evidence", InputSchema: query},
		{Name: "recall", Description: "recall", InputSchema: recall},
	}
}

type tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema any    `json:"inputSchema"`
}

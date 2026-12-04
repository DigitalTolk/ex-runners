package mcp

import (
	"encoding/json"
	"errors"
	"strings"
)

// arrayArg reads a posting tool's optional array argument (blocks, cards):
// a JSON array, or the same array sent as a string (models often quote
// nested JSON). nil when there is none; ex checks the contents itself.
func arrayArg(args map[string]any, key string) ([]any, error) {
	bad := errors.New(key + " must be a JSON array of objects")
	switch v := args[key].(type) {
	case nil:
		return nil, nil
	case []any:
		if len(v) == 0 {
			return nil, nil
		}
		return v, nil
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, nil
		}
		var out []any
		if err := json.Unmarshal([]byte(v), &out); err != nil {
			return nil, bad
		}
		if len(out) == 0 {
			return nil, nil
		}
		return out, nil
	default:
		return nil, bad
	}
}

// layoutArg reads a post's optional blocks and cards (a rich webhook's
// blocks and attachments). nil when there are neither.
func layoutArg(args map[string]any) (map[string]any, error) {
	layout := map[string]any{}
	for _, key := range []string{"blocks", "cards"} {
		v, err := arrayArg(args, key)
		if err != nil {
			return nil, err
		}
		if v != nil {
			layout[key] = v
		}
	}
	if len(layout) == 0 {
		return nil, nil
	}
	return layout, nil
}

// withLayout adds a post's blocks and cards to its payload.
func withLayout(payload map[string]any, layout map[string]any) map[string]any {
	for k, v := range layout {
		payload[k] = v
	}
	return payload
}

package mcp

import (
	"encoding/json"
	"errors"
	"strings"
)

// blocksArg reads a posting tool's optional blocks: a JSON array, or the
// same array sent as a string (models often quote nested JSON). nil when
// there are none; ex checks the blocks themselves.
func blocksArg(args map[string]any) ([]any, error) {
	switch v := args["blocks"].(type) {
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
			return nil, errors.New("blocks must be a JSON array of block objects")
		}
		if len(out) == 0 {
			return nil, nil
		}
		return out, nil
	default:
		return nil, errors.New("blocks must be a JSON array of block objects")
	}
}

// withBlocks adds blocks to a post's payload when there are any.
func withBlocks(payload map[string]any, blocks []any) map[string]any {
	if blocks != nil {
		payload["blocks"] = blocks
	}
	return payload
}

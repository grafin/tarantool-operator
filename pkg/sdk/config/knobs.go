package config

import (
	"strings"
)

// SetKnobPath sets a value in a nested map using slash keypaths (go-config notation).
func SetKnobPath(root map[string]any, keypath string, value any) {
	if root == nil || keypath == "" || value == nil {
		return
	}
	parts := strings.Split(keypath, "/")
	cur := root
	for _, p := range parts[:len(parts)-1] {
		if p == "" {
			continue
		}
		next, ok := cur[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
	last := parts[len(parts)-1]
	if last != "" {
		cur[last] = value
	}
}

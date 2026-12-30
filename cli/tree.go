package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// decodeJSON preserves number lexemes.
func decodeJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

func splitPath(path string) []string {
	if path == "/" || path == "" {
		return nil
	}
	return strings.Split(strings.TrimPrefix(path, "/"), "/")
}

func getAt(root any, path string) any {
	current := root
	for _, key := range splitPath(path) {
		object, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current, ok = object[key]
		if !ok {
			return nil
		}
	}
	return current
}

func pruneEmpty(object map[string]any) map[string]any {
	for key, value := range object {
		if child, ok := value.(map[string]any); ok {
			pruned := pruneEmpty(child)
			if len(pruned) == 0 {
				delete(object, key)
			} else {
				object[key] = pruned
			}
		}
	}
	return object
}

func putAt(root any, path string, value any) any {
	segments := splitPath(path)
	if len(segments) == 0 {
		return value
	}
	object, ok := root.(map[string]any)
	if !ok {
		object = map[string]any{}
	}
	current := object
	for _, key := range segments[:len(segments)-1] {
		child, ok := current[key].(map[string]any)
		if !ok {
			child = map[string]any{}
			current[key] = child
		}
		current = child
	}
	last := segments[len(segments)-1]
	if value == nil {
		delete(current, last)
	} else {
		current[last] = value
	}
	return pruneEmpty(object)
}

func patchAt(root any, path string, values map[string]any) (any, error) {
	target := getAt(root, path)
	object, ok := target.(map[string]any)
	if !ok {
		if target == nil {
			object = map[string]any{}
		} else {
			return root, errors.New("patch target is not an object")
		}
	}
	for key, value := range values {
		if strings.Contains(key, "/") {
			return root, errors.New("patch key contains /")
		}
		if value == nil {
			delete(object, key)
		} else {
			object[key] = value
		}
	}
	pruneEmpty(object)
	return putAt(root, path, object), nil
}

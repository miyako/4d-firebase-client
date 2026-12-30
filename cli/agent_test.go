package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestSSEParserHandlesFramesCommentsAndMultilineData(t *testing.T) {
	input := ": ignored\r\n" +
		"event: put\r\n" +
		"data: {\"path\":\"/\"\r\n" +
		"data: ,\"data\":1}\r\n" +
		"\r\n" +
		"event: keep-alive\n" +
		"data: null\n\n"
	parser := newSSEParser(strings.NewReader(input), 1<<20, 1<<20)
	event, err := parser.Next()
	if err != nil {
		t.Fatalf("first event: %v", err)
	}
	if event.Event != "put" || event.Data != "{\"path\":\"/\"\n,\"data\":1}" {
		t.Fatalf("unexpected first event: %#v", event)
	}
	event, err = parser.Next()
	if err != nil {
		t.Fatalf("second event: %v", err)
	}
	if event.Event != "keep-alive" || event.Data != "null" {
		t.Fatalf("unexpected second event: %#v", event)
	}
	if _, err := parser.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestSSEParserRejectsOversizedLinesAndData(t *testing.T) {
	parser := newSSEParser(strings.NewReader("data: 123456\n\n"), 4, 1024)
	if _, err := parser.Next(); err == nil || err.Error() != "frame_too_large" {
		t.Fatalf("expected line frame_too_large, got %v", err)
	}
	parser = newSSEParser(strings.NewReader("data: 1234\ndata: 5678\n\n"), 1024, 6)
	if _, err := parser.Next(); err == nil || err.Error() != "frame_too_large" {
		t.Fatalf("expected data frame_too_large, got %v", err)
	}
}

func TestSSEParserDispatchesDataAtEOF(t *testing.T) {
	parser := newSSEParser(strings.NewReader("event: put\ndata: {\"ok\":true}"), 1024, 1024)
	event, err := parser.Next()
	if err != nil {
		t.Fatalf("event at EOF: %v", err)
	}
	if event.Event != "put" || event.Data != "{\"ok\":true}" {
		t.Fatalf("unexpected event: %#v", event)
	}
}

func TestTreePutPatchAndDelete(t *testing.T) {
	var root any = map[string]any{}
	root = putAt(root, "/rooms/one", map[string]any{"name": "one", "n": json.Number("1")})
	root = putAt(root, "/rooms/two", map[string]any{"name": "two"})
	patch, err := patchAt(root, "/rooms", map[string]any{"three": map[string]any{"name": "three"}, "one": nil})
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	root = patch
	if getAt(root, "/rooms/one") != nil {
		t.Fatalf("deleted child remains: %#v", getAt(root, "/rooms/one"))
	}
	if got := getAt(root, "/rooms/three/name"); got != "three" {
		t.Fatalf("patched child missing: %#v", got)
	}
	if got := getAt(root, "/rooms/two/name"); got != "two" {
		t.Fatalf("untouched child lost: %#v", got)
	}
	root = putAt(root, "/rooms", nil)
	if getAt(root, "/rooms") != nil {
		t.Fatalf("deleted subtree remains: %#v", root)
	}
	if got := getAt(root, "/"); len(got.(map[string]any)) != 0 {
		t.Fatalf("empty root should be pruned: %#v", got)
	}
}

func TestTreePreservesArraysAndRejectsPatchKeyWithSlash(t *testing.T) {
	root, err := decodeJSON([]byte(`{"list":[1,{"x":null}],"n":1.50}`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	list := getAt(root, "/list")
	if _, ok := list.([]any); !ok {
		t.Fatalf("array changed form: %#v", list)
	}
	if _, err := patchAt(root, "/", map[string]any{"a/b": 1}); err == nil {
		t.Fatal("patch key containing slash was accepted")
	}
	if got := getAt(root, "/n"); got != json.Number("1.50") {
		t.Fatalf("number lexeme changed: %#v", got)
	}
}

func TestBackoffStaysWithinBounds(t *testing.T) {
	options := reconnectOptions{BaseDelayMs: 10, MaxDelayMs: 35}
	for attempt := 1; attempt <= 5; attempt++ {
		delay := backoffDelay(options, attempt).Milliseconds()
		if delay < 0 || delay > 35 {
			t.Fatalf("attempt %d produced out-of-range delay %d", attempt, delay)
		}
	}
	if got := backoffDelay(reconnectOptions{}, 3).Milliseconds(); got < 0 || got > 60000 {
		t.Fatalf("default delay out of range: %d", got)
	}
}

func TestBuildStreamURLAndRedirectAllowlist(t *testing.T) {
	value, err := buildStreamURL("https://demo.firebaseio.com", "/rooms/room 1", false, "jwt-token", "idToken")
	if err != nil {
		t.Fatalf("url: %v", err)
	}
	if value != "https://demo.firebaseio.com/rooms/room%201.json?auth=jwt-token" {
		t.Fatalf("unexpected stream URL: %s", value)
	}
	value, err = buildStreamURL("https://demo.firebaseio.com", "", false, "server-token", "serviceAccount")
	if err != nil {
		t.Fatalf("root url: %v", err)
	}
	if value != "https://demo.firebaseio.com/.json" {
		t.Fatalf("unexpected root stream URL: %s", value)
	}
	if !allowedRedirectHost("demo.firebasedatabase.app", false) {
		t.Fatal("Firebase database host was rejected")
	}
	if allowedRedirectHost("127.0.0.1", false) {
		t.Fatal("loopback redirect accepted outside emulator mode")
	}
	if !allowedRedirectHost("localhost", true) {
		t.Fatal("loopback redirect rejected in emulator mode")
	}
	if allowedRedirectHost("evil.example.com", true) {
		t.Fatal("foreign host redirect accepted")
	}
}

func TestParseRealtimeEventRequiresExactShape(t *testing.T) {
	data, path, _, err := parseRealtimeEvent(sseEvent{Event: "put", Data: `{"path":"/rooms","data":{"a":1}}`})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if path != "/rooms" || !bytes.Equal(data, []byte(`{"a":1}`)) {
		t.Fatalf("unexpected parse result: path=%q data=%s", path, data)
	}
	for _, payload := range []string{`{"path":"/"}}`, `{"path":"/","data":1,"extra":2}`, `[]`, `{"path":1,"data":2}`} {
		if _, _, _, err := parseRealtimeEvent(sseEvent{Event: "put", Data: payload}); err == nil {
			t.Fatalf("invalid event was accepted: %s", payload)
		}
	}
}

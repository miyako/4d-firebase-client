package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

const (
	agentVersion = "0.1.0"
	maxRequest   = 16 * 1024 * 1024
)

func errorLine(code, message string) []byte {
	payload, _ := json.Marshal(map[string]any{
		"protocol": protocolVersion,
		"error": map[string]string{"code": code, "message": redact(message)},
	})
	return append(payload, '\n')
}

func main() {
	args := os.Args[1:]
	if len(args) >= 1 && args[0] == "--version" {
		fmt.Printf("{\"protocol\":1,\"version\":\"%s\"}\n", agentVersion)
		return
	}
	if len(args) == 3 && args[0] == "inspect" && args[1] == "--text" {
		payload, _ := json.Marshal(map[string]any{"protocol": protocolVersion, "text": args[2]})
		fmt.Println(string(payload))
		return
	}
	if len(args) != 1 {
		fmt.Fprint(os.Stderr, string(errorLine("invalid_arguments", "expected exec, serve, --version or inspect --text <literal>")))
		os.Exit(2)
	}
	switch args[0] {
	case "exec":
		runExec()
	case "serve":
		os.Exit(runServe())
	default:
		fmt.Fprint(os.Stderr, string(errorLine("invalid_arguments", "expected exec, serve, --version or inspect --text <literal>")))
		os.Exit(2)
	}
}

func runExec() {
	limited := io.LimitReader(os.Stdin, maxRequest+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		fmt.Fprint(os.Stderr, string(errorLine("invalid_arguments", "request could not be read")))
		os.Exit(2)
	}
	if len(data) > maxRequest {
		fmt.Fprint(os.Stderr, string(errorLine("invalid_arguments", "request exceeds 16 MiB")))
		os.Exit(2)
	}
	var request finiteRequest
	if err := decodeStrict(data, &request); err != nil {
		fmt.Fprint(os.Stderr, string(errorLine("invalid_arguments", "malformed request: "+err.Error())))
		os.Exit(2)
	}
	result := executeFinite(request)
	encoded, err := json.Marshal(result)
	if err != nil {
		fmt.Fprint(os.Stderr, string(errorLine("agent_failed", "result could not be encoded")))
		os.Exit(3)
	}
	encoded = append(encoded, '\n')
	if _, err := os.Stdout.Write(encoded); err != nil {
		os.Exit(3)
	}
}

func newEpoch() string {
	var data [16]byte
	if _, err := rand.Read(data[:]); err != nil {
		return ""
	}
	data[6] = (data[6] & 0x0f) | 0x40
	data[8] = (data[8] & 0x3f) | 0x80
	text := hex.EncodeToString(data[:])
	return text[0:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:32]
}

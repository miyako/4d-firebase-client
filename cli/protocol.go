package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const protocolVersion = 1

type proxyOptions struct {
	HTTPS   string `json:"https"`
	HTTP    string `json:"http"`
	NoProxy string `json:"noProxy"`
}

type requestOptions struct {
	Target          string        `json:"target"`
	Project         string        `json:"project"`
	Cwd             string        `json:"cwd"`
	Profile         string        `json:"profile"`
	CredentialsFile string        `json:"credentialsFile"`
	Account         string        `json:"account"`
	TimeoutMs       int           `json:"timeoutMs"`
	Proxy           *proxyOptions `json:"proxy"`
	Debug           bool          `json:"debug"`
}

type finiteRequest struct {
	Padding  string          `json:"padding"`
	Protocol int             `json:"protocol"`
	ID       string          `json:"id"`
	Command  string          `json:"command"`
	Args     json.RawMessage `json:"args"`
	Options  requestOptions  `json:"options"`
}

type resultError struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Details json.RawMessage `json:"details,omitempty"`
}

type finiteResult struct {
	OK              bool            `json:"ok"`
	Command         string          `json:"command"`
	Error           *resultError    `json:"error,omitempty"`
	Value           json.RawMessage `json:"value,omitempty"`
	ValueKind       string          `json:"valueKind,omitempty"`
	ExitCode        *int            `json:"exitCode,omitempty"`
	Stdout          string          `json:"stdout"`
	Stderr          string          `json:"stderr"`
	StdoutTruncated bool            `json:"stdoutTruncated"`
	StderrTruncated bool            `json:"stderrTruncated"`
	StdoutRedacted  bool            `json:"stdoutRedacted,omitempty"`
	DurationMs      int64           `json:"durationMs"`
	UpstreamVersion string          `json:"upstreamVersion"`
	AgentVersion    string          `json:"agentVersion"`
}

func decodeStrict(data []byte, target any) error {
	if err := checkDuplicateKeys(data); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(target); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing data after JSON object")
	}
	return nil
}

// checkDuplicateKeys walks the JSON token stream and rejects duplicate object keys.
func checkDuplicateKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var walk func() error
	walk = func() error {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		switch token {
		case json.Delim('{'):
			seen := map[string]bool{}
			for dec.More() {
				keyToken, err := dec.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return errors.New("object key is not a string")
				}
				if seen[key] {
					return fmt.Errorf("duplicate JSON key %q", key)
				}
				seen[key] = true
				if err := walk(); err != nil {
					return err
				}
			}
			end, err := dec.Token()
			if err != nil || end != json.Delim('}') {
				return errors.New("malformed JSON object")
			}
		case json.Delim('['):
			for dec.More() {
				if err := walk(); err != nil {
					return err
				}
			}
			end, err := dec.Token()
			if err != nil || end != json.Delim(']') {
				return errors.New("malformed JSON array")
			}
		}
		return nil
	}
	if err := walk(); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("trailing data after JSON value")
	}
	return nil
}

func redactString(value string) string { return redact(value) }

// parseArgs decodes a command args object into a map with duplicate/unknown checks.
func parseArgs(raw json.RawMessage) (map[string]json.RawMessage, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := checkDuplicateKeys(raw); err != nil {
		return nil, err
	}
	var args map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&args); err != nil {
		return nil, errors.New("args must be a JSON object")
	}
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	return args, nil
}

func rejectUnknown(args map[string]json.RawMessage, allowed ...string) error {
	set := map[string]bool{}
	for _, key := range allowed {
		set[key] = true
	}
	for key := range args {
		if !set[key] {
			return fmt.Errorf("unknown argument %q", key)
		}
	}
	return nil
}

func argString(args map[string]json.RawMessage, name string, required bool) (string, bool, error) {
	raw, ok := args[name]
	if !ok {
		if required {
			return "", false, fmt.Errorf("missing argument %q", name)
		}
		return "", false, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false, fmt.Errorf("argument %q must be text", name)
	}
	return value, true, nil
}

func argBool(args map[string]json.RawMessage, name string) (bool, bool, error) {
	raw, ok := args[name]
	if !ok {
		return false, false, nil
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, false, fmt.Errorf("argument %q must be Boolean", name)
	}
	return value, true, nil
}

func argInt(args map[string]json.RawMessage, name string) (int64, bool, error) {
	raw, ok := args[name]
	if !ok {
		return 0, false, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var number json.Number
	if err := dec.Decode(&number); err != nil {
		return 0, false, fmt.Errorf("argument %q must be an integer", name)
	}
	value, err := number.Int64()
	if err != nil {
		return 0, false, fmt.Errorf("argument %q must be an integer", name)
	}
	return value, true, nil
}

func trimmed(raw json.RawMessage) string { return strings.TrimSpace(string(raw)) }

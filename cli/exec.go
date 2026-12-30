package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	stdoutCap = 16 * 1024 * 1024
	stderrCap = 1 * 1024 * 1024
)

func intPointer(value int) *int { return &value }

func newResult(command string) finiteResult {
	return finiteResult{Command: command, UpstreamVersion: upstreamVersion(), AgentVersion: agentVersion}
}

func failureResult(command, code, message string, details any) finiteResult {
	result := newResult(command)
	result.OK = false
	result.Error = &resultError{Code: code, Message: redact(message)}
	if details != nil {
		raw, _ := json.Marshal(details)
		result.Error.Details = raw
	}
	return result
}

func executeFinite(request finiteRequest) finiteResult {
	started := time.Now()
	result := newResult(request.Command)
	finish := func() finiteResult {
		result.DurationMs = time.Since(started).Milliseconds()
		return result
	}
	if request.Protocol != protocolVersion {
		return failureResult(request.Command, "invalid_arguments", "unsupported protocol version", nil)
	}
	if len(request.Padding) != 512 || strings.Trim(request.Padding, " ") != "" {
		return failureResult(request.Command, "invalid_arguments", "padding must be exactly 512 spaces", nil)
	}
	if request.ID == "" {
		return failureResult(request.Command, "invalid_arguments", "request id is required", nil)
	}
	built, err := buildCommand(request)
	if err != nil {
		return failureResult(request.Command, "invalid_arguments", err.Error(), nil)
	}
	timeout := time.Duration(built.spec.TimeoutMs) * time.Millisecond
	if request.Options.TimeoutMs != 0 {
		if request.Options.TimeoutMs < 1000 || request.Options.TimeoutMs > 600000 {
			return failureResult(request.Command, "invalid_arguments", "timeoutMs must be bounded 1000 to 600000", nil)
		}
		timeout = time.Duration(request.Options.TimeoutMs) * time.Millisecond
	}
	if request.Command == "tools.version" || request.Command == "tools.capabilities" {
		result.OK = true
		result.Value = built.value
		result.ValueKind = "json"
		result.ExitCode = intPointer(0)
		return finish()
	}
	if request.Options.Cwd == "" || !filepath.IsAbs(request.Options.Cwd) {
		return failureResult(request.Command, "invalid_arguments", "cwd must be an absolute folder path", nil)
	}
	if info, err := os.Stat(request.Options.Cwd); err != nil || !info.IsDir() {
		return failureResult(request.Command, "invalid_arguments", "cwd must be an existing folder", nil)
	}
	if request.Options.Profile == "" || !filepath.IsAbs(request.Options.Profile) {
		return failureResult(request.Command, "invalid_arguments", "profile must be an absolute folder path", nil)
	}
	if err := ensureProfile(request.Options.Profile); err != nil {
		return failureResult(request.Command, "invalid_arguments", "profile folder could not be created", nil)
	}
	if request.Options.CredentialsFile != "" {
		if !filepath.IsAbs(request.Options.CredentialsFile) {
			return failureResult(request.Command, "invalid_arguments", "credentialsFile must be an absolute path", nil)
		}
		if info, err := os.Stat(request.Options.CredentialsFile); err != nil || info.IsDir() {
			return failureResult(request.Command, "invalid_arguments", "credentialsFile must be an existing file", nil)
		}
	}
	upstream, err := verifyUpstream()
	if err != nil {
		return failureResult(request.Command, err.Error(), "upstream executable is missing or does not match the pinned lock", nil)
	}
	argv := append([]string{}, built.argv...)
	if built.authExport {
		temp := filepath.Join(request.Options.Profile, "auth-export-"+request.ID+".tmp")
		_ = os.Remove(temp)
		rest := []string{}
		for index := 0; index < len(argv); index++ {
			if argv[index] == "--format" {
				index++
				continue
			}
			if index == 0 && argv[index] == "auth:export" {
				continue
			}
			rest = append(rest, argv[index])
		}
		argv = append([]string{"auth:export", temp, "--format", built.exportFormat}, rest...)
		built.tempExport = temp
	}
	result.ExitCode = nil
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.Command(upstream, argv...)
	command.Dir = request.Options.Cwd
	command.Env = childEnvironment(request.Options, request.Options.Profile)
	if len(built.stdin) > 0 {
		command.Stdin = bytes.NewReader(built.stdin)
	}
	stdoutPipe, err := command.StdoutPipe()
	if err != nil {
		return failureResult(request.Command, "launch_failed", "stdout pipe could not be created", nil)
	}
	stderrPipe, err := command.StderrPipe()
	if err != nil {
		return failureResult(request.Command, "launch_failed", "stderr pipe could not be created", nil)
	}
	prepareCommand(command)
	if err := command.Start(); err != nil {
		return failureResult(request.Command, "launch_failed", "upstream could not be started", nil)
	}
	stdoutCh := make(chan []byte, 1)
	stderrCh := make(chan []byte, 1)
	stdoutTruncated := false
	stderrTruncated := false
	go func() {
		data, truncated := readWithCap(stdoutPipe, stdoutCap)
		stdoutTruncated = truncated
		stdoutCh <- data
	}()
	go func() {
		data, truncated := readWithCap(stderrPipe, stderrCap)
		stderrTruncated = truncated
		stderrCh <- data
	}()
	waitCh := make(chan error, 1)
	go func() { waitCh <- command.Wait() }()
	var waitErr error
	timedOut := false
	select {
	case waitErr = <-waitCh:
	case <-ctx.Done():
		timedOut = true
		terminateProcess(command)
		select {
		case waitErr = <-waitCh:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
			waitErr = <-waitCh
		}
	}
	stdout := <-stdoutCh
	stderr := <-stderrCh
	redactedStdout := redact(string(stdout))
	redactedStderr := redact(string(stderr))
	result.StdoutTruncated = stdoutTruncated
	result.StderrTruncated = stderrTruncated
	result.Stderr = redactedStderr
	if hasFirebaseToken() && !strings.Contains(result.Stderr, "FIREBASE_TOKEN") {
		if result.Stderr != "" && !strings.HasSuffix(result.Stderr, "\n") {
			result.Stderr += "\n"
		}
		result.Stderr += "FIREBASE_TOKEN was ignored; use credentials or Application Default Credentials\n"
	}
	if timedOut {
		result = failureResult(request.Command, "timeout", "upstream command timed out", nil)
		result.Stderr = redactedStderr
		result.StderrTruncated = stderrTruncated
		return finishWithCommit(result, built, finish)
	}
	exitCode := 0
	if waitErr != nil {
		var exitError *exec.ExitError
		if errors.As(waitErr, &exitError) {
			exitCode = exitError.ExitCode()
		} else {
			exitCode = 1
		}
	}
	result.ExitCode = intPointer(exitCode)
	value, envelopePresent, envelopeError, envelopeStatus := scanEnvelope(redactedStdout, built.spec.OutputKind)
	diagnostics := nonEnvelopeLines(redactedStdout)
	if built.spec.Sensitive {
		result.Stdout = ""
		result.StdoutRedacted = true
	} else {
		result.Stdout = diagnostics
	}
	if built.spec.OutputKind == "text" && request.Command != "tools.verify" {
		result.OK = exitCode == 0
		if result.OK {
			text := redactedStdout
			if built.spec.Sensitive {
				text = redactedStdout
			}
			value, _ = json.Marshal(map[string]string{"text": text})
			result.Value = value
			result.ValueKind = "text"
		}
	} else if request.Command == "tools.verify" {
		reported := strings.TrimSpace(redactedStdout)
		if exitCode != 0 {
			result = failureResult(request.Command, "nonzero_exit", "upstream --version failed", nil)
			result.ExitCode = intPointer(exitCode)
			result.Stdout = redactedStdout
			result.Stderr = redactedStderr
			return finishWithCommit(result, built, finish)
		}
		if reported != upstreamVersion() {
			result = failureResult(request.Command, "asset_mismatch", "upstream reported a version different from the lock", map[string]string{"reported": reported, "expected": upstreamVersion()})
			result.ExitCode = intPointer(exitCode)
			return finishWithCommit(result, built, finish)
		}
		result.OK = true
		result.ValueKind = "text"
		result.Value, _ = json.Marshal(map[string]string{"text": reported})
		result.Stderr = redactedStderr
	} else if envelopePresent {
		if envelopeStatus == "success" && exitCode == 0 {
			result.OK = true
			result.Value = value
			result.ValueKind = "json"
			if built.output != "" {
				receipt, err := writeOutput(built.output, value, built.overwrite)
				if err != nil {
					result = failureResult(request.Command, "invalid_arguments", err.Error(), nil)
					result.ExitCode = intPointer(exitCode)
					return finishWithCommit(result, built, finish)
				}
				result.Value = receipt
			}
		} else if envelopeStatus == "error" {
			message := envelopeError
			if message == "" {
				message = "upstream reported an error"
			}
			code := "firebase_error"
			lower := strings.ToLower(message)
			if strings.Contains(lower, "permission") && strings.Contains(lower, "denied") {
				code = "permission_denied"
			} else if strings.Contains(lower, "authentication") || strings.Contains(lower, "authenticate") || strings.Contains(lower, "not authenticated") || strings.Contains(lower, "unauthorized") || strings.Contains(lower, "not authorized") {
				code = "auth_failed"
			}
			result = failureResult(request.Command, code, message, map[string]any{"upstreamStatus": "error"})
			result.ExitCode = intPointer(exitCode)
		} else {
			result = failureResult(request.Command, "malformed_protocol", "upstream envelope had an unknown status", nil)
			result.ExitCode = intPointer(exitCode)
		}
	} else {
		code := "malformed_protocol"
		if exitCode != 0 {
			code = "nonzero_exit"
		}
		result = failureResult(request.Command, code, "upstream did not emit a parseable JSON envelope", nil)
		result.ExitCode = intPointer(exitCode)
		if !built.spec.Sensitive {
			result.Stdout = diagnostics
		}
	}
	if built.authExport && result.OK && built.tempExport != "" {
		receipt, err := moveExport(built.tempExport, built.output, built.overwrite)
		if err != nil {
			result = failureResult(request.Command, "invalid_arguments", err.Error(), nil)
			result.ExitCode = intPointer(exitCode)
		} else {
			result.Value = receipt
		}
	}
	result.Stderr = redactedStderr
	result.StderrTruncated = stderrTruncated
	return finishWithCommit(result, built, finish)
}

// tempExport is stored outside the serialized result.
func finishWithCommit(result finiteResult, built *builtCommand, finish func() finiteResult) finiteResult {
	if !result.OK && built.spec.Stdin != "none" && built.spec.Stdin != "" {
		if result.Error != nil && (result.Error.Code == "timeout" || result.Error.Code == "launch_failed" || result.Error.Code == "nonzero_exit") {
			details := map[string]any{"commitState": "unknown"}
			if len(result.Error.Details) > 0 {
				var existing map[string]any
				if json.Unmarshal(result.Error.Details, &existing) == nil {
					for k, v := range existing {
						details[k] = v
					}
				}
			}
			raw, _ := json.Marshal(details)
			result.Error.Details = raw
		}
	}
	return finish()
}

func readWithCap(reader io.Reader, capBytes int) ([]byte, bool) {
	var output bytes.Buffer
	truncated := false
	buffer := make([]byte, 32*1024)
	for {
		n, err := reader.Read(buffer)
		if n > 0 {
			if output.Len() < capBytes {
				remaining := capBytes - output.Len()
				if n > remaining {
					output.Write(buffer[:remaining])
					truncated = true
				} else {
					output.Write(buffer[:n])
				}
			} else {
				truncated = true
			}
		}
		if err != nil {
			break
		}
	}
	return output.Bytes(), truncated
}


func scanEnvelope(stdout string, outputKind string) (json.RawMessage, bool, string, string) {
	lines := strings.Split(stdout, "\n")
	for _, line := range lines {
		trimmedLine := strings.TrimSpace(line)
		if trimmedLine == "" || trimmedLine[0] != '{' {
			continue
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal([]byte(trimmedLine), &object); err != nil {
			continue
		}
		statusRaw, ok := object["status"]
		if !ok {
			continue
		}
		var status string
		if err := json.Unmarshal(statusRaw, &status); err != nil {
			continue
		}
		if status == "success" {
			return object["result"], true, "", status
		}
		if status == "error" {
			message := ""
			if raw, ok := object["error"]; ok {
				var text string
				if json.Unmarshal(raw, &text) == nil {
					message = text
				} else {
					var obj map[string]any
					if json.Unmarshal(raw, &obj) == nil {
						if value, ok := obj["message"].(string); ok {
							message = value
						}
					}
				}
			}
			return nil, true, message, status
		}
	}
	return nil, false, "", ""
}

func nonEnvelopeLines(stdout string) string {
	var lines []string
	for _, line := range strings.Split(stdout, "\n") {
		trimmedLine := strings.TrimSpace(line)
		isEnvelope := false
		if strings.HasPrefix(trimmedLine, "{") {
			var object map[string]json.RawMessage
			if json.Unmarshal([]byte(trimmedLine), &object) == nil {
				if _, ok := object["status"]; ok {
					isEnvelope = true
				}
			}
		}
		if !isEnvelope && trimmedLine != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func writeOutput(path string, value json.RawMessage, overwrite bool) (json.RawMessage, error) {
	if _, err := os.Stat(path); err == nil && !overwrite {
		return nil, errors.New("outputFile exists and overwrite is not true")
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
		return nil, errors.New("outputFile parent folder must exist")
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".firebase-agent-*.tmp")
	if err != nil {
		return nil, errors.New("outputFile temporary file could not be created")
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.Write(value); err != nil {
		temp.Close()
		return nil, errors.New("outputFile could not be written")
	}
	if err := temp.Close(); err != nil {
		return nil, errors.New("outputFile could not be written")
	}
	if err := os.Rename(tempPath, path); err != nil {
		return nil, errors.New("outputFile could not be moved into place")
	}
	hash := sha256.Sum256(value)
	receipt, _ := json.Marshal(map[string]any{"file": path, "bytes": len(value), "sha256": hex.EncodeToString(hash[:])})
	return receipt, nil
}

func moveExport(tempPath, output string, overwrite bool) (json.RawMessage, error) {
	data, err := os.ReadFile(tempPath)
	if err != nil {
		return nil, errors.New("auth export did not produce a file")
	}
	_ = os.Remove(tempPath)
	return writeOutput(output, data, overwrite)
}

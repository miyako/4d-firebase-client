package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type frameError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type statusFrame struct {
	Padding       string      `json:"padding,omitempty"`
	Protocol      int         `json:"protocol"`
	Epoch         string      `json:"epoch"`
	Seq           int64       `json:"seq"`
	Kind          string      `json:"kind"`
	Subscription  string      `json:"subscription"`
	State         string      `json:"state"`
	Attempt       int         `json:"attempt,omitempty"`
	NextAttemptAt string      `json:"nextAttemptAt,omitempty"`
	Emulator      bool        `json:"emulator,omitempty"`
	Error         *frameError `json:"error,omitempty"`
}

type eventFrame struct {
	Padding      string          `json:"padding,omitempty"`
	Protocol     int             `json:"protocol"`
	Epoch        string          `json:"epoch"`
	Seq          int64           `json:"seq"`
	Kind         string          `json:"kind"`
	Subscription string          `json:"subscription"`
	Event        string          `json:"event"`
	Path         string          `json:"path"`
	Resync       bool            `json:"resync"`
	ReceivedAt   string          `json:"receivedAt"`
	Data         json.RawMessage `json:"data"`
	Value        json.RawMessage `json:"value,omitempty"`
	ValueOmitted bool            `json:"valueOmitted,omitempty"`
}

type readyFrame struct {
	Protocol        int    `json:"protocol"`
	Epoch           string `json:"epoch"`
	Seq             int64  `json:"seq"`
	Kind            string `json:"kind"`
	Version         string `json:"version"`
	UpstreamVersion string `json:"upstreamVersion"`
}

type authRefreshRequestFrame struct {
	Protocol     int    `json:"protocol"`
	Epoch        string `json:"epoch"`
	Seq          int64  `json:"seq"`
	Kind         string `json:"kind"`
	RequestID    string `json:"requestId"`
	Subscription string `json:"subscription"`
	Reason       string `json:"reason"`
}

type errorFrame struct {
	Protocol     int         `json:"protocol"`
	Epoch        string      `json:"epoch"`
	Seq          int64       `json:"seq"`
	Kind         string      `json:"kind"`
	Subscription string      `json:"subscription,omitempty"`
	Error        *frameError `json:"error"`
}

type reconnectOptions struct {
	MaxAttempts int `json:"maxAttempts"`
	BaseDelayMs int `json:"baseDelayMs"`
	MaxDelayMs  int `json:"maxDelayMs"`
}

type incomingFrame struct {
	Padding       string            `json:"padding"`
	Protocol      int               `json:"protocol"`
	Seq           int64             `json:"seq"`
	Kind          string            `json:"kind"`
	Profile       string            `json:"profile"`
	Proxy         *proxyOptions     `json:"proxy"`
	MaxFrameBytes int               `json:"maxFrameBytes"`
	Debug         bool              `json:"debug"`
	Subscription  string            `json:"subscription"`
	DatabaseURL   string            `json:"databaseURL"`
	Path          string            `json:"path"`
	Auth          *authObject       `json:"auth"`
	Materialize   bool              `json:"materialize"`
	AllowEmulator bool              `json:"allowEmulator"`
	Reconnect     *reconnectOptions `json:"reconnect"`
	RequestID     string            `json:"requestId"`
	IDToken       *string           `json:"idToken"`
	ExpiresAt     string            `json:"expiresAt"`
	Error         string            `json:"error"`
}

type refreshResult struct {
	idToken   string
	expiresAt string
	err       error
}

type subscription struct {
	id          string
	databaseURL string
	path        string
	materialize bool
	auth        authObject
	emulator    bool
	reconnect   reconnectOptions
	provider    *tokenProvider
	shared      *sharedConnection
	stopped     bool
	terminal    bool
}

type sharedConnection struct {
	key         string
	agent       *agent
	databaseURL string
	path        string
	auth        authObject
	emulator    bool
	reconnect   reconnectOptions
	provider    *tokenProvider
	subscribers map[*subscription]bool
	tree        any
	running     bool
	cancel      context.CancelFunc
}

type agent struct {
	mu          sync.Mutex
	writeMu     sync.Mutex
	epoch       string
	seq         int64
	profile     string
	proxy       *proxyOptions
	maxFrame    int
	debug       bool
	ready       bool
	stopped     bool
	subs        map[string]*subscription
	shared      map[string]*sharedConnection
	pending     map[string]chan refreshResult
	stdout      *bufio.Writer
	writeFailed bool
}

func newAgent() *agent {
	return &agent{
		epoch: newEpoch(), seq: 0, maxFrame: 4 * 1024 * 1024,
		subs: map[string]*subscription{}, shared: map[string]*sharedConnection{},
		pending: map[string]chan refreshResult{},
		stdout:  bufio.NewWriterSize(os.Stdout, 64*1024),
	}
}

func (a *agent) writeFrame(value any) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	a.seq++
	// Sequence is assigned by the caller's struct via reflection-free switch.
	switch f := value.(type) {
	case *readyFrame:
		f.Seq = a.seq
	case *statusFrame:
		f.Seq = a.seq
	case *eventFrame:
		f.Seq = a.seq
	case *authRefreshRequestFrame:
		f.Seq = a.seq
	case *errorFrame:
		f.Seq = a.seq
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if _, err := a.stdout.Write(data); err != nil {
		return err
	}
	if err := a.stdout.WriteByte('\n'); err != nil {
		return err
	}
	return a.stdout.Flush()
}

func (a *agent) emitStatus(sub *subscription, state string, attempt int, next time.Time, code, message string) {
	frame := &statusFrame{
		Protocol: protocolVersion, Epoch: a.epoch, Kind: "status",
		Subscription: sub.id, State: state, Emulator: sub.emulator,
	}
	if state == "starting" || state == "reconnecting" {
		frame.Padding = strings.Repeat(" ", 512)
	}
	if attempt > 0 {
		frame.Attempt = attempt
	}
	if !next.IsZero() {
		frame.NextAttemptAt = next.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	if code != "" {
		frame.Error = &frameError{Code: code, Message: redact(message)}
	}
	_ = a.writeFrame(frame)
}

func (a *agent) emitEvent(sub *subscription, event, path string, resync bool, data, value json.RawMessage, omitted bool) {
	frame := &eventFrame{
		Padding: strings.Repeat(" ", 512), Protocol: protocolVersion, Epoch: a.epoch,
		Kind: "event", Subscription: sub.id, Event: event, Path: path, Resync: resync,
		ReceivedAt: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), Data: data,
		Value: value, ValueOmitted: omitted,
	}
	_ = a.writeFrame(frame)
}

func (a *agent) emitError(subID, code, message string) {
	frame := &errorFrame{Protocol: protocolVersion, Epoch: a.epoch, Kind: "error", Subscription: subID, Error: &frameError{Code: code, Message: redact(message)}}
	_ = a.writeFrame(frame)
}

func serveMain() int {
	// Upstream hash verification happens once at serve start.
	if _, err := verifyUpstream(); err != nil {
		fmt.Fprint(os.Stderr, string(errorLine(err.Error(), "upstream executable is missing or does not match the pinned lock")))
		return 3
	}
	a := newAgent()
	reader := bufio.NewReaderSize(os.Stdin, 64*1024)
	var previousSeq int64
	for {
		line, tooLong, err := readNDJSON(reader, a.maxFrame)
		if tooLong {
			a.emitError("", "frame_too_large", "input frame exceeds maxFrameBytes")
			return 2
		}
		if err != nil {
			if err == io.EOF {
				a.shutdownAll("stopped", "", "stdin closed")
				return 0
			}
			return 3
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var frame incomingFrame
		if err := decodeIncoming(line, &frame); err != nil {
			a.emitError("", "invalid_arguments", "malformed frame: "+err.Error())
			return 2
		}
		if frame.Protocol != protocolVersion {
			a.emitError(frame.Subscription, "invalid_arguments", "unsupported protocol version")
			return 2
		}
		if frame.Seq != previousSeq+1 {
			a.emitError(frame.Subscription, "invalid_arguments", "frame sequence gap")
			return 2
		}
		previousSeq = frame.Seq
		if !a.ready {
			if frame.Kind != "hello" {
				a.emitError("", "invalid_arguments", "hello must be the first frame")
				return 2
			}
			if err := a.handleHello(&frame); err != nil {
				a.emitError("", "invalid_arguments", err.Error())
				return 2
			}
			continue
		}
		switch frame.Kind {
		case "hello":
			a.emitError("", "invalid_arguments", "duplicate hello")
			return 2
		case "subscribe":
			a.handleSubscribe(&frame)
		case "unsubscribe":
			a.handleUnsubscribe(&frame)
		case "authRefreshResult":
			a.handleRefreshResult(&frame)
		case "stop":
			a.shutdownAll("stopped", "", "client stopped")
			return 0
		default:
			a.emitError(frame.Subscription, "invalid_arguments", "unknown frame kind")
			return 2
		}
	}
}

func readNDJSON(reader *bufio.Reader, limit int) ([]byte, bool, error) {
	var buffer bytes.Buffer
	for {
		chunk, err := reader.ReadSlice('\n')
		if buffer.Len()+len(chunk) > limit {
			return nil, true, nil
		}
		buffer.Write(chunk)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			if err == io.EOF && buffer.Len() > 0 {
				return buffer.Bytes(), false, nil
			}
			return buffer.Bytes(), false, err
		}
		return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), false, nil
	}
}

func decodeIncoming(line []byte, frame *incomingFrame) error {
	if err := checkDuplicateKeys(line); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	return dec.Decode(frame)
}

func (a *agent) handleHello(frame *incomingFrame) error {
	if frame.Seq != 1 {
		return errors.New("hello seq must be 1")
	}
	if frame.Profile == "" || !strings.HasPrefix(frame.Profile, "/") && !(len(frame.Profile) > 1 && frame.Profile[1] == ':') {
		return errors.New("hello profile must be an absolute path")
	}
	if frame.MaxFrameBytes != 0 && (frame.MaxFrameBytes < 64*1024 || frame.MaxFrameBytes > 16*1024*1024) {
		return errors.New("maxFrameBytes must be bounded 64 KiB to 16 MiB")
	}
	if frame.MaxFrameBytes != 0 {
		a.maxFrame = frame.MaxFrameBytes
	}
	a.profile = frame.Profile
	a.proxy = frame.Proxy
	a.debug = frame.Debug
	if err := ensureProfile(a.profile); err != nil {
		return errors.New("profile folder could not be created")
	}
	a.ready = true
	_ = a.writeFrame(&readyFrame{Protocol: protocolVersion, Epoch: a.epoch, Kind: "ready", Version: agentVersion, UpstreamVersion: upstreamVersion()})
	return nil
}

func (a *agent) handleSubscribe(frame *incomingFrame) {
	id := frame.Subscription
	if id == "" {
		id = newEpoch()
	}
	if frame.Padding != strings.Repeat(" ", 512) {
		a.emitStatus(&subscription{id: id}, "failed", 0, time.Time{}, "invalid_arguments", "subscribe padding must be 512 spaces")
		return
	}
	validationFailed := func(message string) {
		sub := &subscription{id: id}
		a.mu.Lock()
		if _, exists := a.subs[id]; !exists && len(a.subs) < 64 {
			a.subs[id] = sub
		}
		a.mu.Unlock()
		a.emitStatus(sub, "starting", 0, time.Time{}, "", "")
		a.emitStatus(sub, "failed", 0, time.Time{}, "invalid_arguments", message)
		a.mu.Lock()
		sub.terminal = true
		a.mu.Unlock()
	}
	if err := validateSubscriptionID(id); err != nil {
		validationFailed(err.Error())
		return
	}
	if frame.DatabaseURL == "" || frame.Path == "" || frame.Auth == nil {
		validationFailed("databaseURL, path and auth are required")
		return
	}
	emulator, err := validateDatabaseURL(frame.DatabaseURL, frame.AllowEmulator)
	if err != nil {
		validationFailed(err.Error())
		return
	}
	if err := validatePath(frame.Path, false); err != nil {
		validationFailed(err.Error())
		return
	}
	auth := *frame.Auth
	switch auth.Kind {
	case "none":
	case "serviceAccount":
		if auth.CredentialsFile == "" || !isAbsolutePath(auth.CredentialsFile) {
			validationFailed("credentialsFile must be an absolute path")
			return
		}
	case "idToken":
		if auth.IDToken == "" || strings.Count(auth.IDToken, ".") != 2 {
			validationFailed("idToken must be JWT-shaped")
			return
		}
		if auth.ExpiresAt != "" {
			if _, err := time.Parse(time.RFC3339, auth.ExpiresAt); err != nil {
				validationFailed("expiresAt must be RFC3339")
				return
			}
		}
	case "refreshToken":
		if auth.RefreshToken == "" || auth.APIKey == "" {
			validationFailed("refreshToken and apiKey are required")
			return
		}
	default:
		validationFailed("auth.kind must be serviceAccount, idToken, refreshToken or none")
		return
	}
	reconnect := reconnectOptions{MaxAttempts: 0, BaseDelayMs: 1000, MaxDelayMs: 60000}
	if frame.Reconnect != nil {
		if frame.Reconnect.MaxAttempts < 0 || frame.Reconnect.BaseDelayMs < 0 || frame.Reconnect.MaxDelayMs < 0 {
			validationFailed("reconnect values must not be negative")
			return
		}
		if frame.Reconnect.MaxAttempts != 0 {
			reconnect.MaxAttempts = frame.Reconnect.MaxAttempts
		}
		if frame.Reconnect.BaseDelayMs != 0 {
			reconnect.BaseDelayMs = frame.Reconnect.BaseDelayMs
		}
		if frame.Reconnect.MaxDelayMs != 0 {
			reconnect.MaxDelayMs = frame.Reconnect.MaxDelayMs
		}
		if reconnect.MaxDelayMs < reconnect.BaseDelayMs {
			validationFailed("reconnect.maxDelayMs must be >= baseDelayMs")
			return
		}
	}
	a.mu.Lock()
	if _, exists := a.subs[id]; exists {
		a.mu.Unlock()
		a.emitStatus(&subscription{id: id}, "failed", 0, time.Time{}, "invalid_arguments", "duplicate subscription id")
		return
	}
	if len(a.subs) >= 64 {
		a.mu.Unlock()
		a.emitStatus(&subscription{id: id}, "failed", 0, time.Time{}, "invalid_arguments", "subscription limit is 64 per client")
		return
	}
	sub := &subscription{
		id: id, databaseURL: frame.DatabaseURL, path: frame.Path, materialize: frame.Materialize,
		auth: auth, emulator: emulator, reconnect: reconnect,
	}
	sub.provider = &tokenProvider{auth: auth}
	sub.provider.refreshIDToken = func(reason string) (string, string, error) {
		return a.requestRefresh(sub, reason)
	}
	a.subs[id] = sub
	key := sharedKey(frame.DatabaseURL, frame.Path, auth, emulator)
	shared, exists := a.shared[key]
	if !exists {
		ctx, cancel := context.WithCancel(context.Background())
		shared = &sharedConnection{
			key: key, agent: a, databaseURL: frame.DatabaseURL, path: frame.Path,
			auth: auth, emulator: emulator, reconnect: reconnect, provider: sub.provider,
			subscribers: map[*subscription]bool{}, tree: nil, cancel: cancel,
		}
		a.shared[key] = shared
		sub.shared = shared
		shared.subscribers[sub] = true
		a.mu.Unlock()
		a.emitStatus(sub, "starting", 0, time.Time{}, "", "")
		go a.runShared(ctx, shared)
		return
	}
	sub.shared = shared
	shared.subscribers[sub] = true
	alreadyRunning := shared.running
	tree := shared.tree
	a.mu.Unlock()
	a.emitStatus(sub, "starting", 0, time.Time{}, "", "")
	if alreadyRunning {
		a.emitStatus(sub, "running", 0, time.Time{}, "", "")
		raw, _ := json.Marshal(tree)
		if len(raw) > a.maxFrame {
			a.finishSubscriptionFailed(sub, "frame_too_large", "shared connection tree exceeds frame limit")
			return
		}
		value := raw
		if !sub.materialize {
			value = nil
		}
		a.emitEvent(sub, "put", "/", true, raw, value, false)
	}
}

func sharedKey(databaseURL, path string, auth authObject, emulator bool) string {
	identity := auth.Kind
	if auth.Kind == "serviceAccount" {
		identity += ":" + auth.CredentialsFile
	} else if auth.Kind == "idToken" || auth.Kind == "refreshToken" {
		sum := sha256Hex(auth.IDToken + auth.RefreshToken)
		identity += ":" + sum
	}
	return databaseURL + "|" + path + "|" + identity
}

func (a *agent) handleUnsubscribe(frame *incomingFrame) {
	a.mu.Lock()
	sub, ok := a.subs[frame.Subscription]
	if !ok {
		a.mu.Unlock()
		return
	}
	delete(a.subs, frame.Subscription)
	if sub.terminal {
		a.mu.Unlock()
		return
	}
	sub.terminal = true
	sub.stopped = true
	shared := sub.shared
	if shared != nil {
		delete(shared.subscribers, sub)
		if len(shared.subscribers) == 0 {
			shared.cancel()
			delete(a.shared, shared.key)
		}
	}
	a.mu.Unlock()
	a.emitStatus(sub, "stopped", 0, time.Time{}, "", "")
}

func (a *agent) finishSubscriptionFailed(sub *subscription, code, message string) {
	a.mu.Lock()
	if sub.terminal {
		a.mu.Unlock()
		return
	}
	sub.terminal = true
	if shared := sub.shared; shared != nil {
		delete(shared.subscribers, sub)
		if len(shared.subscribers) == 0 {
			shared.cancel()
			delete(a.shared, shared.key)
		}
	}
	a.mu.Unlock()
	a.emitStatus(sub, "failed", 0, time.Time{}, code, message)
}

func (a *agent) failShared(shared *sharedConnection, code, message string) {
	a.mu.Lock()
	subs := make([]*subscription, 0, len(shared.subscribers))
	for sub := range shared.subscribers {
		subs = append(subs, sub)
	}
	if a.shared[shared.key] == shared {
		delete(a.shared, shared.key)
	}
	a.mu.Unlock()
	for _, sub := range subs {
		a.finishSubscriptionFailed(sub, code, message)
	}
	shared.cancel()
}

func (a *agent) shutdownAll(state, code, message string) {
	a.mu.Lock()
	a.stopped = true
	subs := make([]*subscription, 0, len(a.subs))
	for _, sub := range a.subs {
		subs = append(subs, sub)
	}
	for _, shared := range a.shared {
		shared.cancel()
	}
	a.shared = map[string]*sharedConnection{}
	a.mu.Unlock()
	for _, sub := range subs {
		a.mu.Lock()
		if sub.terminal {
			a.mu.Unlock()
			continue
		}
		sub.terminal = true
		a.mu.Unlock()
		a.emitStatus(sub, state, 0, time.Time{}, code, message)
	}
}

func (a *agent) requestRefresh(sub *subscription, reason string) (string, string, error) {
	requestID := newEpoch()
	channel := make(chan refreshResult, 1)
	a.mu.Lock()
	a.pending[requestID] = channel
	a.mu.Unlock()
	frame := &authRefreshRequestFrame{
		Protocol: protocolVersion, Epoch: a.epoch, Kind: "authRefreshRequest",
		RequestID: requestID, Subscription: sub.id, Reason: reason,
	}
	if err := a.writeFrame(frame); err != nil {
		a.mu.Lock()
		delete(a.pending, requestID)
		a.mu.Unlock()
		return "", "", errors.New("auth refresh request could not be sent")
	}
	select {
	case result := <-channel:
		return result.idToken, result.expiresAt, result.err
	case <-time.After(10 * time.Second):
		a.mu.Lock()
		delete(a.pending, requestID)
		a.mu.Unlock()
		return "", "", errors.New("auth refresh timed out")
	}
}

func (a *agent) handleRefreshResult(frame *incomingFrame) {
	a.mu.Lock()
	channel, ok := a.pending[frame.RequestID]
	if ok {
		delete(a.pending, frame.RequestID)
	}
	a.mu.Unlock()
	if !ok {
		return
	}
	result := refreshResult{expiresAt: frame.ExpiresAt}
	if frame.Error != "" {
		result.err = errors.New(frame.Error)
	} else if frame.IDToken != nil && *frame.IDToken != "" {
		result.idToken = *frame.IDToken
	} else {
		result.err = errors.New("empty idToken")
	}
	channel <- result
}

func (a *agent) runShared(ctx context.Context, shared *sharedConnection) {
	attempt := 0
	revokedOnce := false
	lastErrorCode := "network_error"
	lastErrorMessage := "connection failed"
	for {
		if ctx.Err() != nil {
			return
		}
		if attempt > 0 {
			delay := backoffDelay(shared.reconnect, attempt)
			next := time.Now().Add(delay)
			a.mu.Lock()
			subs := keysOfShared(shared)
			a.mu.Unlock()
			for _, sub := range subs {
				a.emitStatus(sub, "reconnecting", attempt, next, lastErrorCode, lastErrorMessage)
			}
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			if shared.reconnect.MaxAttempts > 0 && attempt > shared.reconnect.MaxAttempts {
				a.failShared(shared, lastErrorCode, lastErrorMessage)
				return
			}
		}
		reason := ""
		if revokedOnce {
			reason = "revoked"
		}
		token, err := shared.provider.token(reason)
		if err != nil {
			a.failShared(shared, "auth_failed", err.Error())
			return
		}
		result := a.streamOnce(ctx, shared, token)
		if ctx.Err() != nil {
			return
		}
		if result.terminal {
			a.failShared(shared, result.code, result.message)
			return
		}
		if result.refreshAuth {
			if revokedOnce {
				a.failShared(shared, "auth_failed", "auth revoked twice without a successful put")
				return
			}
			revokedOnce = true
			if result.refreshError != "" {
				a.failShared(shared, "auth_failed", result.refreshError)
				return
			}
			// A new auth token requires a reconnect.
			attempt = 0
			continue
		}
		if result.okFirstPut {
			attempt = 0
			revokedOnce = false
		}
		attempt++
		lastErrorCode = result.code
		lastErrorMessage = result.message
		if lastErrorCode == "" {
			lastErrorCode = "network_error"
			lastErrorMessage = "connection ended"
		}
	}
}

type streamOutcome struct {
	terminal     bool
	refreshAuth  bool
	refreshError string
	okFirstPut   bool
	code         string
	message      string
}

func (a *agent) streamOnce(parent context.Context, shared *sharedConnection, token string) streamOutcome {
	requestURL, err := buildStreamURL(shared.databaseURL, shared.path, shared.emulator, token, shared.auth.Kind)
	if err != nil {
		return streamOutcome{terminal: true, code: "invalid_arguments", message: err.Error()}
	}
	streamCtx, cancel := context.WithCancel(parent)
	defer cancel()
	request, err := http.NewRequestWithContext(streamCtx, "GET", requestURL, nil)
	if err != nil {
		return streamOutcome{terminal: true, code: "network_error", message: "request could not be constructed"}
	}
	request.Header.Set("Accept", "text/event-stream")
	request.Header.Set("Cache-Control", "no-cache")
	request.Header.Set("User-Agent", "firebase-tools-4d/"+agentVersion)
	if shared.auth.Kind == "serviceAccount" && token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		Proxy:                 proxyFunc(a.proxy),
	}
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.Response != nil {
				status := req.Response.StatusCode
				if status != 307 && status != 308 {
					return errors.New("redirect status is not allowed")
				}
			}
			if !allowedRedirectHost(req.URL.Hostname(), shared.emulator) {
				return errors.New("redirect host is not allowlisted")
			}
			return nil
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return classifyNetworkError(err, shared)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case 200:
	case 401:
		if shared.auth.Kind == "idToken" || shared.auth.Kind == "refreshToken" {
			_, err := shared.provider.token("revoked")
			if err != nil {
				return streamOutcome{terminal: true, code: "auth_failed", message: err.Error()}
			}
			return streamOutcome{refreshAuth: true}
		}
		return streamOutcome{refreshAuth: true}
	case 403:
		if shared.auth.Kind == "serviceAccount" {
			return streamOutcome{terminal: true, code: "permission_denied", message: "database rules denied service account access"}
		}
		if shared.auth.Kind == "idToken" && shared.auth.Refresh {
			_, err := shared.provider.token("revoked")
			if err != nil {
				return streamOutcome{terminal: true, code: "auth_failed", message: err.Error()}
			}
			return streamOutcome{refreshAuth: true}
		}
		return streamOutcome{terminal: true, code: "permission_denied", message: "database rules denied access"}
	case 400, 404:
		return streamOutcome{terminal: true, code: "firebase_error", message: fmt.Sprintf("upstream returned HTTP %d", response.StatusCode)}
	default:
		if response.StatusCode >= 500 {
			return streamOutcome{code: "network_error", message: fmt.Sprintf("upstream returned HTTP %d", response.StatusCode)}
		}
		return streamOutcome{terminal: true, code: "firebase_error", message: fmt.Sprintf("upstream returned HTTP %d", response.StatusCode)}
	}
	parser := newSSEParser(response.Body, 1024*1024, a.maxFrame)
	type parsedEvent struct {
		event sseEvent
		err   error
	}
	events := make(chan parsedEvent, 1)
	go func() {
		for {
			event, err := parser.Next()
			select {
			case events <- parsedEvent{event: event, err: err}:
			case <-streamCtx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	watchdog := time.NewTimer(90 * time.Second)
	defer watchdog.Stop()
	firstPut := false
	for {
		select {
		case <-parent.Done():
			return streamOutcome{code: "cancelled", message: "subscription stopped"}
		case <-watchdog.C:
			cancel()
			return streamOutcome{code: "network_error", message: "keep-alive watchdog expired"}
		case parsed := <-events:
			if !watchdog.Stop() {
				select {
				case <-watchdog.C:
				default:
				}
			}
			watchdog.Reset(90 * time.Second)
			if parsed.err != nil {
				if parsed.err == io.EOF {
					return streamOutcome{okFirstPut: firstPut, code: "network_error", message: "stream ended"}
				}
				if strings.Contains(parsed.err.Error(), "frame_too_large") {
					return streamOutcome{terminal: true, code: "frame_too_large", message: "realtime frame exceeds limit"}
				}
				return streamOutcome{okFirstPut: firstPut, code: "network_error", message: "stream read failed"}
			}
			event := parsed.event
			switch event.Event {
			case "keep-alive":
				continue
			case "cancel":
				return streamOutcome{terminal: true, code: "permission_denied", message: "upstream cancelled the subscription"}
			case "auth_revoked":
				return streamOutcome{refreshAuth: true}
			case "put", "patch":
				_, path, dataRaw, err := parseRealtimeEvent(event)
				if err != nil {
					return streamOutcome{terminal: true, code: "malformed_protocol", message: err.Error()}
				}
				if err := validateUpstreamPath(path); err != nil {
					return streamOutcome{terminal: true, code: "malformed_protocol", message: err.Error()}
				}
				data, err := decodeJSON(dataRaw)
				if err != nil {
					return streamOutcome{terminal: true, code: "malformed_protocol", message: "event data is not valid JSON"}
				}
				a.mu.Lock()
				if event.Event == "put" {
					shared.tree = putAt(shared.tree, path, data)
				} else {
					object, ok := data.(map[string]any)
					if !ok {
						a.mu.Unlock()
						return streamOutcome{terminal: true, code: "malformed_protocol", message: "patch data must be an object"}
					}
					updated, err := patchAt(shared.tree, path, object)
					if err != nil {
						a.mu.Unlock()
						return streamOutcome{terminal: true, code: "malformed_protocol", message: err.Error()}
					}
					shared.tree = updated
				}
				treeRaw, _ := json.Marshal(shared.tree)
				resync := !shared.running
				if resync {
					shared.running = true
					firstPut = true
				}
				subs := keysOfShared(shared)
				a.mu.Unlock()
				if resync {
					for _, sub := range subs {
						a.emitStatus(sub, "running", 0, time.Time{}, "", "")
					}
				}
				for _, sub := range subs {
					var value json.RawMessage
					omitted := false
					if sub.materialize {
						if len(treeRaw) <= a.maxFrame {
							value = treeRaw
						} else {
							omitted = true
						}
					}
					a.emitEvent(sub, event.Event, path, resync, dataRaw, value, omitted)
				}
			default:
				// Unknown event names are ignored and counted in diagnostics.
			}
		}
	}
}

func parseRealtimeEvent(event sseEvent) (json.RawMessage, string, json.RawMessage, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(event.Data), &object); err != nil {
		return nil, "", nil, errors.New("event data must be a JSON object")
	}
	if len(object) != 2 {
		return nil, "", nil, errors.New("event data must contain exactly path and data")
	}
	pathRaw, hasPath := object["path"]
	dataRaw, hasData := object["data"]
	if !hasPath || !hasData {
		return nil, "", nil, errors.New("event data must contain exactly path and data")
	}
	var path string
	if err := json.Unmarshal(pathRaw, &path); err != nil {
		return nil, "", nil, errors.New("event path must be text")
	}
	return dataRaw, path, dataRaw, nil
}

func keysOfShared(shared *sharedConnection) []*subscription {
	result := make([]*subscription, 0, len(shared.subscribers))
	for sub := range shared.subscribers {
		result = append(result, sub)
	}
	return result
}

func buildStreamURL(databaseURL, path string, emulator bool, token, authKind string) (string, error) {
	base, err := url.Parse(databaseURL)
	if err != nil {
		return "", errors.New("databaseURL is invalid")
	}
	segments := splitPath(path)
	rawBase := strings.TrimSuffix(base.EscapedPath(), "/")
	basePath := strings.TrimSuffix(base.Path, "/")
	rawSuffix := ""
	plainSuffix := ""
	for _, segment := range segments {
		rawSuffix += "/" + url.PathEscape(segment)
		plainSuffix += "/" + segment
	}
	base.Path = basePath + plainSuffix + ".json"
	base.RawPath = rawBase + rawSuffix + ".json"
	if authKind != "serviceAccount" && token != "" {
		query := base.Query()
		query.Set("auth", token)
		base.RawQuery = query.Encode()
	}
	return base.String(), nil
}

func allowedRedirectHost(host string, emulator bool) bool {
	host = strings.ToLower(host)
	if host == "127.0.0.1" || host == "localhost" || host == "::1" {
		return emulator
	}
	return strings.HasSuffix(host, ".firebaseio.com") || strings.HasSuffix(host, ".firebasedatabase.app")
}

func classifyNetworkError(err error, shared *sharedConnection) streamOutcome {
	if strings.Contains(err.Error(), "redirect") {
		return streamOutcome{terminal: true, code: "network_error", message: "redirect rejected: " + err.Error()}
	}
	return streamOutcome{code: "network_error", message: "network connection failed"}
}

func proxyFunc(proxy *proxyOptions) func(*http.Request) (*url.URL, error) {
	if proxy == nil || proxy.HTTPS == "" {
		return nil
	}
	parsed, err := url.Parse(proxy.HTTPS)
	if err != nil {
		return nil
	}
	return http.ProxyURL(parsed)
}

func backoffDelay(options reconnectOptions, attempt int) time.Duration {
	base := options.BaseDelayMs
	if base <= 0 {
		base = 1000
	}
	maxDelay := options.MaxDelayMs
	if maxDelay <= 0 {
		maxDelay = 60000
	}
	if attempt < 1 {
		attempt = 1
	}
	delay := base
	for i := 1; i < attempt && delay < maxDelay; i++ {
		delay *= 2
	}
	if delay > maxDelay {
		delay = maxDelay
	}
	if delay <= 0 {
		return 0
	}
	// Full jitter.
	return time.Duration(rand.Intn(delay+1)) * time.Millisecond
}

func isAbsolutePath(path string) bool {
	return strings.HasPrefix(path, "/") || (len(path) > 1 && path[1] == ':')
}

func sha256Hex(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}

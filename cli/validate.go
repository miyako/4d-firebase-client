package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	projectIDRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	instanceRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	appIDRe       = regexp.MustCompile(`^1:[0-9]+:(ios|android|web):[0-9a-f]+$`)
	subIDRe       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	functionRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,63}$`)
	extensionRe   = regexp.MustCompile(`^[a-z0-9-]+/[a-z0-9-]+(@[0-9]+\.[0-9]+\.[0-9]+)?$`)
	settingsValue = regexp.MustCompile(`^[A-Za-z0-9_ .!=<>|&()+-]+$`)
	percentRe     = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
)

func validateProjectID(value string) error {
	if !projectIDRe.MatchString(value) {
		return fmt.Errorf("project must match %s", projectIDRe.String())
	}
	return nil
}

func validateInstance(value string) error {
	if value == "" {
		return nil
	}
	if !instanceRe.MatchString(value) {
		return fmt.Errorf("instance must match %s", instanceRe.String())
	}
	return nil
}

func validatePath(path string, settings bool) error {
	if path == "" || path[0] != '/' {
		return errors.New("path must start with /")
	}
	if path == "/" {
		if settings {
			return errors.New("settings path must name a .read/.write setting")
		}
		return nil
	}
	if strings.HasSuffix(path, "/") {
		return errors.New("path must not have a trailing slash")
	}
	segments := strings.Split(path[1:], "/")
	if len(segments) > 32 {
		return errors.New("path depth exceeds 32")
	}
	for index, segment := range segments {
		if segment == "" {
			return errors.New("path contains an empty segment")
		}
		if !utf8.ValidString(segment) {
			return errors.New("path segment is not valid UTF-8")
		}
		if len([]byte(segment)) > 768 {
			return errors.New("path segment exceeds 768 bytes")
		}
		if segment == "." || segment == ".." || strings.Contains(segment, "\\") {
			return errors.New("path segment is forbidden")
		}
		if percentRe.MatchString(segment) {
			return errors.New("path segment contains percent-encoded input")
		}
		last := index == len(segments)-1
		dotSetting := settings && last && strings.HasPrefix(segment, ".")
		if dotSetting {
			if segment == "." || segment == ".." {
				return errors.New("path segment is forbidden")
			}
			if strings.ContainsAny(segment, "$#[]/") {
				return errors.New("path segment contains a forbidden character")
			}
			// A settings segment is still required to be a named setting.
			if len(segment) < 2 {
				return errors.New("settings path segment is empty")
			}
		} else if strings.ContainsAny(segment, ".$#[]/") {
			return errors.New("path segment contains a forbidden character")
		}
		for _, r := range segment {
			if r < 0x20 || r == 0x7f {
				return errors.New("path segment contains a control character")
			}
		}
	}
	if settings {
		last := segments[len(segments)-1]
		if !strings.HasPrefix(last, ".") {
			return errors.New("settings path must end in a .setting segment")
		}
	}
	return nil
}

func validateUpstreamPath(path string) error {
	if path == "" || path[0] != '/' {
		return errors.New("upstream path must start with /")
	}
	if path == "/" {
		return nil
	}
	segments := strings.Split(path[1:], "/")
	if len(segments) > 32 {
		return errors.New("upstream path depth exceeds 32")
	}
	for _, segment := range segments {
		if segment == "" {
			return errors.New("upstream path has an empty segment")
		}
		if !utf8.ValidString(segment) {
			return errors.New("upstream path is not valid UTF-8")
		}
		for _, r := range segment {
			if r < 0x20 || r == 0x7f {
				return errors.New("upstream path contains a control character")
			}
		}
	}
	return nil
}

func validateDatabaseURL(raw string, allowEmulator bool) (emulator bool, err error) {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return false, errors.New("databaseURL is not an absolute URL")
	}
	if u.User != nil {
		return false, errors.New("databaseURL must not contain userinfo")
	}
	if u.Fragment != "" {
		return false, errors.New("databaseURL must not contain a fragment")
	}
	if u.Scheme == "https" {
		host := strings.ToLower(u.Hostname())
		okHost := strings.HasSuffix(host, ".firebaseio.com") || strings.HasSuffix(host, ".firebasedatabase.app")
		if !okHost {
			return false, errors.New("databaseURL host is not a Firebase Realtime Database host")
		}
		if u.Port() != "" && u.Port() != "443" {
			return false, errors.New("databaseURL port must be absent or 443")
		}
		if u.RawQuery != "" {
			return false, errors.New("databaseURL must not contain a query")
		}
		if u.Path != "" && u.Path != "/" {
			return false, errors.New("databaseURL path must be empty or /")
		}
		return false, nil
	}
	if allowEmulator && u.Scheme == "http" {
		host := strings.ToLower(u.Hostname())
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			return false, errors.New("emulator host must be loopback")
		}
		if u.Port() == "" {
			return false, errors.New("emulator URL requires an explicit port")
		}
		if u.RawQuery != "" {
			values, err := url.ParseQuery(u.RawQuery)
			if err != nil || len(values) != 1 || len(values["ns"]) != 1 {
				return false, errors.New("emulator URL allows only a single ns query parameter")
			}
			if err := validateInstance(values["ns"][0]); err != nil {
				return false, err
			}
		}
		if u.Path != "" && u.Path != "/" {
			return false, errors.New("emulator URL path must be empty or /")
		}
		return true, nil
	}
	return false, errors.New("databaseURL must use https")
}

func validatePlatform(platform string, allowEmpty bool) error {
	if platform == "" && allowEmpty {
		return nil
	}
	switch platform {
	case "IOS", "ANDROID", "WEB":
		return nil
	}
	return errors.New("platform must be IOS, ANDROID or WEB")
}

func validateAppID(appID, platform string) error {
	match := appIDRe.FindStringSubmatch(appID)
	if match == nil {
		return errors.New("appId must match ^1:[0-9]+:(ios|android|web):[0-9a-f]+$")
	}
	if strings.ToLower(platform) != match[1] {
		return errors.New("appId platform segment must match platform")
	}
	return nil
}

func validateAccount(value string) error {
	if value == "" {
		return nil
	}
	if len([]byte(value)) > 254 {
		return errors.New("account exceeds 254 characters")
	}
	if strings.Count(value, "@") != 1 || strings.HasPrefix(value, "@") || strings.HasSuffix(value, "@") {
		return errors.New("account must contain a single @")
	}
	for _, r := range value {
		if r <= 0x20 || r == 0x7f {
			return errors.New("account contains a space or control character")
		}
	}
	return nil
}

func validateSubscriptionID(value string) error {
	if !subIDRe.MatchString(value) {
		return fmt.Errorf("subscription id must match %s", subIDRe.String())
	}
	return nil
}

func validatePositiveInt(value json.RawMessage, name string) (int64, error) {
	var n json.Number
	dec := json.NewDecoder(strings.NewReader(string(value)))
	dec.UseNumber()
	if err := dec.Decode(&n); err != nil {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	v, err := strconv.ParseInt(n.String(), 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return v, nil
}

func validateJSONKeys(raw json.RawMessage, depth int) error {
	if depth > 32 {
		return errors.New("JSON value depth exceeds 32")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return errors.New("value is not valid JSON")
	}
	var walk func(any, int) error
	walk = func(v any, d int) error {
		if d > 32 {
			return errors.New("JSON value depth exceeds 32")
		}
		switch typed := v.(type) {
		case map[string]any:
			for key, child := range typed {
				if err := validateKey(key); err != nil {
					return err
				}
				if err := walk(child, d+1); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range typed {
				if err := walk(child, d+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(value, depth)
}

func validateKey(key string) error {
	if key == "" {
		return errors.New("object key must not be empty")
	}
	if len([]byte(key)) > 768 {
		return errors.New("object key exceeds 768 bytes")
	}
	if percentRe.MatchString(key) {
		return errors.New("object key contains percent-encoded input")
	}
	if strings.ContainsAny(key, ".$#[]/\\") || key == "." || key == ".." {
		return errors.New("object key contains a forbidden character")
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f {
			return errors.New("object key contains a control character")
		}
	}
	return nil
}

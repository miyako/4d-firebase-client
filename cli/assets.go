package main

import (
	_ "embed"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed asset-lock.json
var assetLockBytes []byte

type assetLockFile struct {
	Upstream string `json:"upstream"`
	Version  string `json:"version"`
	Commit   string `json:"commit"`
	Assets   map[string]struct {
		Name   string `json:"name"`
		URL    string `json:"url"`
		SHA256 string `json:"sha256"`
		Bytes  int64  `json:"bytes"`
	} `json:"assets"`
}

func loadAssetLock() (assetLockFile, error) {
	var lock assetLockFile
	if err := json.Unmarshal(assetLockBytes, &lock); err != nil {
		return lock, err
	}
	return lock, nil
}

func upstreamVersion() string {
	lock, err := loadAssetLock()
	if err != nil {
		return ""
	}
	return lock.Version
}

func upstreamPath() (string, error) {
	if override := testUpstreamOverride(); override != "" {
		return override, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return "", err
	}
	name := "firebase"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(executable), name)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("upstream executable is missing beside the agent: %s", path)
	}
	return path, nil
}

func verifyUpstream() (string, error) {
	path, err := upstreamPath()
	if err != nil {
		return "", errors.New("missing_executable")
	}
	if testSkipHash() {
		return path, nil
	}
	lock, err := loadAssetLock()
	if err != nil {
		return "", errors.New("asset_mismatch")
	}
	key := "macos"
	if runtime.GOOS == "windows" {
		key = "windows"
	}
	expected := lock.Assets[key].SHA256
	if expected == "" {
		return "", errors.New("asset_mismatch")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("missing_executable")
	}
	defer file.Close()
	hash := sha256.New()
	buffer := make([]byte, 1024*1024)
	for {
		n, readErr := file.Read(buffer)
		if n > 0 {
			hash.Write(buffer[:n])
		}
		if readErr != nil {
			break
		}
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return "", errors.New("asset_mismatch")
	}
	return path, nil
}

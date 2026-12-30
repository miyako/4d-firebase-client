package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func childEnvironment(options requestOptions, profile string) []string {
	env := map[string]string{}
	for _, name := range []string{"SystemRoot", "WINDIR", "TEMP", "TMP", "LANG", "LC_ALL"} {
		if value, ok := os.LookupEnv(name); ok {
			env[name] = value
		}
	}
	env["HOME"] = profile
	env["XDG_CONFIG_HOME"] = filepath.Join(profile, "config")
	env["XDG_CACHE_HOME"] = filepath.Join(profile, "cache")
	env["CI"] = "true"
	env["NO_COLOR"] = "1"
	env["FORCE_COLOR"] = "0"
	if runtime.GOOS == "windows" {
		env["USERPROFILE"] = profile
		env["APPDATA"] = filepath.Join(profile, "AppData", "Roaming")
		env["LOCALAPPDATA"] = filepath.Join(profile, "AppData", "Local")
		env["PATH"] = `C:\Windows\System32;C:\Windows`
	} else {
		env["PATH"] = "/usr/bin:/bin:/usr/sbin:/sbin"
	}
	if options.CredentialsFile != "" {
		env["GOOGLE_APPLICATION_CREDENTIALS"] = options.CredentialsFile
	}
	if options.Proxy != nil {
		if options.Proxy.HTTPS != "" {
			env["HTTPS_PROXY"] = options.Proxy.HTTPS
		}
		if options.Proxy.HTTP != "" {
			env["HTTP_PROXY"] = options.Proxy.HTTP
		}
		if options.Proxy.NoProxy != "" {
			env["NO_PROXY"] = options.Proxy.NoProxy
		}
	}
	// FIREBASE_TOKEN is deliberately never added from the inherited environment.
	result := make([]string, 0, len(env))
	for key, value := range env {
		result = append(result, key+"="+value)
	}
	return result
}

func ensureProfile(profile string) error {
	if profile == "" {
		return nil
	}
	directories := []string{
		profile,
		filepath.Join(profile, "config"),
		filepath.Join(profile, "cache"),
	}
	if runtime.GOOS == "windows" {
		directories = append(directories,
			filepath.Join(profile, "AppData", "Roaming"),
			filepath.Join(profile, "AppData", "Local"))
	}
	for _, directory := range directories {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func hasFirebaseToken() bool {
	value, ok := os.LookupEnv("FIREBASE_TOKEN")
	return ok && strings.TrimSpace(value) != ""
}

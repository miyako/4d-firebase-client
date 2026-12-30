//go:build testhooks

package main

import "os"

func testUpstreamOverride() string { return os.Getenv("FIREBASE_AGENT_TEST_UPSTREAM") }
func testSkipHash() bool           { return os.Getenv("FIREBASE_AGENT_TEST_SKIP_HASH") == "1" }

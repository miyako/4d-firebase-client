//go:build !testhooks

package main

func testUpstreamOverride() string { return "" }
func testSkipHash() bool           { return false }

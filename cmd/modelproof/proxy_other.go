//go:build !windows

package main

// useSystemProxy: elsewhere HTTPS_PROXY / HTTP_PROXY already apply.
func useSystemProxy() string { return "" }

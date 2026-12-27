//go:build !dev

package main

func startFrontend() (func(), error) { return func() {}, nil }

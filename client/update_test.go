package main

import "testing"

func TestStableUpdates(t *testing.T) {
	for v, want := range map[string]bool{"0.1.0": false, "0.0.9": false, "0.1.1": true, "0.10.0": true, "1.0.0": true, "1.2.0-rc1": false, "1.2.3/../x": false} {
		if newer(v, "0.1.0") != want {
			t.Fatal(v)
		}
	}
}

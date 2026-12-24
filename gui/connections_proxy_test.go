package main

import "testing"

func TestConnectionsSnapshotReportsProxyMode(t *testing.T) {
	old := dpProxy.Load()
	t.Cleanup(func() { dpProxy.Store(old) })
	app := &App{}
	for _, want := range []bool{false, true} {
		dpProxy.Store(want)
		if got := app.connectionsSnapshot().ProxyMode; got != want {
			t.Fatalf("proxy mode = %v, want %v", got, want)
		}
	}
}

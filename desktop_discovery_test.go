package main

import (
	"testing"

	"soryvu/internal/lan"
)

func TestDesktopDiscoveryIgnoresStaleResultsAfterRoleChange(t *testing.T) {
	a := newApp()
	a.searching.Set(true)
	oldID := a.searchID

	// Role changed to host while discovery was still in flight.
	a.h = lan.New()
	a.clearSearch()

	a.finishSearchLAN(oldID, []lan.Candidate{{IP: "192.168.1.50", Pin: "abcdef0123456789abcdef01"}}, nil)
	if len(*a.searchResults.Peek()) != 0 {
		t.Fatal("stale search results must be ignored after role switch")
	}

	// Normal discovery result populates candidates cleanly when idle.
	a.h = nil
	a.searching.Set(true)
	a.finishSearchLAN(a.searchID, []lan.Candidate{
		{IP: "192.168.1.50", Pin: "abcdef0123456789abcdef01"},
		{IP: "192.168.1.51", Pin: "11223344556677889900aabb"},
	}, nil)
	if got := len(*a.searchResults.Peek()); got != 2 {
		t.Fatalf("expected 2 candidates, got %d", got)
	}
	if a.searching.Peek() {
		t.Fatal("expected searching=false after finishSearchLAN")
	}
}

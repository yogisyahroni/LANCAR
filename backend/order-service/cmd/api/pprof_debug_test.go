package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPprofListenAddrOnlyLoopback(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"", false},
		{"   ", false},
		{"127.0.0.1:6060", true},
		{"localhost:6060", true},
		{"[::1]:6060", true},
		{":6060", false},
		{"0.0.0.0:6060", false},
		{"192.0.2.10:6060", false},
		{"127.0.0.1", false},
		{"127.0.0.1:abc", false},
		{"127.0.0.1:70000", false},
	}
	for _, tc := range cases {
		if _, got := pprofListenAddr(tc.raw); got != tc.want {
			t.Errorf("pprofListenAddr(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestStartPprofServerDisabledByDefault(t *testing.T) {
	if srv := startPprofServer(""); srv != nil {
		t.Fatal("pprof listener started with empty PPROF_ADDR")
	}
	if srv := startPprofServer("0.0.0.0:6060"); srv != nil {
		t.Fatal("pprof listener started on a public bind address")
	}
	if srv := startPprofServer(":6060"); srv != nil {
		t.Fatal("pprof listener started on a wildcard bind address")
	}
}

func TestPprofMuxServesIndex(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	rec := httptest.NewRecorder()
	pprofMux().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pprof index status = %d, want 200", rec.Code)
	}
}

func TestStartPprofServerServesLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	srv := startPprofServer(addr)
	if srv == nil {
		t.Fatalf("startPprofServer(%q) returned nil", addr)
	}
	defer shutdownPprofServer(srv)
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + addr + "/debug/pprof/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close pprof response body: %v", err)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pprof index status = %d, want 200", resp.StatusCode)
	}
}

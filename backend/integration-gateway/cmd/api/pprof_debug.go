package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"strconv"
	"strings"
	"time"
)

// pprofListenAddr accepts PPROF_ADDR only when it is an explicit loopback
// host:port. Empty, wildcard, or public addresses are rejected so pprof is
// never exposed by default.
func pprofListenAddr(raw string) (string, bool) {
	addr := strings.TrimSpace(raw)
	if addr == "" {
		return "", false
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return "", false
	}
	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return "", false
	}
	if host == "localhost" {
		return addr, true
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", false
	}
	return addr, true
}

func pprofMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}

// startPprofServer starts the opt-in debug listener on its own port and mux.
// It returns nil when PPROF_ADDR is unset, not a loopback address, or cannot
// bind. Callers must pass the returned server to shutdownPprofServer.
func startPprofServer(rawAddr string) *http.Server {
	addr, ok := pprofListenAddr(rawAddr)
	if !ok {
		if strings.TrimSpace(rawAddr) != "" {
			log.Printf("PPROF_ADDR rejected: expected explicit loopback host:port, got %q", rawAddr)
		}
		return nil
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("pprof debug listener disabled: %v", err)
		return nil
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           pprofMux(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("pprof debug listener stopped: %v", err)
		}
	}()
	log.Printf("pprof debug listener enabled on %s", addr)
	return srv
}

func shutdownPprofServer(srv *http.Server) {
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

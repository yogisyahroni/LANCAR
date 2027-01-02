package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"tembus/order-service/internal/mtls"
	"time"

	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

// phaseServe mirrors the matching span of the original straight-line main.
func (a *app) phaseServe() {
	// Server
	a.port = os.Getenv("ORDER_PORT")
	if a.port == "" {
		a.port = "8083"
	}

	a.handler = a.transactionLoadShedder.Wrap(a.mux)

	// Optional mTLS listener for internal service-to-service traffic (SEC-2026-103).
	if mtlsPort := os.Getenv("ORDER_MTLS_PORT"); mtlsPort != "" {
		certDir := os.Getenv("MTLS_CERT_DIR")
		if certDir == "" {
			certDir = "/certs"
		}
		serverCert := filepath.Join(certDir, "order-service.crt")
		tlsCfg, err := mtls.ServerConfig(serverCert, filepath.Join(certDir, "order-service.key"), filepath.Join(certDir, "ca.crt"))
		if err != nil {
			log.Fatal("mTLS config failed: ", err)
		}
		if expires, err := mtls.NotAfter(serverCert); err == nil {
			log.Printf("mTLS cert expires %s (%.0f days)", expires.Format(time.RFC3339), time.Until(expires).Hours()/24)
		}
		go func() {
			srv := &http.Server{Addr: ":" + mtlsPort, Handler: logMTLSClient(a.handler), TLSConfig: tlsCfg}
			log.Printf("Order service mTLS listener on port %s", mtlsPort)
			if err := srv.ListenAndServeTLS("", ""); err != nil {
				log.Fatal("mTLS server failed: ", err)
			}
		}()
	}

	pprofSrv := startPprofServer(os.Getenv("PPROF_ADDR"))

	log.Printf("Order service starting on port %s", a.port)
	if err := http.ListenAndServe(":"+a.port, a.handler); err != nil {
		shutdownPprofServer(pprofSrv)
		log.Fatal("Server failed:", err)
	}
	shutdownPprofServer(pprofSrv)

}

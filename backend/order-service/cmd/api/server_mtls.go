package main

import (
	"log"
	"net/http"

	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

// logMTLSClient records which service presented a client certificate.
func logMTLSClient(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
			log.Printf("mtls %s %s client=%s", r.Method, r.URL.Path, r.TLS.PeerCertificates[0].Subject.CommonName)
		}
		next.ServeHTTP(w, r)
	})
}

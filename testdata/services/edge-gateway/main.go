package main

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
)

func main() {
	pool := x509.NewCertPool()
	cert := &x509.Certificate{}
	parent := &x509.Certificate{}

	if err := cert.CheckSignatureFrom(parent); err != nil {
		fmt.Println("sig check:", err)
	}
	pool.AddCert(cert)

	srv := &http.Server{
		Addr: ":8443",
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionSSL30,
		},
	}

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		ch := w.(http.CloseNotifier).CloseNotify()
		<-ch
	})

	fmt.Println("edge listening", srv.Addr)
}

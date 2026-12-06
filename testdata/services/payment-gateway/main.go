package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"fmt"
	"io/ioutil"
)

func main() {
	cfg := &tls.Config{
		MinVersion: tls.VersionSSL30,
	}

	key, err := rsa.GenerateMultiPrimeKey(rand.Reader, 3, 2048)
	if err != nil {
		panic(err)
	}

	data, err := ioutil.ReadFile("config/payment.yaml")
	if err != nil {
		panic(err)
	}

	fmt.Printf("min=%v keybits=%d bytes=%d\n", cfg.MinVersion, key.N.BitLen(), len(data))
}

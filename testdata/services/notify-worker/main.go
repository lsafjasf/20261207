package main

import (
	"bytes"
	"fmt"
	"net/http"
)

type notifyHandler struct{}

func (notifyHandler) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	ch := w.(http.CloseNotifier).CloseNotify()
	header := bytes.Title([]byte("dispatch summary"))

	select {
	case <-ch:
		fmt.Fprintln(w, "client gone")
	default:
		fmt.Fprintf(w, "%s\n", header)
	}
}

func main() {
	http.ListenAndServe(":8082", notifyHandler{})
}

package mocksource

// Revision is the current template revision served by the mock source.
const Revision = "2026.12.0"

// Templates maps a template name to its text/template body. The bodies use
// only the Go 1.24 standard library so generated services stay dependency
// free and consistent with the go.mod directive.
var Templates = map[string]string{
	"go.mod": `module {{.Module}}

go {{.GoVersion}}
`,
	"main.go": `// {{.ServiceName}} is a Go 1.24 standard-library HTTP service skeleton.
package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"status\":\"ok\"}"))
	})

	addr := os.Getenv("{{.EnvPrefix}}ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("{{.ServiceName}} listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
`,
	"config.yaml": `service: {{.ServiceName}}
go_version: "{{.GoVersion}}"
http:
  addr: ":8080"
  read_timeout: 5s
  write_timeout: 10s
`,
	"openapi.yaml": `openapi: 3.1.0
info:
  title: {{.ServiceName}}
  version: 0.1.0
paths:
  /healthz:
    get:
      summary: Liveness probe
      responses:
        "200":
          description: Service is healthy
`,
}

// TemplateNames returns the sorted template catalog.
func TemplateNames() []string {
	names := make([]string, 0, len(Templates))
	for name := range Templates {
		names = append(names, name)
	}
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}
	return names
}

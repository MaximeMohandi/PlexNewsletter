// Faux services pour voir l'interface sans toucher aux vrais : go run ./cmd/fake
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/MaximeMohandi/PlexNewsletter/internal/fake"
)

func main() {
	log.Print("faux services sur http://127.0.0.1:8788, clé ", fake.Key)
	log.Fatal(http.ListenAndServe("127.0.0.1:8788", fake.New(time.Now())))
}

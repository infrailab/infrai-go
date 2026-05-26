// Example: fiber_app — same pattern as echo_app but using middleware/fiber.
// We avoid pulling in fasthttp/fiber as a hard SDK dep; this example shows
// how a fiber user would wire the infrai middlewares through fiber's
// adaptor.HTTPMiddleware, with the same handler shape running on net/http.
//
//	INFRAI_WEBHOOK_SECRET=whsec_xxx go run ./examples/fiber_app
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	mw "github.com/infrailab/infrai-go/middleware/fiber"
	stdmw "github.com/infrailab/infrai-go/middleware/stdlib"
)

func main() {
	secret := os.Getenv("INFRAI_WEBHOOK_SECRET")
	if secret == "" {
		secret = "whsec_dev"
	}

	mux := http.NewServeMux()
	mux.Handle("/hook", mw.VerifyWebhook(secret, 5*time.Minute)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ev := stdmw.WebhookEventFromContext(r.Context())
			fmt.Printf("[fiber-style] event %s type=%s\n", ev.ID, ev.Type)
			w.WriteHeader(http.StatusNoContent)
		})))

	addr := ":8082"
	fmt.Println("Listening on", addr)
	log.Fatal(http.ListenAndServe(addr, mw.RequestID()(mux)))
}

// Example: echo_app — minimal HTTP service with the Infrai webhook + request-id
// middleware. This example uses stdlib http only; for echo specifically, wrap
// with echo's `echo.WrapMiddleware(...)`.
//
//	INFRAI_WEBHOOK_SECRET=whsec_xxx go run ./examples/echo_app
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	mw "github.com/infrailab/infrai-go/middleware/echo"
	stdmw "github.com/infrailab/infrai-go/middleware/stdlib"
)

func main() {
	secret := os.Getenv("INFRAI_WEBHOOK_SECRET")
	if secret == "" {
		secret = "whsec_dev"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "ok rid=%s\n", stdmw.RequestIDFromContext(r.Context()))
	})
	mux.Handle("/hook", mw.VerifyWebhook(secret, 5*time.Minute)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ev := stdmw.WebhookEventFromContext(r.Context())
			fmt.Printf("event %s type=%s\n", ev.ID, ev.Type)
			w.WriteHeader(http.StatusNoContent)
		})))

	stack := mw.RequestID()(mw.Recoverer(nil)(mux))

	addr := ":8081"
	fmt.Println("Listening on", addr)
	log.Fatal(http.ListenAndServe(addr, stack))
}

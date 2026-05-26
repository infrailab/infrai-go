// Example: webhook_handler — verify an inbound Infrai webhook with the stdlib
// middleware and dispatch by event type.
//
//	INFRAI_WEBHOOK_SECRET=whsec_xxx go run ./examples/webhook_handler
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	mw "github.com/infrailab/infrai-go/middleware/stdlib"
)

func main() {
	secret := os.Getenv("INFRAI_WEBHOOK_SECRET")
	if secret == "" {
		log.Fatal("set INFRAI_WEBHOOK_SECRET")
	}

	mux := http.NewServeMux()
	mux.Handle("/webhook", mw.VerifyWebhook(secret, 5*time.Minute)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ev := mw.WebhookEventFromContext(r.Context())
			fmt.Printf("Got event %s [type=%s]\n", ev.ID, ev.Type)
			switch ev.Type {
			case "ai.chat.done":
				fmt.Printf("  model=%v\n", ev.Data["model"])
			case "billing.topup.succeeded":
				fmt.Printf("  amount=%v\n", ev.Data["amount"])
			}
			w.WriteHeader(http.StatusNoContent)
		})))

	addr := ":8080"
	fmt.Println("Listening on", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

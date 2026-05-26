// Example: byok_setup — register a customer-owned vendor key and route AI
// calls through it. The key stays server-side; the SDK only stores a label.
//
//	go run ./examples/byok_setup
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/byok"
)

func main() {
	apiKey := os.Getenv("INFRAI_API_KEY")
	vendorKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" || vendorKey == "" {
		log.Fatal("set INFRAI_API_KEY and OPENAI_API_KEY")
	}
	c := infrai.New(infrai.WithAPIKey(apiKey))

	// Register the vendor key server-side so subsequent ai.chat calls bypass
	// the platform pool for billing but still flow through infrai for
	// observability and retries.
	if err := byok.ServerRegister(context.Background(), c.Transport(), byok.Key{
		Provider: byok.ProviderOpenAI,
		Secret:   vendorKey,
	}); err != nil {
		log.Fatalf("byok register: %v", err)
	}
	fmt.Println("BYOK key registered. Subsequent OpenAI-backed calls will use this key.")
}

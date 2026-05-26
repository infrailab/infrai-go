// Example: basic_chat — synchronous AI chat completion.
//
//	go run ./examples/basic_chat
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/modules/ai"
)

func main() {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		log.Fatal("set INFRAI_API_KEY first")
	}
	c := infrai.New(
		infrai.WithAPIKey(key),
		infrai.WithTimeout(30*time.Second),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	res, err := c.AI().Chat(ctx, &ai.ChatRequest{
		Messages: []ai.ChatMessage{
			{Role: "user", Content: "Why is the sky blue? Reply in one sentence."},
		},
		Quality: "balanced",
	})
	if err != nil {
		if ie, ok := infrai.AsInfraiError(err); ok {
			log.Fatalf("infrai error %s: %s", ie.Code(), ie.Error())
		}
		log.Fatalf("transport error: %v", err)
	}
	if res.Data == nil {
		log.Fatal("empty response data")
	}
	fmt.Println("Answer:", res.Data.Content)
	if res.Metadata != nil {
		fmt.Printf("Cost: $%.6f  request_id=%s\n", res.Metadata.CostUSD, res.Metadata.RequestID)
	}
}

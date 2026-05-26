// Example: stream_chat — streaming AI chat over SSE, delivered as a channel.
//
//	go run ./examples/stream_chat
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/modules/ai"
)

func main() {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		log.Fatal("set INFRAI_API_KEY first")
	}
	c := infrai.New(infrai.WithAPIKey(key))

	ctx := context.Background()
	chunks, errs := c.AI().ChatStream(ctx, &ai.ChatRequest{
		Messages: "Tell me a 50-word story about a curious raccoon.",
		Quality:  "balanced",
	})

	for ch := range chunks {
		fmt.Print(ch.Delta)
		if ch.FinishReason != "" {
			fmt.Printf("\n[finish: %s, model: %s]\n", ch.FinishReason, ch.Model)
		}
	}
	if err := <-errs; err != nil {
		log.Fatalf("stream error: %v", err)
	}
}

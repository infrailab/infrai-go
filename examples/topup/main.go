// Example: topup — start a USD top-up checkout and print the URL.
//
//	go run ./examples/topup 25
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/modules/account"
)

func main() {
	amount := 10.0
	if len(os.Args) > 1 {
		if v, err := strconv.ParseFloat(os.Args[1], 64); err == nil {
			amount = v
		}
	}
	c := infrai.New(infrai.WithAPIKey(os.Getenv("INFRAI_API_KEY")))
	res, err := c.Account().Topup(context.Background(), &account.TopupRequest{
		Amount: amount, Currency: "USD",
	})
	if err != nil {
		log.Fatal(err)
	}
	if res.Data == nil {
		log.Fatal("empty topup response")
	}
	fmt.Printf("Open this URL to complete payment:\n  %s\n", res.Data.CheckoutURL)
	fmt.Printf("Topup id: %s\n", res.Data.TopupID)
}

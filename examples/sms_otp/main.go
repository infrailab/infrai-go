// Example: sms_otp — send a one-time password and verify it.
//
//	go run ./examples/sms_otp +15551234567
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/modules/sms"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: sms_otp <phone>")
	}
	to := os.Args[1]
	c := infrai.New(infrai.WithAPIKey(os.Getenv("INFRAI_API_KEY")))

	ctx := context.Background()
	res, err := c.SMS().OTP(ctx, &sms.OTPRequest{To: to, Length: 6, TTLSec: 300})
	if err != nil {
		log.Fatalf("otp send: %v", err)
	}
	if res.Data == nil {
		log.Fatal("empty otp response")
	}
	fmt.Printf("OTP dispatched. verification_id=%s\n", res.Data.VerificationID)
	fmt.Print("Enter the 6-digit code: ")
	var code string
	if _, err := fmt.Scanln(&code); err != nil {
		log.Fatal(err)
	}
	ok, err := c.SMS().Verify(ctx, res.Data.VerificationID, code)
	if err != nil {
		log.Fatalf("verify: %v", err)
	}
	if ok {
		fmt.Println("Code accepted.")
	} else {
		fmt.Println("Code rejected.")
	}
}

// Example: pdf_generate — render HTML to a PDF and print the resulting URL.
//
//	go run ./examples/pdf_generate
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/modules/pdf"
)

const tpl = `<!doctype html>
<html><body style="font-family:sans-serif">
  <h1>Hello, Infrai PDF</h1>
  <p>Generated at runtime via the Go SDK.</p>
</body></html>`

func main() {
	c := infrai.New(infrai.WithAPIKey(os.Getenv("INFRAI_API_KEY")))
	res, err := c.PDF().Generate(context.Background(), &pdf.GenerateRequest{
		HTML:     tpl,
		PageSize: "A4",
	})
	if err != nil {
		log.Fatal(err)
	}
	if res.Data == nil {
		log.Fatal("empty pdf response")
	}
	fmt.Printf("PDF URL: %s (%d pages)\n", res.Data.PDFURL, res.Data.Pages)
}

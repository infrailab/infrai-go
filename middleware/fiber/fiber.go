// Package fiber provides Infrai middleware adapters for gofiber/fiber.
//
// fiber uses fasthttp under the hood, so true zero-cost integration requires
// pulling in fiber/adaptor. To avoid forcing that heavyweight dependency on
// SDK users who don't actually use fiber, we expose the same net/http handlers
// as stdlib — wrap them at the fiber side via:
//
//	import (
//	    fiberfw "github.com/gofiber/fiber/v2"
//	    "github.com/gofiber/fiber/v2/middleware/adaptor"
//	    "github.com/infrailab/infrai-go/middleware/fiber"
//	)
//
//	app := fiberfw.New()
//	app.Use(adaptor.HTTPMiddleware(fiber.VerifyWebhook("whsec", 5*time.Minute)))
//
// Same call shape as middleware/echo and middleware/stdlib.
package fiber

import (
	"net/http"
	"time"

	"github.com/infrailab/infrai-go/middleware/stdlib"
)

// VerifyWebhook re-exports stdlib.VerifyWebhook.
func VerifyWebhook(secret string, tolerance time.Duration) func(http.Handler) http.Handler {
	return stdlib.VerifyWebhook(secret, tolerance)
}

// RequestID re-exports stdlib.RequestID.
func RequestID() func(http.Handler) http.Handler { return stdlib.RequestID() }

// Recoverer re-exports stdlib.Recoverer.
func Recoverer(onPanic func(err any)) func(http.Handler) http.Handler {
	return stdlib.Recoverer(onPanic)
}

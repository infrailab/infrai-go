// Package echo provides Infrai middleware adapters for github.com/labstack/echo.
//
// We intentionally do NOT vendor a hard dependency on labstack/echo so this
// package stays compatible with both echo/v4 and any user-side fork. Instead,
// we expose the underlying net/http middleware (which echo wraps natively via
// echo.WrapMiddleware / echo.WrapHandler):
//
//	import (
//	    echofw "github.com/labstack/echo/v4"
//	    "github.com/infrailab/infrai-go/middleware/echo"
//	)
//
//	e := echofw.New()
//	e.Use(echofw.WrapMiddleware(echo.VerifyWebhook("whsec_x", 5*time.Minute)))
//	e.POST("/hook", func(c echofw.Context) error { ... })
//
// The functions below mirror middleware/stdlib so users get identical semantics
// (signature verification, request-id propagation, panic recovery) regardless
// of framework choice.
package echo

import (
	"net/http"
	"time"

	"github.com/infrailab/infrai-go/middleware/stdlib"
)

// VerifyWebhook is a thin re-export of stdlib.VerifyWebhook for echo users.
func VerifyWebhook(secret string, tolerance time.Duration) func(http.Handler) http.Handler {
	return stdlib.VerifyWebhook(secret, tolerance)
}

// RequestID is a thin re-export of stdlib.RequestID.
func RequestID() func(http.Handler) http.Handler { return stdlib.RequestID() }

// Recoverer is a thin re-export of stdlib.Recoverer.
func Recoverer(onPanic func(err any)) func(http.Handler) http.Handler {
	return stdlib.Recoverer(onPanic)
}

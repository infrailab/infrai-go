// Package gin provides Infrai middleware adapters for gin-gonic/gin.
//
// Gin already understands plain net/http middleware via gin.WrapH and a tiny
// adapter pattern, so we re-export the canonical stdlib middlewares to avoid
// pulling gin into go.mod.
//
//	import (
//	    "github.com/gin-gonic/gin"
//	    inframw "github.com/infrailab/infrai-go/middleware/gin"
//	)
//
//	r := gin.Default()
//	r.POST("/hook", gin.WrapH(inframw.VerifyWebhook("whsec", 5*time.Minute)(myHandler)))
package gin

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

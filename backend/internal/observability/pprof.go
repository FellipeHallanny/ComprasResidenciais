package observability

import (
	"log/slog"
	"net/http/pprof"

	"github.com/gin-gonic/gin"
)

// RegisterPprofRoutes monta os endpoints de diagnóstico e profiling pprof no Gin,
// protegidos obrigatoriamente por Autenticação Básica (Basic Auth) para prevenir DoS e vazamento de memória.
func RegisterPprofRoutes(r *gin.Engine, user, password string) {
	slog.Info("observability: habilitando endpoints protegidos de pprof", "path", "/debug/pprof")

	// Grupo com Basic Auth obrigatório
	group := r.Group("/debug/pprof", gin.BasicAuth(gin.Accounts{
		user: password,
	}))

	group.GET("/", gin.WrapF(pprof.Index))
	group.GET("/cmdline", gin.WrapF(pprof.Cmdline))
	group.GET("/profile", gin.WrapF(pprof.Profile))
	group.POST("/symbol", gin.WrapF(pprof.Symbol))
	group.GET("/symbol", gin.WrapF(pprof.Symbol))
	group.GET("/trace", gin.WrapF(pprof.Trace))
	group.GET("/allocs", gin.WrapH(pprof.Handler("allocs")))
	group.GET("/block", gin.WrapH(pprof.Handler("block")))
	group.GET("/goroutine", gin.WrapH(pprof.Handler("goroutine")))
	group.GET("/heap", gin.WrapH(pprof.Handler("heap")))
	group.GET("/mutex", gin.WrapH(pprof.Handler("mutex")))
	group.GET("/threadcreate", gin.WrapH(pprof.Handler("threadcreate")))

	// Go 1.27+: Suporte a goroutineleak profile
	group.GET("/goroutineleak", gin.WrapH(pprof.Handler("goroutineleak")))
}

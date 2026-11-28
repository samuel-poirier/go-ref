package app

import (
	"fmt"
	"net/http"

	httpSwagger "github.com/swaggo/http-swagger/v2"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/samuel-poirier/go-ref/publisher/internal/api/health"
	"github.com/samuel-poirier/go-ref/publisher/internal/api/hello"
	"github.com/samuel-poirier/go-ref/shared/middleware"
)

func (a *App) loadRoutes() (http.Handler, error) {
	// Create a new router
	router := http.NewServeMux()

	helloHandler := hello.NewHandler(a.publisher)
	healthHandler := health.NewHandler()

	v1 := http.NewServeMux()
	v1.HandleFunc("GET /api/v1/hello", helloHandler.HelloWorld)
	v1.HandleFunc("GET /api/v1/hc", healthHandler.HealthCheck)

	swaggerEndpoints := http.NewServeMux()
	swaggerHandler := httpSwagger.Handler(
		httpSwagger.URL(fmt.Sprintf("http://%s%s/swagger/doc.json", a.config.Hostname, a.config.Addr)),
	)
	swaggerEndpoints.HandleFunc("GET /swagger/{path}", swaggerHandler)
	swaggerEndpoints.HandleFunc("GET /swagger/", swaggerHandler)
	swaggerEndpoints.HandleFunc("GET /swagger", swaggerHandler)

	router.Handle("/api/v1/", v1)
	router.Handle("/swagger/", swaggerEndpoints)

	// Create a middleware chain from the Chain function of the
	// middleware package
	chain := middleware.Chain(
		middleware.Logging(),
	)

	// Wrap with OpenTelemetry HTTP instrumentation
	instrumentedHandler := otelhttp.NewHandler(
		chain(router),
		"publisher-http-server",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			return fmt.Sprintf("%s %s", r.Method, r.URL.Path)
		}),
	)

	return instrumentedHandler, nil
}

package httpserver

import (
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"
)

// New builds the Fiber application. Existing domain handlers are temporarily
// adapted from net/http so the transport migration does not change API semantics.
func New(api http.Handler, frontend http.Handler) *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:               "Inspector",
		ReadTimeout:           30 * time.Second,
		WriteTimeout:          30 * time.Second,
		IdleTimeout:           60 * time.Second,
		DisableStartupMessage: true,
		BodyLimit:             16 * 1024 * 1024,
	})
	app.Use(recover.New())
	app.Use(requestid.New())
	app.Use(logger.New())
	app.Use(compress.New())
	app.All("/api/*", adaptor.HTTPHandler(api))
	app.All("*", adaptor.HTTPHandler(frontend))
	return app
}

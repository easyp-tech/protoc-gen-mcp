// Command 12_cloud_ops_mcp runs a large multi-service CloudOps fleet control
// plane MCP server (44 tools across 6 services, 9 resources, 6 prompts) over
// either stdio or stateless Streamable HTTP protected by OAuth 2.1 / JWKS.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/store"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	transport := flag.String("transport", "stdio", "MCP transport: stdio or http")
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address when -transport=http")
	demoAuth := flag.Bool("demo-auth", false, "Enable loopback-only fixture bearer tokens (demo-viewer, demo-operator, demo-sre-admin)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st := store.NewSeeded()
	server, err := newCloudOpsServer(ctx, st)
	if err != nil {
		log.Fatalf("create cloudops MCP server: %v", err)
	}

	switch *transport {
	case "stdio":
		if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil && !errors.Is(err, context.Canceled) {
			log.Fatalf("stdio server error: %v", err)
		}
	case "http":
		if *demoAuth && !isLoopbackAddr(*addr) {
			log.Fatalf("refusing -demo-auth on non-loopback address %q", *addr)
		}
		var verifier auth.TokenVerifier
		if *demoAuth {
			verifier = demoTokenVerifier
		}
		handler, err := newCloudOpsHTTPHandler(server, verifier)
		if err != nil {
			log.Fatalf("create HTTP handler: %v", err)
		}
		httpServer := &http.Server{
			Addr:              *addr,
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
		}
		go func() {
			<-ctx.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = httpServer.Shutdown(shutdownCtx)
		}()
		log.Printf("cloudops-mcp listening on http://%s/mcp (demo-auth=%v)", *addr, *demoAuth)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	default:
		fmt.Fprintf(os.Stderr, "unsupported -transport %q: expected stdio or http\n", *transport)
		os.Exit(2)
	}
}

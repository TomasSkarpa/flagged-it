package main

import (
	"context"
	"errors"
	"flag"
	"flagged-it/internal/api"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	port := flag.String("port", "8080", "Port to serve on")
	dev := flag.Bool("dev", false, "Run in development mode")
	flag.Parse()

	// Setup API routes
	api.SetupRoutes()

	// Serve assets directory (flags, icons, etc.)
	// Use environment variable if set, otherwise try relative paths
	assetsPath := os.Getenv("ASSETS_PATH")
	if assetsPath == "" {
		// Try production path first (when running from /opt/flagged-it)
		if _, err := os.Stat("/opt/flagged-it/assets"); err == nil {
			assetsPath = "/opt/flagged-it/assets"
		} else if _, err := os.Stat("../../assets"); err == nil {
			assetsPath = "../../assets" // Development path
		} else if _, err := os.Stat("./assets"); err == nil {
			assetsPath = "./assets"
		} else {
			log.Println("Warning: Assets directory not found. Using ../../assets as fallback")
			assetsPath = "../../assets"
		}
	}
	fs := http.FileServer(http.Dir(assetsPath))
	http.Handle("/assets/", http.StripPrefix("/assets/", fs))

	if *dev {
		log.Println("Serving assets from filesystem:", assetsPath)
		log.Println("Development mode: Svelte dev server should be running on port 5173")
	} else {
		log.Println("Production mode: Build frontend first with 'make web-build'")
		// TODO: Serve embedded frontend in production
	}

	log.Printf("API server starting on http://0.0.0.0:%s (accessible from network)\n", *port)
	log.Printf("   Local: http://localhost:%s\n", *port)
	log.Println("API endpoints: /api/*")
	log.Println("Assets: /assets/*")
	log.Println()

	srv := &http.Server{Addr: "0.0.0.0:" + *port, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	// Every deploy stops the service: finish requests, then save scores.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Println("Stopping")
	// Party event streams never end on their own, so don't wait for them long.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
	}
	api.SaveAll()
}

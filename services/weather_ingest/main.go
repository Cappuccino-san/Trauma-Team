package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"traumateam/weather_ingest/pkg/gateway"
	grpcpkg "traumateam/weather_ingest/pkg/grpc"
	"traumateam/weather_ingest/pkg/noaa"
	"traumateam/weather_ingest/pkg/pb"
)

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envDurationOrDefault(key string, fallback time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return fallback
}

func main() {
	grpcPort := flag.Int("grpc-port", 50051, "gRPC server listening port")
	httpPort := flag.Int("http-port", 8080, "HTTP & WebSocket gateway listening port")
	noaaMode := flag.String("noaa-mode", envOrDefault("TRAUMATEAM_NOAA_MODE", string(noaa.FeedModeOffline)), "NOAA weather feed mode: offline | live")
	noaaBaseURL := flag.String("noaa-base-url", envOrDefault("TRAUMATEAM_NOAA_BASE_URL", noaa.DefaultNOAABaseURL), "NOAA AWC Data API base URL")
	noaaPollInterval := flag.Duration("noaa-poll-interval", envDurationOrDefault("TRAUMATEAM_NOAA_POLL_INTERVAL", 30*time.Second), "NOAA polling interval")
	flag.Parse()

	mode := noaa.FeedMode(strings.ToLower(strings.TrimSpace(*noaaMode)))
	if mode != noaa.FeedModeLive {
		mode = noaa.FeedModeOffline
	}
	pollInterval := *noaaPollInterval
	if pollInterval <= 0 {
		pollInterval = 30 * time.Second
	}

	log.Println("================================================================================")
	log.Println(" TRAUMATEAM NOAA AWC WEATHER INGEST & WEBSOCKET GATEWAY SERVICE (GO/GRPC)")
	log.Printf(" NOAA Feed Mode: %s | Base URL: %s | Poll Interval: %s", mode, *noaaBaseURL, pollInterval)
	log.Println("================================================================================")

	weatherClient := noaa.NewWeatherFeedClient()
	pollerCfg := noaa.DefaultPollerConfig()
	pollerCfg.Mode = mode
	pollerCfg.BaseURL = *noaaBaseURL
	pollerCfg.PollInterval = pollInterval
	weatherClient.ConfigurePoller(pollerCfg)

	wsHub := gateway.NewHub()
	go wsHub.Run()

	grpcListener, err := net.Listen("tcp", fmt.Sprintf(":%d", *grpcPort))
	if err != nil {
		log.Fatalf("Failed to bind gRPC port %d: %v", *grpcPort, err)
	}

	grpcServer := grpc.NewServer()
	weatherService := grpcpkg.NewWeatherServer(weatherClient, wsHub)
	pb.RegisterWeatherIngestServiceServer(grpcServer, weatherService)
	reflection.Register(grpcServer) // Enable gRPC reflection for client discovery

	go func() {
		log.Printf("[gRPC Server] Listening on :%d", *grpcPort)
		if err := grpcServer.Serve(grpcListener); err != nil && err != grpc.ErrServerStopped {
			log.Fatalf("gRPC server encountered fatal error: %v", err)
		}
	}()

	httpHandler := gateway.NewHandler(wsHub, weatherClient)
	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", *httpPort),
		Handler: httpHandler,
	}

	go func() {
		log.Printf("[HTTP/WebSocket Gateway] Serving at http://localhost:%d (WS at /ws)", *httpPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server encountered fatal error: %v", err)
		}
	}()

	stopPeriodic := make(chan struct{})
	go func() {
		stations := []string{"KAPA", "KDEN", "KLXV", "KASE", "KBOS", "KPWM", "KMHT", "KPVD"}
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()

		pollAndBroadcast := func() {
			pollCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			changedMETARs, updatedHazards, err := weatherClient.PollOnce(pollCtx, stations)
			if err != nil {
				log.Printf("[NOAA Poller] Poll cycle warning: %v", err)
				return
			}
			for _, m := range changedMETARs {
				wsHub.BroadcastWeatherUpdate(m.StationID, m)
			}
			for _, h := range updatedHazards {
				wsHub.BroadcastHazardAlert(h)
			}
		}

		// Perform initial poll cycle immediately in live mode so fresh data is cached on startup
		if mode == noaa.FeedModeLive {
			pollAndBroadcast()
		}

		for {
			select {
			case <-stopPeriodic:
				return
			case <-ticker.C:
				pollAndBroadcast()
			}
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.Printf("Received shutdown signal: %v. Initiating graceful shutdown...", sig)
	close(stopPeriodic)

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		grpcServer.GracefulStop()
		log.Println("[gRPC Server] Gracefully stopped.")
	}()

	go func() {
		defer wg.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("[HTTP Gateway] Shutdown warning: %v", err)
		}
		log.Println("[HTTP Gateway] Gracefully stopped.")
	}()

	wg.Wait()
	log.Println("Dual-serving weather_ingest service terminated cleanly.")
}

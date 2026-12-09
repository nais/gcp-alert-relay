package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"alert-relay/internal/relay"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg := relay.Config{
		Username:     os.Getenv("WEBHOOK_USERNAME"),
		Password:     os.Getenv("WEBHOOK_PASSWORD"),
		SlackToken:   os.Getenv("SLACK_BOT_TOKEN"),
		SlackChannel: os.Getenv("SLACK_CHANNEL"),
	}
	if cfg.Username == "" || cfg.Password == "" || cfg.SlackToken == "" || cfg.SlackChannel == "" {
		slog.Error("missing required environment variables: WEBHOOK_USERNAME, WEBHOOK_PASSWORD, SLACK_BOT_TOKEN, SLACK_CHANNEL")
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /isalive", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok")) // #nosec G104
	})
	mux.Handle("/", relay.NewHandler(cfg))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	go func() {
		slog.Info("listening", "port", port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}

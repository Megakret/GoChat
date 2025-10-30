package main

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Megakret/GoChat/config"
	"github.com/Megakret/GoChat/internal/app"
	"github.com/joho/godotenv"
	"google.golang.org/grpc/credentials"
)

func generateTlSCreds(cfg *config.Env) (credentials.TransportCredentials, error) {
	certFile := filepath.Join(cfg.TLSCredsFolder, "server.crt")
	keyFile := filepath.Join(cfg.TLSCredsFolder, "server.key")
	return credentials.NewServerTLSFromFile(certFile, keyFile)
}
func formatTime(groups []string, a slog.Attr) slog.Attr {
	if a.Key == app.TimeTookKey {
		tookTime := a.Value.Duration()
		return slog.Attr{Key: a.Key, Value: slog.StringValue(fmt.Sprintf("%fs", tookTime.Seconds()))}
	}
	return a
}
func main() {
	godotenv.Load()
	cfg := config.GetConfig()
//	tlsCreds, err := generateTlSCreds(cfg)
//	if err != nil {
//		panic(err)
//	}
	logFile, err := os.OpenFile(cfg.LogFile, os.O_APPEND|os.O_RDWR|os.O_CREATE, 0660)
	if err != nil {
		panic(err)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(logFile,
		&slog.HandlerOptions{
			Level:       slog.LevelInfo,
			ReplaceAttr: formatTime,
		})))
	lis, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		panic(err)
	}
	var tlsCreds credentials.TransportCredentials = nil
	server := app.InitServer(cfg, tlsCreds)
	go func() {
		err := server.Serve(lis)
		if err != nil {
			panic(err)
		}

	}()
	slog.Info("Server started")
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT)
	<-sigChan
	slog.Info("Graceful shutdown started")
	time.AfterFunc(cfg.ShutdownTimeout, func() {
		slog.Info("Couldnt shutdown gracefully, forced shutdown")
		server.Stop()
		os.Exit(1)
	})
	server.GracefulStop()
	slog.Info("Server closed")
}

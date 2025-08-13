package main

import (
	"log"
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

const shutdownTimeout = 5 * time.Second

func generateTlSCreds(cfg *config.Env) (credentials.TransportCredentials, error) {
	certFile := filepath.Join(cfg.TLSCredsFolder, "server.crt")
	keyFile := filepath.Join(cfg.TLSCredsFolder, "server.key")
	return credentials.NewServerTLSFromFile(certFile, keyFile)
}
func main() {
	godotenv.Load()
	cfg := config.GetConfig()
	tlsCreds, err := generateTlSCreds(cfg)
	if err != nil {
		log.Fatal(err)
	}
	lis, err := net.Listen("tcp", cfg.IP+":"+cfg.Port)
	if err != nil {
		log.Fatal(err)
	}

	server := app.InitServer(cfg, tlsCreds)
	go func() {
		err := server.Serve(lis)
		if err != nil {
			log.Fatal(err)
		}

	}()
	log.Println("Server started")
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT)
	<-sigChan
	log.Println("Graceful shutdown started")
	time.AfterFunc(shutdownTimeout, func() {
		log.Println("Couldnt shutdown gracefully, forced shutdown")
		server.Stop()
		os.Exit(1)
	})
	server.GracefulStop()
	log.Println("Server closed")
}

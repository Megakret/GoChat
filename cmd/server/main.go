package main

import (
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Megakret/GoChat/config"
	"github.com/Megakret/GoChat/internal/app"
	"github.com/joho/godotenv"
)

const shutdownTimeout = 5 * time.Second
const bufferSize = 1024 * 1024

func main() {
	godotenv.Load()
	cfg := config.GetConfig()
	lis, err := net.Listen("tcp", cfg.IP+":"+cfg.Port)
	if err != nil {
		log.Fatal(err)
	}

	server := app.InitServer(cfg)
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

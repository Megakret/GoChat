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
	"google.golang.org/grpc"
)

const shutdownTimeout = 10 * time.Second

func main() {
	godotenv.Load()
	cfg := config.GetConfig()
	lis, err := net.Listen("tcp", cfg.IP+":"+cfg.Port)
	if err != nil {
		log.Fatal(err)
	}
	server := grpc.NewServer()
	app.InitServer(server, cfg)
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
	})
	server.GracefulStop()
	log.Println("Server closed")
}

package app

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/Megakret/GoChat/config"
	pb "github.com/Megakret/GoChat/pkg/protos"
	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
)

const pingTimeout = 1 * time.Second

func InitDb(cfg *config.Env) *sql.DB {
	dbPool, err := sql.Open("pgx", cfg.DB_URI)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()
	err = dbPool.PingContext(ctx)
	if err != nil {
		log.Fatal(err)
	}
	return dbPool
}

type AuthService struct {
	dbPool *sql.DB
	pb.UnimplementedAuthorizationServer
}

func InitServer(server *grpc.Server, cfg *config.Env) {
	dbPool := InitDb(cfg)
	pb.RegisterAuthorizationServer(server, &AuthService{dbPool: dbPool})
}

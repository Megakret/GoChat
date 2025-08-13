package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"

	"github.com/Megakret/GoChat/config"
	"github.com/Megakret/GoChat/internal/app/db"
	authservice "github.com/Megakret/GoChat/internal/services/auth_service"
	pb "github.com/Megakret/GoChat/pkg/protos"
	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

type AuthService struct {
	dbPool  *sql.DB
	service *authservice.Service
	pb.UnimplementedAuthorizationServer
}

const authServiceName = "gochat.Authorization"

type GreeterService struct {
	pb.UnimplementedGreeterServer
}

// set creds to nil for no credentials
func InitServer(cfg *config.Env, creds credentials.TransportCredentials) *grpc.Server {
	dbPool := db.InitDb(cfg)
	authService := authservice.NewService(authservice.NewPostgresRepo(dbPool), cfg)
	grpcService := &AuthService{dbPool: dbPool, service: authService}
	opts := []grpc.ServerOption{grpc.ChainUnaryInterceptor(loggingInterceptor, createAuthUnaryInterceptor(authService))}
	if creds != nil {
		opts = append(opts, grpc.Creds(creds))
	}
	server := grpc.NewServer(opts...)
	pb.RegisterAuthorizationServer(server, grpcService)
	InitRoomService(server, authService)
	pb.RegisterGreeterServer(server, &GreeterService{})
	return server
}

var asciiSymbols = regexp.MustCompile("^[\x20-\x7E]+$")

const maxUsernameLen = 30
const maxPasswordLen = 60
const minPasswordLen = 5

func validateRegister(loginInfo *pb.LoginInfo) error {
	if !asciiSymbols.MatchString(loginInfo.Username) {
		return errors.New("username can only contain printable ascii characters")
	}
	if !asciiSymbols.MatchString(loginInfo.Password) {
		return errors.New("password can only contain printable ascii characters")
	}
	if len(loginInfo.Username) == 0 {
		return errors.New("username cant be empty")
	}
	if len(loginInfo.Username) > maxUsernameLen {
		return fmt.Errorf("your username is too long. Must be at most %d symbols", maxUsernameLen)
	}
	if len(loginInfo.Password) < minPasswordLen {
		return fmt.Errorf("your password is too small. Must be at least %d symbols", minPasswordLen)
	}
	if len(loginInfo.Password) > maxPasswordLen {
		return fmt.Errorf("your password is too big. Must be at most %d symbols", maxPasswordLen)
	}
	return nil
}
func (service *AuthService) Register(ctx context.Context, loginInfo *pb.LoginInfo) (*pb.RegisterResponce, error) {
	err := validateRegister(loginInfo)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	err = service.service.RegisterUser(loginInfo.Username, loginInfo.Password)
	if err != nil {
		if errors.Is(err, authservice.ErrUserAlreadyExists) {
			return nil, status.Error(codes.AlreadyExists, "user with this username already exists")
		}
		slog.Error("Register error", slog.String("err", err.Error()))
		return nil, status.Error(codes.Internal, "server error")
	}
	return &pb.RegisterResponce{}, nil
}

func (service *AuthService) Login(ctx context.Context, loginInfo *pb.LoginInfo) (*pb.LoginResponce, error) {
	err := validateRegister(loginInfo)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	tokens, err := service.service.LoginUser(loginInfo.Username, loginInfo.Password)
	if err != nil {
		if errors.Is(err, authservice.ErrUserNotExists) {
			return nil, status.Error(codes.NotFound, "user with given username not found")
		}
		if errors.Is(err, authservice.ErrWrongPassword) {
			return nil, status.Error(codes.PermissionDenied, "wrong password")
		}
		slog.Error("Login error", slog.String("err", err.Error()))
		return nil, status.Error(codes.Internal, "server error")
	}
	return &pb.LoginResponce{AccessToken: tokens.AccessToken, RefreshToken: tokens.RefreshToken}, nil
}
func (service *AuthService) Refresh(ctx context.Context, refreshToken *pb.RefreshRequest) (*pb.RefreshResponce, error) {
	accessToken, err := service.service.RefreshToken(refreshToken.RefreshToken)
	if err != nil {
		if errors.Is(err, authservice.ErrExpiredToken) {
			return nil, status.Error(codes.ResourceExhausted, "expired. your refresh token has expired. Log in again.")
		}
		if errors.Is(err, authservice.ErrFakeToken) {
			return nil, status.Error(codes.InvalidArgument, "fake. your token is fake")
		}
		if errors.Is(err, authservice.ErrWrongTokenType) {
			return nil, status.Error(codes.InvalidArgument, "wrong_type. you used wrong token type. Use refresh token.")
		}
		slog.Error("Refresh error", slog.String("err", err.Error()))
		return nil, status.Error(codes.Internal, "internal server error")
	}
	return &pb.RefreshResponce{AccessToken: accessToken}, nil
}

func (service *GreeterService) Hello(ctx context.Context, in *pb.HelloRequest) (*pb.HelloResponce, error) {
	tokenInfo := ctx.Value(TokenKey{})
	if tokenInfo == nil {
		return nil, status.Error(codes.Unauthenticated, "how...")
	}
	return &pb.HelloResponce{Greeting: fmt.Sprintf("Hello, %s!", tokenInfo.(TokenInfo).Username)}, nil
}

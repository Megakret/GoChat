package app

import (
	"context"
	"errors"
	"log"
	"strings"

	authservice "github.com/Megakret/GoChat/internal/services/auth_service"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type UsernameKey struct{}

func createAuthUnaryInterceptor(authService *authservice.Service) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		serviceName := strings.Split(info.FullMethod, "/")[1]
		if serviceName != authServiceName {
			md, ok := metadata.FromIncomingContext(ctx)
			if !ok {
				return nil, status.Error(codes.InvalidArgument, "missing metadata")
			}
			entries, ok := md["authorization"]
			if !ok {
				return nil, status.Error(codes.Unauthenticated, "no credentials")
			}
			token := strings.TrimPrefix(entries[0], "Bearer ")
			username, err := authService.Authenticate(token)
			if err != nil {
				if errors.Is(err, authservice.ErrFakeToken) {
					return nil, status.Error(codes.Unauthenticated, "invalid token")
				}
				if errors.Is(err, authservice.ErrExpiredToken) {
					return nil, status.Error(codes.Unauthenticated, "expired token")
				}
				log.Println(err)
				return nil, status.Error(codes.Internal, "server error")
			}
			new_ctx := context.WithValue(ctx, UsernameKey{}, username)
			m, err := handler(new_ctx, req)
			return m, err
		}
		m, err := handler(ctx, req)
		return m, err
	}
}

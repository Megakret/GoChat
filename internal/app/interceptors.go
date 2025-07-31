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

func GroupUnaryInterceptors(interceptors ...grpc.UnaryServerInterceptor) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		current := handler
		for i := len(interceptors) - 1; i >= 0; i-- {
			inter := interceptors[i]
			next := current
			current = func(ctx context.Context, req any) (any, error) {
				return inter(ctx, req, info, next)
			}
		}
		return current(ctx, req)
	}
}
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
func loggingInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	log.Printf("Got request %s", info.FullMethod)
	resp, err := handler(ctx, req)
	if err != nil {
		log.Printf("Request %s returned error: %s", info.FullMethod, err)
	} else {
		log.Printf("Request %s finished with no errors", info.FullMethod)
	}
	return resp, err
}

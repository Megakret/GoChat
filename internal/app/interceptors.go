package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	authservice "github.com/Megakret/GoChat/internal/services/auth_service"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type TokenKey struct{}
type TokenInfo struct {
	Username       string
	ExpirationTime time.Time
}

const authMetadataKey = "authorization"

// checks user token and returns grpc error if something went wrong. Used in interceptor and chat stream
func authenticate(ctx context.Context, authService *authservice.Service) (context.Context, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "missing metadata")
	}
	entries, ok := md[authMetadataKey]
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "no credentials")
	}
	token := strings.TrimPrefix(entries[0], "Bearer ")
	jwtToken, err := authService.Authenticate(token)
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
	username, err := jwtToken.Claims.GetSubject()
	if err != nil {
		log.Println(fmt.Errorf("authenticate: %w", err))
		return nil, status.Error(codes.Internal, "internal error")
	}
	exp, err := jwtToken.Claims.GetExpirationTime()
	if err != nil {
		log.Println(fmt.Errorf("authenticate: %w", err))
	}
	log.Printf("Authenticated %s", username)
	new_ctx := context.WithValue(ctx, TokenKey{}, TokenInfo{Username: username, ExpirationTime: exp.Time})
	return new_ctx, nil
}
func createAuthUnaryInterceptor(authService *authservice.Service) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		serviceName := strings.Split(info.FullMethod, "/")[1]
		if serviceName != authServiceName {
			new_ctx, err := authenticate(ctx, authService)
			if err != nil {
				return nil, err
			}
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

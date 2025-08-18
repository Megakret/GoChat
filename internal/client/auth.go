package client

import (
	"context"
	"fmt"
	"io"
	"syscall"

	pb "github.com/Megakret/GoChat/pkg/protos"
	"golang.org/x/term"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var (
	AccessToken  string
	RefreshToken string
	Username     string
)

func typeCredentials() (string, string, error) {
	defer fmt.Println()
	fmt.Print("Type your cool username: ")
	var username string
	_, err := fmt.Scanln(&username)
	if err != nil {
		return "", "", err
	}
	fmt.Print("Type your password(it is invisible): ")
	bytePassword, err := term.ReadPassword(syscall.Stdin)
	if err != nil {
		return "", "", err
	}
	return username, string(bytePassword), nil

}

type RegisterState struct {
	Client  pb.AuthorizationClient
	Machine *StateMachine
}

func (state *RegisterState) OnState() error {
	defer fmt.Println()
	for {
		username, password, err := typeCredentials()
		if err == io.EOF {
			state.Machine.PrevState()
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), RequestTimeout)
		_, err = state.Client.Register(ctx, &pb.LoginInfo{Username: username, Password: password})
		cancel()
		statusErr, ok := status.FromError(err)
		if !ok {
			panic("register error convertion error")
		}
		ok = handleGrpcError(statusErr)
		if !ok {
			switch statusErr.Code() {
			case codes.AlreadyExists:
				fmt.Println("User with this username already exists")
			default:
				fmt.Println(err)
			}
		}
		if err == nil {
			break
		}
	}
	fmt.Println("You succesfully created a new account. Now login.")
	state.Machine.PrevState()
	return nil
}

type LoginState struct {
	Client  pb.AuthorizationClient
	Machine *StateMachine
}

func (state *LoginState) OnState() error {
	defer fmt.Println()
	for {
		username, password, err := typeCredentials()
		if err == io.EOF {
			state.Machine.PrevState()
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), RequestTimeout)
		tokens, err := state.Client.Login(ctx, &pb.LoginInfo{Username: username, Password: password})
		cancel()
		statusErr, ok := status.FromError(err)
		if !ok {
			panic("login error convertion error")
		}
		ok = handleGrpcError(statusErr)
		if !ok {
			switch statusErr.Code() {
			case codes.NotFound:
				fmt.Println("User with given username doesnt exist")
			case codes.PermissionDenied:
				fmt.Println("Wrong password")
			default:
				fmt.Println(err)
			}
		}
		if err == nil {
			AccessToken = tokens.AccessToken
			RefreshToken = tokens.RefreshToken
			Username = username
			break
		}
	}
	fmt.Println("You logged in")
	state.Machine.PrevState()
	return nil
}

type AuthInterceptor struct {
	authClient pb.AuthorizationClient
}

const missingMetadata = "missing metadata"
const tokenExpired = "expired token"

func (inter *AuthInterceptor) HandleAuthError(ctx context.Context, err error) error {
	willRefresh := false
	if err != nil {
		statusErr, ok := status.FromError(err)
		if !ok {
			panic("unaryAuthInterceptor: failed to convert err to grpc status")
		}
		if statusErr.Code() == codes.Unauthenticated && statusErr.Message() == tokenExpired {
			willRefresh = true
		} else if statusErr.Code() == codes.InvalidArgument && statusErr.Message() == missingMetadata {
			fmt.Println("Missing metadata for authentication")
			return AuthError
		} else {
			return err
		}
	}
	//refreshing the token and retrying
	if willRefresh {
		token, err := inter.authClient.Refresh(ctx, &pb.RefreshRequest{RefreshToken: RefreshToken})
		statusErr, ok := status.FromError(err)
		if !ok {
			panic("unaryAuthInterceptor: failed to convert err to grpc status")
		}
		if err != nil {
			switch statusErr.Code() {
			case codes.ResourceExhausted:
				fmt.Println("Log in again.")
				return AuthError
			case codes.InvalidArgument:
				fmt.Println(statusErr.Message())
				return AuthError
			}
			fmt.Println(err)
			return AuthError
		}
		AccessToken = token.AccessToken
	}
	return nil
}

func (inter *AuthInterceptor) unaryAuthInterceptor(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	newCtx := metadata.AppendToOutgoingContext(ctx, "authorization", AccessToken)
	err := invoker(newCtx, method, req, reply, cc, opts...)
	if err != nil {
		err = inter.HandleAuthError(ctx, err)
		if err != nil {
			return err
		}
	} else {
		return err
	}
	newCtx = metadata.AppendToOutgoingContext(ctx, "authorization", AccessToken)
	err = invoker(newCtx, method, req, reply, cc, opts...)
	return err
}

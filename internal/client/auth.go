package client

import (
	"context"
	"fmt"
	"io"

	pb "github.com/Megakret/GoChat/pkg/protos"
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
	msg := <-Scanner.InputChan
	username := msg.msg
	err := msg.err
	if err != nil {
		return "", "", err
	}
	fmt.Print("Type your password: ")
	msg = <-Scanner.InputChan
	password := msg.msg
	if msg.err != nil {
		return "", "", err
	}
	return username, password, nil

}

type RegisterState struct {
	Client  pb.AuthorizationClient
	Machine *StateMachine
}

func (state *RegisterState) OnState() error {
	defer fmt.Println()
	username, password, err := typeCredentials()
	if err != nil {
		if err == io.EOF {
			state.Machine.PrevState()
			return nil
		}
		fmt.Println(err)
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
			return nil
		default:
			fmt.Println(err)
			return nil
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
	username, password, err := typeCredentials()
	if err != nil {
		if err == io.EOF {
			state.Machine.PrevState()
			return nil
		}
		fmt.Println(err)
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
			return nil
		case codes.PermissionDenied:
			fmt.Println("Wrong password")
			return nil
		default:
			fmt.Println(err)
			return nil
		}
	}
	AccessToken = tokens.AccessToken
	RefreshToken = tokens.RefreshToken
	Username = username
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
	//Will try to refresh no matter what error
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
		fmt.Printf("HandleAuthError: %s\n", err)
		return AuthError
	}
	AccessToken = token.AccessToken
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

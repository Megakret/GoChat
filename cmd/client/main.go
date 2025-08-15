package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"syscall"
	"time"

	pb "github.com/Megakret/GoChat/pkg/protos"
	"golang.org/x/term"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const MinOption = 1

const MainMenuMaxOption = 3
const RequestTimeout = 10 * time.Second
const address = "localhost:8080"
const certFile = "tls/ca.crt"

var ErrExit = errors.New("state requested for exit")

type StateNode struct {
	State     State
	PrevState *StateNode
}
type StateMachine struct {
	CurState *StateNode
}

// OnState will be called in infinite for cycle
// Cycle will check OnState for errors.
type State interface {
	OnState() error
}

func (machine *StateMachine) NextState(state State) {
	machine.CurState = &StateNode{State: state, PrevState: machine.CurState}
}
func (machine *StateMachine) PrevState() {
	machine.CurState = machine.CurState.PrevState
}

type ExitState struct {
}

func (state *ExitState) OnState() error {
	return ErrExit
}

type MainMenuState struct {
	Machine  *StateMachine
	Register *RegisterState
	Login    *LoginState
}

func (state *MainMenuState) OnState() error {
	if Username == "" {
		fmt.Println("You must login or register to use the chat")
	} else {
		fmt.Printf("Hello, %s\n", Username)
	}
	fmt.Println("[1]. Register\n[2]. Login\n[3]. Room menu")
	option := 3
	var s string
	for {
		fmt.Print("Select the option by typing a number: ")
		_, err := fmt.Scanln(&s)
		if err == io.EOF {
			state.Machine.PrevState()
			return nil
		}
		option, err = strconv.Atoi(s)
		if option < MinOption || option > MainMenuMaxOption {
			err = errors.New("no option found")
		}
		if err == nil {
			break
		} else {

			fmt.Println("Type a number that corresponds to the option")
		}
	}
	switch option {
	case 1:
		state.Machine.NextState(state.Register)
	case 2:
		state.Machine.NextState(state.Login)
	}

	return nil
}

type RegisterState struct {
	Client  pb.AuthorizationClient
	Machine *StateMachine
}

// This function handles common grpc errors. Returns true if errors can be handled here
func handleGrpcError(statusErr *status.Status) bool {

	switch statusErr.Code() {
	case codes.OK:
		return true
	case codes.InvalidArgument:
		fmt.Println(statusErr.Message())
		return true
	case codes.DeadlineExceeded:
		fmt.Println("Server took too long to respond")
		return true
	case codes.Internal:
		fmt.Println("Server error occured")
		return true
	case codes.Unknown:
		fmt.Println("Unknown error")
		return true
	}
	return false
}

func typeCredentials() (string, string, error) {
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
func (state *RegisterState) OnState() error {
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

var (
	AccessToken  string
	RefreshToken string
	Username     string
)

func (state *LoginState) OnState() error {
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

func (inter *AuthInterceptor) unaryAuthInterceptor(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	newCtx := metadata.AppendToOutgoingContext(ctx, "authorization", AccessToken)
	err := invoker(newCtx, method, req, reply, cc, opts...)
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
			case codes.InvalidArgument:
				fmt.Println(statusErr.Message())
			}
			return err
		}
		AccessToken = token.AccessToken
		newCtx := metadata.AppendToOutgoingContext(ctx, "authorization", AccessToken)
		err = invoker(newCtx, method, req, reply, cc, opts...)
		return err
	}
	return err
}

func main() {
	m := &StateMachine{}
	tlsCredentials, err := credentials.NewClientTLSFromFile(certFile, "")
	if err != nil {
		panic(err)
	}
	client, err := grpc.NewClient(address, grpc.WithTransportCredentials(tlsCredentials))
	if err != nil {
		panic(err)
	}
	authClient := pb.NewAuthorizationClient(client)
	registerState := &RegisterState{Machine: m, Client: authClient}
	loginState := &LoginState{Machine: m, Client: authClient}
	mainState := &MainMenuState{Machine: m, Login: loginState, Register: registerState}
	m.CurState = &StateNode{State: mainState, PrevState: &StateNode{State: &ExitState{}}}
	for {
		err := m.CurState.State.OnState()
		if errors.Is(err, ErrExit) {
			fmt.Println("\nApp closed")
			return
		}
	}
}

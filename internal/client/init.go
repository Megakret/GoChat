package client

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	pb "github.com/Megakret/GoChat/pkg/protos"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	//"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const MinOption = 1

const MainMenuMaxOption = 3
const RequestTimeout = 3 * time.Second
const DefaultCodeLen = 6
const address = "localhost:8080"
const certFile = "tls/ca.crt"

var ErrExit = errors.New("state requested for exit")
var AuthError = errors.New("authorization error")
var Scanner = NewLineScanner()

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
	case codes.Canceled:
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
	Machine   *StateMachine
	Register  *RegisterState
	Login     *LoginState
	RoomState *RoomMenuState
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
		msg := <-Scanner.InputChan
		err := msg.err
		s = msg.msg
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
	case 3:
		state.Machine.NextState(state.RoomState)
	}

	return nil
}

type InputMsg struct {
	msg string
	err error
}
type LineScanner struct {
	InputChan chan InputMsg
}

func NewLineScanner() LineScanner {
	wrap := LineScanner{make(chan InputMsg)}
	scanner := bufio.NewScanner(os.Stdin)
	go func() {
		for {
			ok := scanner.Scan()
			if !ok {
				err := scanner.Err()
				if err != nil {
					wrap.InputChan <- InputMsg{"", err}
				} else {
					wrap.InputChan <- InputMsg{"", io.EOF}
				}
				scanner = bufio.NewScanner(os.Stdin)
				continue
			}
			text := scanner.Text()
			wrap.InputChan <- InputMsg{text, nil}
		}
	}()
	return wrap
}

func Init() {
	m := &StateMachine{}
//	tlsCredentials, err := credentials.NewClientTLSFromFile(certFile, "")
//	if err != nil {
//		panic(err)
//	}
	authClientIface, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}

	authClient := pb.NewAuthorizationClient(authClientIface)
	authInterceptor := &AuthInterceptor{authClient}
	roomClientIface, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithUnaryInterceptor(authInterceptor.unaryAuthInterceptor))
	if err != nil {
		panic(err)
	}
	roomClient := pb.NewRoomServiceClient(roomClientIface)
	registerState := &RegisterState{Machine: m, Client: authClient}
	loginState := &LoginState{Machine: m, Client: authClient}
	createRoomState := &CreateRoomState{Machine: m, Client: roomClient}
	joinRoomState := &JoinRoomState{Machine: m, Client: roomClient, AuthClient: authClient, AuthInterceptor: authInterceptor}
	closeRoomState := &CloseRoomState{Machine: m, Client: roomClient}
	roomMenuState := &RoomMenuState{Machine: m, CreateState: createRoomState, JoinState: joinRoomState, CloseState: closeRoomState}
	mainState := &MainMenuState{Machine: m, Login: loginState, Register: registerState, RoomState: roomMenuState}
	m.CurState = &StateNode{State: mainState, PrevState: &StateNode{State: &ExitState{}}}
	for {
		err := m.CurState.State.OnState()
		if errors.Is(err, ErrExit) {
			fmt.Println("\nApp closed")
			return
		}
		if err != nil {
			fmt.Println(err)
		}
	}
}

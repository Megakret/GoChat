package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"strconv"
	"strings"
	"syscall"

	pb "github.com/Megakret/GoChat/pkg/protos"
	"golang.org/x/term"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Add more room info like user count when new api will come out
type Room struct {
	Code string
}
type RoomMenuState struct {
	Machine     *StateMachine
	CreateState *CreateRoomState
	JoinState   *JoinRoomState
	CloseState  *CloseRoomState
}

func (state *RoomMenuState) OnState() error {
	for {
		fmt.Println("[1]. Create room\n[2]. Join room\n[3]. Close room")
		fmt.Print("Select the option by typing a number: ")
		var s string
		_, err := fmt.Scanln(&s)
		if err == io.EOF {
			state.Machine.PrevState()
			return nil
		}
		option, err := strconv.Atoi(s)
		if err != nil {
			fmt.Println("You must type a number")
			continue
		}
		switch option {
		case 1:
			state.Machine.NextState(state.CreateState)
			return nil
		case 2:
			state.Machine.NextState(state.JoinState)
			return nil
		case 3:
			state.Machine.NextState(state.CloseState)
			return nil
		default:
			fmt.Println("You must type a number from 1 to 3")
			continue
		}
	}
}

type CreateRoomState struct {
	Machine *StateMachine
	Client  pb.RoomServiceClient
}

var letters = []rune("ABCDEFGHIJKLMNOPQRSTUVWXYZ")

func RandomString(length int) string {
	b := &strings.Builder{}
	b.Grow(length)
	for i := 0; i < length; i++ {
		b.WriteRune(letters[rand.Intn(len(letters))])
	}
	return b.String()
}
func (state *CreateRoomState) OnState() error {
	for {
		fmt.Print("Enter room code(leave blank for random): ")
		var s string
		_, err := fmt.Scanln(&s)
		if err == io.EOF {
			state.Machine.PrevState()
			return nil
		}
		if s == "" {
			s = RandomString(DefaultCodeLen)
		}
		code := s
		fmt.Print("Enter password of the room (you can leave it blank): ")
		password, _ := term.ReadPassword(syscall.Stdin)
		fmt.Print("\nEnter user limit for your room: ")
		_, err = fmt.Scanln(&s)
		if err == io.EOF {
			state.Machine.PrevState()
			return nil
		}
		limit, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			fmt.Println("You must enter a number")
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), RequestTimeout)
		_, err = state.Client.CreateRoom(ctx, &pb.CreateRoomRequest{Code: code, Password: string(password), MaxUsers: int32(limit)})
		cancel()
		if err != nil {
			statusErr, ok := status.FromError(err)
			if !ok {
				if errors.Is(err, AuthError) {
					continue
				}
				panic("CreateRoomState failed to convert err to status")
			}
			ok = handleGrpcError(statusErr)
			if ok {
				continue
			}
			if statusErr.Code() == codes.AlreadyExists {
				fmt.Println("Room with this code already exists")
				continue
			}
			fmt.Println(err)
			continue
		}
		fmt.Printf("You created a room with code %s\n", code)
		UserRooms = append(UserRooms, Room{code})
		state.Machine.PrevState()
		return nil
	}
}

type JoinRoomState struct {
	Machine         *StateMachine
	Client          pb.RoomServiceClient
	AuthInterceptor *AuthInterceptor
	AuthClient      pb.AuthorizationClient
}

func (state *JoinRoomState) OnState() error {
	//Definitely unknown error or auth error if stream startup has failed

	fmt.Print("Enter room code: ")
	var code string
	_, err := fmt.Scanln(&code)
	if err == io.EOF {
		state.Machine.PrevState()
		return nil
	}
	fmt.Print("Enter the password(you can leave it blank): ")
	password, err := term.ReadPassword(syscall.Stdin)
	if err != nil {
		state.Machine.PrevState()
		fmt.Println(err)
		return nil
	}
	joinRequest := &pb.ChatRequest{Event: &pb.ChatRequest_LoginInfo{LoginInfo: &pb.RoomLogin{Code: code, Password: string(password)}}}
	chatStream, err := CreateChatInterceptor(state.Client, state.AuthInterceptor, state.AuthClient, joinRequest)
	fail := func() {
		chatStream.CloseSend()
		state.Machine.PrevState()
	}
	if err != nil {
		fmt.Println(err)
		return nil
	}
	//dropping first message for now. Later i will add specific message for successful join
	_, err = chatStream.Recv()
	if err != nil {
		statusErr, ok := status.FromError(err)
		if !ok {
			if errors.Is(err, AuthError) {
				fail()
				return nil
			}
		}
		ok = handleGrpcError(statusErr)
		if !ok {
			switch statusErr.Code() {
			case codes.NotFound:
				fmt.Println("Room with this code doesnt exist")
				fail()
				return nil
			case codes.PermissionDenied:
				fmt.Println("You entered wrong password")
				fail()
				return nil
			case codes.ResourceExhausted:
				fmt.Println("Room is full")
				fail()
				return nil
			//This error is unlikely to happen but still i will handle it
			case codes.AlreadyExists:
				fmt.Println("You already joined this room")
				fail()
				return nil
			default:
				fmt.Println(err)
				fail()
				return nil
			}
		}
	}
	chatState := &ChatState{machine: state.Machine, stream: chatStream}
	state.Machine.NextState(chatState)
	return nil
}

type ChatState struct {
	machine *StateMachine
	stream  ChatStream
}

func (state *ChatState) OnState() error {
	return ErrExit
}

type CloseRoomState struct {
	machine *StateMachine
	client  pb.RoomServiceClient
}

func (state *CloseRoomState) OnState() error {
	return nil
}

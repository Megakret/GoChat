package client

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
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
	defer fmt.Println()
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
	chatState := &ChatState{Machine: state.Machine, Stream: chatStream}
	fmt.Println()
	state.Machine.NextState(chatState)
	return nil
}

type ChatState struct {
	Machine *StateMachine
	Stream  ChatStream
}

func (state *ChatState) MessageSender(ctx context.Context, quitChan chan<- error) {
	sendErr := func(err error) {
		select {
		case <-ctx.Done():
		case quitChan <- err:
		}
	}
	scanner := bufio.NewScanner(os.Stdin)
	defer close(quitChan)
	for {
		ok := scanner.Scan()
		if !ok {
			sendErr(nil)
			return
		}
		msg := scanner.Text()
		err := scanner.Err()
		if err != nil {
			sendErr(err)
			return
		}
		select {
		case <-ctx.Done():
			return
		default:
		}
		req := &pb.ChatRequest{Event: &pb.ChatRequest_Message{
			Message: &pb.ChatMessage{Message: msg},
		}}
		err = state.Stream.Send(req)
		if err != nil {
			sendErr(err)
			return
		}
	}
}

const roomClosedStatus = "room closed"

func (state *ChatState) OnState() error {
	ctx, close := context.WithCancel(context.Background())
	defer func() {
		close()
		//back to room menu
		state.Machine.PrevState()
		state.Machine.PrevState()
		state.Stream.CloseSend()
		fmt.Println()
	}()
	quitChan := make(chan error)
	fmt.Print("Enter your message: ")
	go state.MessageSender(ctx, quitChan)
	go func() {
		err := <-quitChan
		if err != nil {
			fmt.Println(err)
		}
		state.Stream.CloseSend()
	}()
	for {
		resp, err := state.Stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			if errors.Is(err, ExitChatErr) {
				return nil
			}
			if errors.Is(err, UnexpectedExitChat) {
				fmt.Println(err)
				return nil
			}
			statusErr, ok := status.FromError(err)
			if !ok {
				panic("Failed to convert chat recv err to status")
			}
			if statusErr.Code() == codes.Canceled && statusErr.Message() == roomClosedStatus {
				fmt.Println("\nRoom shutdown")
				return nil
			}
			return err
		}
		//expired type has been already handled in the Recv
		switch resp.Event.(type) {
		case *pb.ChatResponce_Message:
			msg := resp.Event.(*pb.ChatResponce_Message).Message
			fmt.Printf("\n[%s] %s\n", msg.Sender, msg.Message)
			fmt.Print("Enter your message: ")
		}
	}
}

type CloseRoomState struct {
	Machine *StateMachine
	Client  pb.RoomServiceClient
}

func (state *CloseRoomState) OnState() error {
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Println("Choose room to close by code: ")
	ok := scanner.Scan()
	defer func() {
		state.Machine.PrevState()
		fmt.Println()
	}()
	if !ok {
		state.Machine.PrevState()
		return nil
	}
	s := scanner.Text()
	err := scanner.Err()
	if err != nil {
		fmt.Println(err)
		state.Machine.PrevState()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), RequestTimeout)
	_, err = state.Client.CloseRoom(ctx, &pb.CloseRoomRequest{Code: s})
	cancel()
	if err != nil {
		statusErr, ok := status.FromError(err)
		if !ok {
			if errors.Is(err, AuthError) {
				state.Machine.PrevState()
				return nil
			}
			panic("Failed to convert err to status error in CloseRoom")
		}
		ok = handleGrpcError(statusErr)
		if ok {
			return nil
		}
		switch statusErr.Code() {
		case codes.NotFound:
			fmt.Println("No room found with given code")
			return nil
		case codes.PermissionDenied:
			fmt.Println("You are not the owner of this room")
			return nil
		default:
			fmt.Printf("Cant handle this error: %s", err)
			return nil
		}
	}
	fmt.Println()
	return nil
}

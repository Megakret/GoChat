package tests

import (
	"context"
	"database/sql"
	"log"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5"

	"github.com/Megakret/GoChat/config"
	"github.com/Megakret/GoChat/internal/app"
	pb "github.com/Megakret/GoChat/pkg/protos"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

var lis *bufconn.Listener

const bufferSize = 1024 * 1024

func initServer() {
	cfg := config.GetConfig()
	//recreate database
	dbDump, ok := os.LookupEnv("DbDump")
	if !ok {
		panic("no db dump env variable.")
	}
	dump, err := os.ReadFile(dbDump)
	if err != nil {
		panic(err)
	}
	db, err := sql.Open("pgx", cfg.DB_URI)
	if err != nil {
		panic(err)
	}
	t, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		panic(err)
	}
	_, err = t.Exec(string(dump))
	if err != nil {
		panic(err)
	}
	if err := t.Commit(); err != nil {
		panic(err)
	}
	db.Close()
	//launching server with bufconn listener
	lis = bufconn.Listen(bufferSize)
	server := app.InitServer(cfg, nil)
	go func() {
		err := server.Serve(lis)
		if err != nil {
			log.Fatal(err)
		}
	}()
}
func bufDialer(ctx context.Context, _ string) (net.Conn, error) {
	return lis.DialContext(ctx)
}

type TokenPair struct {
	accessToken  string
	refreshToken string
}

const createUserTimeout = 2 * time.Second
const authTag = "authorization"

func createAndLogin(t *testing.T, username string, password string) *pb.LoginResponce {
	conn, err := grpc.NewClient("passthrough:///bufnet", grpc.WithContextDialer(bufDialer), grpc.WithTransportCredentials(insecure.NewCredentials()))
	assert.Nil(t, err)
	defer conn.Close()
	assert.Nil(t, err)
	client := pb.NewAuthorizationClient(conn)
	ctx, close := context.WithTimeout(context.Background(), createUserTimeout)
	defer close()
	_, err = client.Register(ctx, &pb.LoginInfo{Username: username, Password: password})
	assert.Nil(t, err)
	tokens, err := client.Login(ctx, &pb.LoginInfo{Username: username, Password: password})
	assert.Nil(t, err)
	return tokens
}
func createAuthInterceptor(accessToken string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		ctx = metadata.AppendToOutgoingContext(ctx, authTag, accessToken)
		err := invoker(ctx, method, req, reply, cc, opts...)
		return err
	}
}
func createRoomClient(t *testing.T, accessToken string) pb.RoomServiceClient {
	conn, err := grpc.NewClient("passthrough:///bufnet", grpc.WithUnaryInterceptor(createAuthInterceptor(accessToken)),
		grpc.WithContextDialer(bufDialer), grpc.WithTransportCredentials(insecure.NewCredentials()))
	assert.Nil(t, err)
	client := pb.NewRoomServiceClient(conn)
	return client
}

const greetingTimeout = 2 * time.Second
const roomCode = "test"
const greetingMessage = "Hello, world!"

func TestGreetingMessage(t *testing.T) {
	initServer()
	tokensA := createAndLogin(t, "admin", "admin")
	clientA := createRoomClient(t, tokensA.AccessToken)
	tokenB := createAndLogin(t, "tester", "tester")
	clientB := createRoomClient(t, tokenB.AccessToken)
	ctx, close := context.WithTimeout(context.Background(), greetingTimeout)
	defer close()
	//create room
	_, err := clientA.CreateRoom(ctx, &pb.CreateRoomRequest{Code: roomCode, Password: "", MaxUsers: 2})
	assert.Nil(t, err)
	//admin joins
	streamA, err := clientA.Chat(metadata.AppendToOutgoingContext(ctx, authTag, tokensA.AccessToken))
	assert.Nil(t, err)
	joinRequest := &pb.ChatRequest{Event: &pb.ChatRequest_LoginInfo{LoginInfo: &pb.RoomLogin{Code: roomCode, Password: ""}}}
	streamA.Send(joinRequest)
	resp, err := streamA.Recv()
	assert.Nil(t, err)
	msg := resp.Event.(*pb.ChatResponce_Message).Message
	assert.Contains(t, msg.Message, "admin")
	assert.Equal(t, "admin", msg.Sender)
	//user join
	streamB, err := clientB.Chat(metadata.AppendToOutgoingContext(ctx, authTag, tokenB.AccessToken))
	assert.Nil(t, err)
	streamB.Send(joinRequest)
	resp, err = streamB.Recv()
	assert.Nil(t, err)
	msg = resp.Event.(*pb.ChatResponce_Message).Message
	assert.Contains(t, msg.Message, "tester")
	assert.Equal(t, "tester", msg.Sender)
	resp, err = streamA.Recv()
	assert.Nil(t, err)
	msg = resp.Event.(*pb.ChatResponce_Message).Message
	assert.Contains(t, msg.Message, "tester")
	assert.Equal(t, "tester", msg.Sender)
	//Greeting
	err = streamA.Send(&pb.ChatRequest{Event: &pb.ChatRequest_Message{Message: &pb.ChatMessage{Message: greetingMessage}}})
	assert.Nil(t, err)
	resp, err = streamA.Recv()
	assert.Nil(t, err)
	msg = resp.Event.(*pb.ChatResponce_Message).Message
	assert.Equal(t, greetingMessage, msg.Message)
	assert.Equal(t, "admin", msg.Sender)
	resp, err = streamB.Recv()
	assert.Nil(t, err)
	msg = resp.Event.(*pb.ChatResponce_Message).Message
	assert.Equal(t, greetingMessage, msg.Message)
	assert.Equal(t, "admin", msg.Sender)
}

const closeTimeout = 2 * time.Second

func TestRoomClose(t *testing.T) {
	initServer()
	tokensA := createAndLogin(t, "admin", "admin")
	clientA := createRoomClient(t, tokensA.AccessToken)
	tokenB := createAndLogin(t, "tester", "tester")
	clientB := createRoomClient(t, tokenB.AccessToken)
	ctx, close := context.WithTimeout(context.Background(), closeTimeout)
	defer close()
	//create room
	_, err := clientA.CreateRoom(ctx, &pb.CreateRoomRequest{Code: roomCode, Password: "", MaxUsers: 2})
	assert.Nil(t, err)
	//admin joins
	streamA, err := clientA.Chat(metadata.AppendToOutgoingContext(ctx, authTag, tokensA.AccessToken))
	assert.Nil(t, err)
	joinRequest := &pb.ChatRequest{Event: &pb.ChatRequest_LoginInfo{LoginInfo: &pb.RoomLogin{Code: roomCode, Password: ""}}}
	streamA.Send(joinRequest)
	//tester joins
	streamB, err := clientB.Chat(metadata.AppendToOutgoingContext(ctx, authTag, tokenB.AccessToken))
	assert.Nil(t, err)
	streamB.Send(joinRequest)
	_, err = streamA.Recv()
	assert.Nil(t, err)
	_, err = streamA.Recv()
	assert.Nil(t, err)
	_, err = streamB.Recv()
	assert.Nil(t, err)
	_, err = clientA.CloseRoom(ctx, &pb.CloseRoomRequest{Code: roomCode})
	msg, err := streamB.Recv()
	assert.Nil(t, err)
	assert.IsType(t, &pb.ChatResponce_Shutdown{}, msg.Event)
	msg, err = streamB.Recv()
	grpcErr, _ := status.FromError(err)
	assert.Equal(t, codes.Canceled, grpcErr.Code())
	msg, err = streamA.Recv()
	assert.IsType(t, &pb.ChatResponce_Shutdown{}, msg.Event)
	_, err = streamA.Recv()
	assert.Equal(t, codes.Canceled, grpcErr.Code())

}

const AccessExpiration = 2 * time.Second
const ExpireTestTimeout = 4 * time.Second

func TestTokenExpiration(t *testing.T) {
	t.Run("expire on receive", func(t *testing.T) {
		os.Setenv("AccessExpiration", AccessExpiration.String())

		initServer()
		tokensA := createAndLogin(t, "admin", "admin")
		clientA := createRoomClient(t, tokensA.AccessToken)
		tokensB := createAndLogin(t, "tester", "tester")
		clientB := createRoomClient(t, tokensB.AccessToken)

		ctx, close := context.WithTimeout(context.Background(), ExpireTestTimeout)
		defer close()
		//create room
		_, err := clientA.CreateRoom(ctx, &pb.CreateRoomRequest{Code: roomCode, Password: "", MaxUsers: 2})
		assert.Nil(t, err)
		//admin joins
		streamA, err := clientA.Chat(metadata.AppendToOutgoingContext(ctx, authTag, tokensA.AccessToken))
		assert.Nil(t, err)
		joinRequest := &pb.ChatRequest{Event: &pb.ChatRequest_LoginInfo{LoginInfo: &pb.RoomLogin{Code: roomCode, Password: ""}}}
		streamA.Send(joinRequest)
		//tester joins
		streamB, err := clientB.Chat(metadata.AppendToOutgoingContext(ctx, authTag, tokensB.AccessToken))
		assert.Nil(t, err)
		streamB.Send(joinRequest)
		//greeting message recv
		_, err = streamA.Recv()
		assert.Nil(t, err)
		_, err = streamA.Recv()
		assert.Nil(t, err)
		time.Sleep(AccessExpiration)
		msg, err := streamA.Recv()
		assert.Nil(t, err)
		assert.IsType(t, &pb.ChatResponce_Expired{}, msg.Event)
		conn, err := grpc.NewClient("passthrough:///bufnet", grpc.WithContextDialer(bufDialer), grpc.WithTransportCredentials(insecure.NewCredentials()))
		assert.Nil(t, err)
		defer conn.Close()
		authA := pb.NewAuthorizationClient(conn)
		newToken, err := authA.Refresh(ctx, &pb.RefreshRequest{RefreshToken: tokensA.RefreshToken})
		assert.Nil(t, err)
		err = streamA.Send(&pb.ChatRequest{Event: &pb.ChatRequest_Token{Token: &pb.AccessToken{Token: newToken.AccessToken}}})
		assert.Nil(t, err)
		err = streamA.Send(&pb.ChatRequest{Event: &pb.ChatRequest_Message{Message: &pb.ChatMessage{Message: "hello"}}})
		assert.Nil(t, err)
		msg, err = streamA.Recv()
		assert.Nil(t, err)
		assert.IsType(t, &pb.ChatResponce_Message{}, msg.Event)
		_, err = clientA.CloseRoom(metadata.AppendToOutgoingContext(ctx, authTag, newToken.AccessToken), &pb.CloseRoomRequest{Code: roomCode})
		assert.Nil(t, err)
	})
	t.Run("expire on sent", func(t *testing.T) {
		os.Setenv("AccessExpiration", AccessExpiration.String())

		initServer()
		tokensA := createAndLogin(t, "admin", "admin")
		clientA := createRoomClient(t, tokensA.AccessToken)
		tokensB := createAndLogin(t, "tester", "tester")
		clientB := createRoomClient(t, tokensB.AccessToken)

		ctx, close := context.WithTimeout(context.Background(), ExpireTestTimeout)
		defer close()
		//create room
		_, err := clientA.CreateRoom(ctx, &pb.CreateRoomRequest{Code: roomCode, Password: "", MaxUsers: 2})
		assert.Nil(t, err)
		//admin joins
		streamA, err := clientA.Chat(metadata.AppendToOutgoingContext(ctx, authTag, tokensA.AccessToken))
		assert.Nil(t, err)
		joinRequest := &pb.ChatRequest{Event: &pb.ChatRequest_LoginInfo{LoginInfo: &pb.RoomLogin{Code: roomCode, Password: ""}}}
		streamA.Send(joinRequest)
		//tester joins
		streamB, err := clientB.Chat(metadata.AppendToOutgoingContext(ctx, authTag, tokensB.AccessToken))
		assert.Nil(t, err)
		streamB.Send(joinRequest)
		//greeting message recv
		_, err = streamA.Recv()
		assert.Nil(t, err)
		_, err = streamA.Recv()
		assert.Nil(t, err)
		time.Sleep(AccessExpiration)
		//first expire drop
		_, err = streamA.Recv()
		assert.Nil(t, err)
		//sending when token expires
		err = streamA.Send(&pb.ChatRequest{Event: &pb.ChatRequest_Message{Message: &pb.ChatMessage{Message: "test"}}})
		assert.Nil(t, err)
		//token expires
		msg, err := streamA.Recv()
		assert.Nil(t, err)
		assert.IsType(t, &pb.ChatResponce_Expired{}, msg.Event)
		//refreshing clientA
		conn, err := grpc.NewClient("passthrough:///bufnet", grpc.WithContextDialer(bufDialer), grpc.WithTransportCredentials(insecure.NewCredentials()))
		assert.Nil(t, err)
		defer conn.Close()
		authA := pb.NewAuthorizationClient(conn)
		newToken, err := authA.Refresh(ctx, &pb.RefreshRequest{RefreshToken: tokensA.RefreshToken})
		assert.Nil(t, err)
		err = streamA.Send(&pb.ChatRequest{Event: &pb.ChatRequest_Token{Token: &pb.AccessToken{Token: newToken.AccessToken}}})
		assert.Nil(t, err)
		//refreshing clientB and checking messages
		connB, err := grpc.NewClient("passthrough:///bufnet", grpc.WithContextDialer(bufDialer), grpc.WithTransportCredentials(insecure.NewCredentials()))
		assert.Nil(t, err)
		defer conn.Close()
		authB := pb.NewAuthorizationClient(connB)
		newTokenB, err := authB.Refresh(ctx, &pb.RefreshRequest{RefreshToken: tokensB.RefreshToken})
		assert.Nil(t, err)
		err = streamB.Send(&pb.ChatRequest{Event: &pb.ChatRequest_Token{Token: &pb.AccessToken{Token: newTokenB.AccessToken}}})
		//checking messages
		//greeting
		_, err = streamB.Recv()
		assert.Nil(t, err)
		//blocked clientA message
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			_, err = streamB.Recv()
		}()
		time.AfterFunc(time.Second, func() {
			wg.Done()
		})
		wg.Wait()
		assert.Nil(t, err)
		err = streamA.Send(&pb.ChatRequest{Event: &pb.ChatRequest_Message{Message: &pb.ChatMessage{Message: "hello"}}})
		assert.Nil(t, err)
		msg, err = streamA.Recv()
		assert.Nil(t, err)
		assert.IsType(t, &pb.ChatResponce_Message{}, msg.Event)
		_, err = clientA.CloseRoom(metadata.AppendToOutgoingContext(ctx, authTag, newToken.AccessToken), &pb.CloseRoomRequest{Code: roomCode})
		assert.Nil(t, err)

	})

}

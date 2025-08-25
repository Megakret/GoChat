package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	authservice "github.com/Megakret/GoChat/internal/services/auth_service"
	roomservice "github.com/Megakret/GoChat/internal/services/room_service"
	pb "github.com/Megakret/GoChat/pkg/protos"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type RoomService struct {
	service     *roomservice.Service
	authService *authservice.Service
	pb.UnimplementedRoomServiceServer
}

func InitRoomService(server *grpc.Server, authService *authservice.Service) {
	service := &RoomService{
		service:     roomservice.NewService(),
		authService: authService,
	}
	pb.RegisterRoomServiceServer(server, service)
}

const broadcastBuffer = 10

type ChatStream struct {
	grpcStream pb.RoomService_ChatServer
	broadcast  chan *pb.ChatResponce
}

func NewChatStream(grpcStream pb.RoomService_ChatServer) *ChatStream {
	return &ChatStream{grpcStream: grpcStream, broadcast: make(chan *pb.ChatResponce, broadcastBuffer)}
}

// If user's buffer is full, we will drop messages
func (stream *ChatStream) Send(message roomservice.Message) {
	select {
	case stream.broadcast <- &pb.ChatResponce{Event: &pb.ChatResponce_Message{Message: &pb.ChatMessage{Message: message.Message, Sender: message.Sender}}}:
	default:
	}
}
func (stream *ChatStream) Close() {
	select {
	case stream.broadcast <- &pb.ChatResponce{Event: &pb.ChatResponce_Shutdown{}}:
	default:
	}
}

func (service *RoomService) CreateRoom(ctx context.Context, req *pb.CreateRoomRequest) (*pb.CreateRoomResponce, error) {
	token := ctx.Value(TokenKey{})

	username := token.(TokenInfo).Username

	err := service.service.CreateRoom(username, req.Code, req.Password, int(req.MaxUsers))
	if err != nil {
		if errors.Is(err, roomservice.ErrRoomAlreadyExists) {
			return nil, status.Error(codes.AlreadyExists, "room with this code already exists")
		}
		slog.Error("CreateRoom", slog.String("err", err.Error()))
		return nil, status.Error(codes.Internal, "internal error")
	}
	return &pb.CreateRoomResponce{}, nil
}
func (service *RoomService) Chat(stream pb.RoomService_ChatServer) error {
	ctx := stream.Context()
	authCtx, err := authenticate(ctx, service.authService)
	if err != nil {
		return err
	}
	token, ok := authCtx.Value(TokenKey{}).(TokenInfo)
	username := token.Username
	exp := token.ExpirationTime
	req, err := stream.Recv()
	if err != nil {
		if err == io.EOF {
			return nil
		}
		slog.Error("Receiving room login creds from user", slog.String("err", err.Error()))
		return status.Error(codes.Unknown, "unexpected stream break while trying to join the room")
	}
	loginMessage, ok := req.Event.(*pb.ChatRequest_LoginInfo)
	if !ok {
		return status.Error(codes.InvalidArgument, "you have to send RoomLogin message first")
	}
	code := loginMessage.LoginInfo.Code
	chatStream := NewChatStream(stream)
	err = service.service.JoinRoom(chatStream, username, code, loginMessage.LoginInfo.Password)
	if err != nil {
		if errors.Is(err, roomservice.ErrRoomDoesntExist) {
			return status.Error(codes.NotFound, "room with given code doesnt exist")
		}
		if errors.Is(err, roomservice.ErrWrongPassword) {
			return status.Error(codes.PermissionDenied, "you entered wrong password for the room")
		}
		if errors.Is(err, roomservice.ErrUserLimitExceeded) {
			return status.Error(codes.ResourceExhausted, "room is full")
		}
		if errors.Is(err, roomservice.ErrDoubleJoin) {
			return status.Error(codes.AlreadyExists, "you already are in the room")
		}
		slog.Error("joining room", slog.String("err", err.Error()))
		return status.Error(codes.Internal, "internal error")

	}
	exitCtx, cancel := context.WithCancelCause(context.Background())
	newTokenChan := make(chan TokenInfo, 1)
	time.AfterFunc(time.Until(exp), func() {
		chatStream.broadcast <- &pb.ChatResponce{Event: &pb.ChatResponce_Expired{}}
	})
	//message receiver
	go func() {
		//copying token info into goroutine
		exp := exp
		username := username
		for {
			msg, err := stream.Recv()
			if err != nil {
				if err == io.EOF {
					cancel(nil)
					return
				}
				cancel(status.Error(codes.Unknown, "unknown error on getting message from user"))
				slog.Error("Receiving message from user", slog.String("err", err.Error()))
				return
			}
			//refreshing token
			if newToken, ok := msg.Event.(*pb.ChatRequest_Token); ok {
				slog.Debug("Received new access token", slog.String("username", username))
				authMetadata := metadata.New(map[string]string{
					authMetadataKey: newToken.Token.Token,
				})
				authCtx, err := authenticate(metadata.NewIncomingContext(context.Background(), authMetadata), service.authService)
				if err != nil {
					cancel(err)
					return
				}
				tokenInfo := authCtx.Value(TokenKey{}).(TokenInfo)
				exp = tokenInfo.ExpirationTime
				username = tokenInfo.Username
				select {
				case newTokenChan <- tokenInfo:
				default:
					cancel(status.Error(codes.InvalidArgument, "double token send"))
					return
				}
				time.AfterFunc(time.Until(exp), func() {
					chatStream.broadcast <- &pb.ChatResponce{Event: &pb.ChatResponce_Expired{}}
				})
			}
			//token expired, dropping message and asking user for a refresh
			if time.Now().After(exp) {
				slog.Debug("Token expired when chatting.", slog.String("username", username))
				stream.Send(&pb.ChatResponce{Event: &pb.ChatResponce_Expired{}})
				continue
			}
			switch msg.Event.(type) {
			case *pb.ChatRequest_Message:
				info := msg.Event.(*pb.ChatRequest_Message)
				service.service.SendMessage(code, roomservice.Message{
					Message: info.Message.Message,
					Sender:  username,
				})
			case *pb.ChatRequest_LoginInfo:
				cancel(status.Error(codes.InvalidArgument, "you must send RoomLogin only as first message when joining"))
				return

			}

		}

	}()
	//receiving broadcasted messages
	onExitFunc := func() error {
		err = service.service.OnUserExit(username, code)
		if err != nil {
			slog.Error("OnExitFunc", slog.String("err", err.Error()))
			return status.Error(codes.Internal, "internal error")
		}
		err = context.Cause(exitCtx)
		if err != nil && err != exitCtx.Err() {
			slog.Error("OnExitFunc", "err", err.Error())
			return err
		}
		return nil

	}
	for {
		//so exitCtx is prior to broadcast
		select {
		case <-exitCtx.Done():
			return onExitFunc()
		default:
		}
		select {
		case msg := <-chatStream.broadcast:
			switch msg.Event.(type) {
			case *pb.ChatResponce_Message:
				stream.Send(&pb.ChatResponce{Event: msg.Event})
			case *pb.ChatResponce_Shutdown:
				stream.Send(&pb.ChatResponce{Event: msg.Event})
				return status.Error(codes.Canceled, "room closed")
			case *pb.ChatResponce_Expired:
				stream.Send(&pb.ChatResponce{Event: msg.Event})
				//waiting for a new token
				slog.Debug("Waiting for a new token")
				newToken := <-newTokenChan
				username = newToken.Username
				exp = newToken.ExpirationTime
			}
		case <-exitCtx.Done():
			return onExitFunc()
		}

	}
}
func (service *RoomService) CloseRoom(ctx context.Context, req *pb.CloseRoomRequest) (*pb.CloseRoomResponce, error) {
	tokenInfo := ctx.Value(TokenKey{}).(TokenInfo)
	username := tokenInfo.Username
	err := service.service.CloseRoom(username, req.Code)
	if err != nil {
		if errors.Is(err, roomservice.ErrRoomDoesntExist) {
			return nil, status.Error(codes.NotFound, "room doesnt exist")
		}
		if errors.Is(err, roomservice.ErrNotOwner) {
			return nil, status.Error(codes.PermissionDenied, "you are not the owner")
		}
		slog.Error("Close room error", slog.String("err", err.Error()))
		return nil, status.Error(codes.Internal, "internal error")
	}
	return &pb.CloseRoomResponce{}, nil
}

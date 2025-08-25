package client

import (
	"context"
	"errors"
	"fmt"
	"io"

	pb "github.com/Megakret/GoChat/pkg/protos"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type ChatStream struct {
	stream     pb.RoomService_ChatClient
	authClient pb.AuthorizationClient
}

var ExitChatErr = errors.New("You must exit chat")
var UnexpectedExitChat = errors.New("Unexpected error. Must exit the chat")

// authInterceptor is for handling auth error on stream startup
func CreateChatInterceptor(client pb.RoomServiceClient, authInterceptor *AuthInterceptor, authClient pb.AuthorizationClient, req *pb.ChatRequest) (ChatStream, error) {
	fail := func(err error) error {
		return fmt.Errorf("CreateChatInterceptor: %w", err)
	}
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.New(map[string]string{"authorization": AccessToken}))
	stream, err := client.Chat(ctx)
	if err != nil {
		return ChatStream{}, fail(err)
	}
	err = stream.Send(req)
	if err != nil && err != io.EOF {
		stream.CloseSend()
		return ChatStream{}, fail(err)
	}
	//dropping first message. Will create specific message type for successful join
	_, err = stream.Recv()
	if err != nil {
		statusErr, ok := status.FromError(err)
		if !ok {
			panic("CreateChatInterceptor: failed to convert err to status")
		}
		if statusErr.Code() == codes.Unauthenticated {
			err = authInterceptor.HandleAuthError(ctx, err)
			if err != nil {
				return ChatStream{}, err
			}
			ctx := metadata.NewOutgoingContext(context.Background(), metadata.New(map[string]string{"authorization": AccessToken}))
			stream, err = client.Chat(ctx)
			if err != nil {
				return ChatStream{}, fail(err)
			}
			err = stream.Send(req)
			if err != nil && err != io.EOF {
				stream.CloseSend()
				return ChatStream{}, fail(err)
			}
			_, err = stream.Recv()
			statusErr, ok = status.FromError(err)
			if !ok {
				panic("CreateChatInterceptor: failed to convert err to status when retrying request")
			}
		}
		ok = handleGrpcError(statusErr)
		if !ok {
			switch statusErr.Code() {
			case codes.NotFound:
				return ChatStream{}, errors.New("Room with this code doesnt exist")
			case codes.PermissionDenied:
				return ChatStream{}, errors.New("You entered wrong password")
			case codes.ResourceExhausted:
				return ChatStream{}, errors.New("Room is full")
			//This error is unlikely to happen but still i will handle it
			case codes.AlreadyExists:
				return ChatStream{}, errors.New("You already joined this room")
			default:
				return ChatStream{}, fmt.Errorf("CreateChatInterceptor: %w\n", err)
			}
		}
	}
	return ChatStream{stream: stream, authClient: authClient}, nil
}
func (stream ChatStream) Recv() (*pb.ChatResponce, error) {
	resp, err := stream.stream.Recv()
	if err != nil {
		return nil, err
	}
	if _, ok := resp.Event.(*pb.ChatResponce_Expired); ok {
		ctx, cancel := context.WithTimeout(context.Background(), RequestTimeout)
		defer cancel()
		newToken, err := stream.authClient.Refresh(ctx, &pb.RefreshRequest{RefreshToken: RefreshToken})
		if err != nil {
			statusErr, ok := status.FromError(err)
			if !ok {
				stream.stream.CloseSend()
				panic("ChatStream.Recv: Failed to convert err to status")
			}
			switch statusErr.Code() {
			case codes.ResourceExhausted:
				fmt.Println("Log in again")
				return nil, ExitChatErr
			default:
				return nil, fmt.Errorf("grpc error: %w. Exit: %w", err, UnexpectedExitChat)
			}
		}
		AccessToken = newToken.AccessToken
		err = stream.stream.Send(&pb.ChatRequest{Event: &pb.ChatRequest_Token{Token: &pb.AccessToken{Token: AccessToken}}})
		if err != nil {
			return nil, fmt.Errorf("grpc error: %w. Exit: %w", err, UnexpectedExitChat)
		}
	}
	return resp, nil
}
func (stream ChatStream) Send(req *pb.ChatRequest) error {
	return stream.stream.Send(req)
}
func (stream ChatStream) CloseSend() error {
	stream.stream.CloseSend()
	return nil
}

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
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.New(map[string]string{"authorization": AccessToken}))
	stream, err := client.Chat(ctx)
	if err != nil {
		stream.CloseSend()
		return ChatStream{}, err
	}
	err = stream.Send(req)
	if err != nil {
		if err == io.EOF {
			_, err = stream.Recv()
			err = authInterceptor.HandleAuthError(ctx, err)
			if err != nil {
				stream.CloseSend()
				return ChatStream{}, err
			}
		}
		stream.CloseSend()
		return ChatStream{}, err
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

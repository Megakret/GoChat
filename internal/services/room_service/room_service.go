package roomservice

import (
	"errors"
	"sync"
)

const joinMessageFmt = "User %s joined the room"
const exitMessageFmt = "User %s left the room"

var ErrWrongPassword = errors.New("wrong password for room")
var ErrUserLimitExceeded = errors.New("user limit exceeded")
var ErrDoubleJoin = errors.New("user is already in this room")
var ErrUserNotInRoom = errors.New("user isn't in the room")
var ErrRoomDoesntExist = errors.New("room with given code doesnt exist")
var ErrNotOwner = errors.New("user is not owner of the room")

type ChatStream interface {
	Send(message Message) error
	Close() error
}

type Message struct {
	Message string
	Sender  string
}
type Room struct {
	users    []ChatStream
	Code     string
	MaxUsers int
	password string
	owner    string
}
type RoomService struct {
	rooms map[string]Room //key is room code
	mu    sync.Mutex
}

func NewService() *RoomService {
	return &RoomService{}
}

// Recieves stream to add it to room visitors. Verifies room password. Sends all recent messages to the user.
func (service *RoomService) JoinRoom(stream ChatStream, username string, code string, password string) error {
	panic("not implemented")
}

// Sends message to every user in the room
func (service *RoomService) SendMessage(code string, message Message) error {
	panic("not implemented")
}

// Creates room with password.Password can be empty for public room
func (service *RoomService) CreateRoom(username string, code string, password string, maxUsers int) error {
	panic("not implemented")
}

// Disconnects every user from the room
func (service *RoomService) CloseRoom(username string, code string) error {
	panic("not implemented")
}

// Disconnect  happens from conenction laye
// this func handles something like disconnect messages
func (service *RoomService) OnUserExit(username string, code string) error {
	panic("not implemented")
}

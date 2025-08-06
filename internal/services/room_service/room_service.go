package roomservice

import (
	"errors"
	"fmt"
	"log"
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
var ErrRoomAlreadyExists = errors.New("room with this code already exists")

type ChatStream interface {
	Send(message Message)
	Close()
}

type Message struct {
	Message string
	Sender  string
}
type Room struct {
	users    map[string]ChatStream
	Code     string
	MaxUsers int
	password string
	owner    string
	mu       *sync.RWMutex
}
type Service struct {
	rooms map[string]Room //key is room code
	mu    sync.RWMutex
}

func NewService() *Service {
	return &Service{rooms: make(map[string]Room)}
}

// Recieves stream to add it to room visitors. Verifies room password. Sends all recent messages to the user.
func (service *Service) JoinRoom(stream ChatStream, username string, code string, password string) error {
	fail := func(err error) error {
		return fmt.Errorf("roomService.JoinRoom: %w", err)
	}
	service.mu.RLock()
	room, ok := service.rooms[code]
	service.mu.RUnlock()
	if !ok {
		return fail(ErrRoomDoesntExist)
	}
	if room.password != password {
		return fail(ErrWrongPassword)
	}
	room.mu.RLock()
	if len(room.users) == room.MaxUsers {
		room.mu.RUnlock()
		return fail(ErrUserLimitExceeded)
	}
	if _, ok := room.users[username]; ok {
		room.mu.RUnlock()
		return fail(ErrDoubleJoin)
	}
	room.mu.RUnlock()
	room.mu.Lock()
	room.users[username] = stream
	room.mu.Unlock()
	for _, stream := range room.users {
		stream.Send(Message{
			Message: fmt.Sprintf(joinMessageFmt, username),
			Sender:  username,
		})
	}
	return nil
}

// Sends message to every user in the room
func (service *Service) SendMessage(code string, message Message) error {
	fail := func(err error) error {
		return fmt.Errorf("roomService.SendMessage: %w", err)
	}
	service.mu.RLock()
	room, ok := service.rooms[code]
	service.mu.RUnlock()
	if !ok {
		return fail(ErrRoomDoesntExist)
	}
	room.mu.RLock()
	defer room.mu.RUnlock()
	if _, ok := room.users[message.Sender]; !ok {
		return fail(ErrUserNotInRoom)
	}
	for _, stream := range room.users {
		stream.Send(message)
	}
	return nil
}

// Creates room with password.Password can be empty for public room
func (service *Service) CreateRoom(username string, code string, password string, maxUsers int) error {
	fail := func(err error) error {
		return fmt.Errorf("roomService.CreateRoom: %w", err)
	}
	room := Room{
		Code:     code,
		password: password,
		owner:    username,
		MaxUsers: maxUsers,
		users:    make(map[string]ChatStream),
		mu:       &sync.RWMutex{},
	}
	service.mu.RLock()
	_, ok := service.rooms[code]
	service.mu.RUnlock()
	if ok {
		return fail(ErrRoomAlreadyExists)
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	service.rooms[code] = room
	log.Printf("room created by %s, code %s", username, code)
	return nil
}

// Disconnects every user from the room
func (service *Service) CloseRoom(username string, code string) error {
	fail := func(err error) error {
		return fmt.Errorf("roomSerivce.CloseRoom: %w", err)
	}
	service.mu.RLock()
	room, ok := service.rooms[code]
	service.mu.RUnlock()
	if !ok {
		return fail(ErrRoomDoesntExist)
	}
	if room.owner != username {
		return fail(ErrNotOwner)
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	for _, stream := range room.users {
		stream.Close()
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	delete(service.rooms, code)
	return nil
}

// Disconnect  happens from conenction laye
// this func handles something like disconnect messages
func (service *Service) OnUserExit(username string, code string) error {
	fail := func(err error) error {
		return fmt.Errorf("roomService.OnUserExit: %w", err)
	}
	service.mu.RLock()
	room, ok := service.rooms[code]
	service.mu.RUnlock()
	if !ok {
		return fail(ErrRoomDoesntExist)
	}
	room.mu.RLock()
	_, ok = room.users[username]
	room.mu.RUnlock()
	if !ok {
		return fail(ErrUserNotInRoom)
	}
	room.mu.Lock()
	delete(room.users, username)
	room.mu.Unlock()
	room.mu.RLock()
	for _, stream := range room.users {
		stream.Send(Message{
			Message: fmt.Sprintf(exitMessageFmt, username),
			Sender:  username,
		})
	}
	room.mu.RUnlock()
	return nil
}

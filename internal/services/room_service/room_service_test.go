package roomservice

import (
	"fmt"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

const defaultOwner = "admin"
const defaultCode = "test"
const defaultMaxUsers = 10

type mockStream struct {
	messages []Message
	isClosed bool
	mu       sync.Mutex
}

func (stream *mockStream) Send(message Message) error {
	stream.mu.Lock()
	defer stream.mu.Unlock()
	stream.messages = append(stream.messages, message)
	return nil
}
func (stream *mockStream) Close() error {
	stream.mu.Lock()
	defer stream.mu.Unlock()
	stream.isClosed = true
	return nil
}
func TestCreateRoom(t *testing.T) {
	t.Run("sync create", func(t *testing.T) {
		service := NewService()

		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		room := service.rooms[defaultCode]
		assert.Equal(t, defaultOwner, room.owner)
		assert.Equal(t, defaultCode, room.Code)
		assert.Equal(t, defaultMaxUsers, room.MaxUsers)
	})
	t.Run("room already exists", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		err = service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.ErrorIs(t, err, ErrRoomAlreadyExists)
	})
	t.Run("concurrent create", func(t *testing.T) {
		service := NewService()
		roomCodes := []string{}
		roomCount := 500
		for i := 0; i < roomCount; i++ {
			roomCodes = append(roomCodes, strconv.Itoa(i))
		}
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				for j := roomCount / 4 * i; j < roomCount/4*(i+1); j++ {
					err := service.CreateRoom(defaultOwner, roomCodes[j], "", defaultMaxUsers)
					assert.Nil(t, err)
				}
				wg.Done()
			}()
		}
		wg.Wait()
		for i, code := range roomCodes {
			got := service.rooms[code]
			assert.Equal(t, strconv.Itoa(i), got.Code)
			assert.Equal(t, defaultOwner, got.owner)
			assert.Equal(t, defaultMaxUsers, got.MaxUsers)
			assert.Equal(t, "", got.password)
		}
	})
}
func TestJoinRoom(t *testing.T) {
	t.Run("join message test", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		user1 := &mockStream{}
		user2 := &mockStream{}
		err = service.JoinRoom(user1, defaultOwner, defaultCode, "")
		assert.Contains(t, user1.messages, Message{
			Message: fmt.Sprintf(joinMessageFmt, defaultOwner),
			Sender:  defaultOwner,
		})
		err = service.JoinRoom(user2, "megakret", defaultCode, "")
		msg := Message{
			Message: fmt.Sprintf(joinMessageFmt, "megakret"),
			Sender:  "megakret",
		}
		assert.Contains(t, user1.messages, msg)
		assert.Contains(t, user2.messages, msg)

	})
	t.Run("room doesnt exist", func(t *testing.T) {
		service := NewService()
		user1 := &mockStream{}
		err := service.JoinRoom(user1, defaultOwner, "abab", "")
		assert.ErrorIs(t, err, ErrRoomDoesntExist)
	})
	t.Run("wrong password test", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "pswd", defaultMaxUsers)
		assert.Nil(t, err)
		user1 := &mockStream{}
		err = service.JoinRoom(user1, defaultOwner, defaultCode, "wrong")
		assert.ErrorIs(t, err, ErrWrongPassword)
	})
	t.Run("limit exceeded", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", 1)
		assert.Nil(t, err)
		user1 := &mockStream{}
		user2 := &mockStream{}
		err = service.JoinRoom(user1, defaultOwner, defaultCode, "")
		assert.Nil(t, err)
		err = service.JoinRoom(user2, "megakret", defaultCode, "")
		assert.ErrorIs(t, err, ErrUserLimitExceeded)
	})
	t.Run("double join", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		user1 := &mockStream{}
		err = service.JoinRoom(user1, defaultOwner, defaultCode, "")
		assert.Nil(t, err)
		err = service.JoinRoom(user1, defaultOwner, defaultCode, "")
		assert.ErrorIs(t, err, ErrDoubleJoin)
	})
	t.Run("concurrent join", func(t *testing.T) {
		service := NewService()
		usersCount := 500
		err := service.CreateRoom(defaultOwner, defaultCode, "", usersCount)
		assert.Nil(t, err)
		users := []*mockStream{}
		for i := 0; i < usersCount; i++ {
			users = append(users, &mockStream{})
		}
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				for j := i * usersCount / 4; j < (i+1)*usersCount/4; j++ {
					err := service.JoinRoom(users[j], strconv.Itoa(j), defaultCode, "")
					assert.Nil(t, err)
				}
				wg.Done()
			}()
		}
		wg.Wait()
		for _, stream := range users {
			isUserIn := false
			for _, got := range service.rooms[defaultCode].users {
				if got.(*mockStream) == stream {
					isUserIn = true
				}
			}
			assert.True(t, isUserIn)
		}

	})
}
func TestSendMessage(t *testing.T) {
	t.Run("simple send", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		user1 := &mockStream{}
		user2 := &mockStream{}
		err = service.JoinRoom(user1, defaultOwner, defaultCode, "")
		assert.Nil(t, err)
		err = service.JoinRoom(user2, "megakret", defaultCode, "")
		assert.Nil(t, err)
		msg := Message{
			Message: "Hello",
			Sender:  defaultOwner,
		}
		service.SendMessage(defaultCode, msg)
		assert.Contains(t, user1.messages, msg)
		assert.Contains(t, user2.messages, msg)

	})
	t.Run("user is not in chat", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		err = service.SendMessage(defaultCode, Message{
			"err",
			"notexists",
		})
		assert.ErrorIs(t, err, ErrUserNotInRoom)
	})
	t.Run("room doesnt exist", func(t *testing.T) {
		service := NewService()
		err := service.SendMessage("notexists", Message{})
		assert.ErrorIs(t, err, ErrRoomDoesntExist)
	})
}
func TestOnUserExit(t *testing.T) {
	t.Run("simple exit", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		user1 := &mockStream{}
		user2 := &mockStream{}
		err = service.JoinRoom(user1, defaultOwner, defaultCode, "")
		assert.Nil(t, err)
		err = service.JoinRoom(user2, "megakret", defaultCode, "")
		assert.Nil(t, err)
		err = service.OnUserExit("megakret", defaultCode)
		assert.Nil(t, err)
		assert.NotContains(t, service.rooms[defaultCode].users, user2)
		assert.Contains(t, user1.messages, Message{
			Message: fmt.Sprintf(exitMessageFmt, "megakret"),
			Sender:  "megakret",
		})
	})
	t.Run("user not in room", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		err = service.OnUserExit("stupid", defaultCode)
		assert.ErrorIs(t, err, ErrUserNotInRoom)

	})
	t.Run("room doesnt exist", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		err = service.OnUserExit("megakret", "shrodinger")
		assert.ErrorIs(t, err, ErrRoomDoesntExist)

	})
}
func TestCloseRoom(t *testing.T) {
	t.Run("simple close", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		user1 := &mockStream{}
		user2 := &mockStream{}
		err = service.JoinRoom(user1, defaultOwner, defaultCode, "")
		assert.Nil(t, err)
		err = service.JoinRoom(user2, "megakret", defaultCode, "")
		assert.Nil(t, err)
		err = service.CloseRoom(defaultOwner, defaultCode)
		assert.Nil(t, err)
		assert.True(t, user1.isClosed)
		assert.True(t, user2.isClosed)
		_, ok := service.rooms[defaultCode]
		assert.False(t, ok)
	})
	t.Run("not owner closed the room", func(t *testing.T) {
		service := NewService()
		err := service.CreateRoom(defaultOwner, defaultCode, "", defaultMaxUsers)
		assert.Nil(t, err)
		user1 := &mockStream{}
		err = service.JoinRoom(user1, "megakret", defaultCode, "")
		assert.Nil(t, err)
		err = service.CloseRoom("megakret", defaultCode)
		assert.ErrorIs(t, err, ErrNotOwner)

	})
	t.Run("room doesnt exist", func(t *testing.T) {
		service := NewService()
		err := service.CloseRoom(defaultOwner, "stupid room")
		assert.ErrorIs(t, err, ErrRoomDoesntExist)
	})
}

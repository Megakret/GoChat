package authservice

import (
	"context"
	"io"
	"log"
	"os"
	"testing"
	"time"

	"github.com/Megakret/GoChat/config"
	"github.com/Megakret/GoChat/internal/app/db"
	"github.com/stretchr/testify/assert"
)

func initService() *Service {
	cfg := config.GetConfig()
	dbPool := db.InitDb(cfg)
	repo := NewPostgresRepo(dbPool)
	db_dump, ok := os.LookupEnv("DbDump")
	if !ok {
		log.Fatal("db dump not found in env")
	}
	file, err := os.OpenFile(db_dump, os.O_RDONLY, 0444)
	if err != nil {
		log.Fatal(err)
	}
	query, err := io.ReadAll(file)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err = dbPool.ExecContext(ctx, string(query))
	if err != nil {
		log.Fatal(err)
	}
	return NewService(repo, cfg)
}

func TestLoginUser(t *testing.T) {
	t.Run("test register, login and auth", func(t *testing.T) {
		service := initService()
		err := service.RegisterUser("megakret", "password")
		assert.Nil(t, err)
		tokens, err := service.LoginUser("megakret", "password")
		assert.Nil(t, err)
		token, err := service.Authenticate(tokens.AccessToken)
		assert.Nil(t, err)
		username, err := token.Claims.GetSubject()
		assert.Equal(t, "megakret", username)
	})
	t.Run("test wrong password", func(t *testing.T) {
		service := initService()
		err := service.RegisterUser("megakret", "password")
		assert.Nil(t, err)
		_, err = service.LoginUser("megakret", "wrong")
		assert.ErrorIs(t, err, ErrWrongPassword)
	})
}
func TestRegisterUser(t *testing.T) {
	service := initService()
	err := service.RegisterUser("megakret", "password")
	assert.Nil(t, err)
	err = service.RegisterUser("megakret", "duplicate")
	assert.ErrorIs(t, err, ErrUserAlreadyExists)
}
func TestAuthenticate(t *testing.T) {
	t.Run("fake token", func(t *testing.T) {
		service := initService()
		_, err := service.Authenticate("fake")
		assert.ErrorIs(t, err, ErrFakeToken)
	})
	t.Run("expired token", func(t *testing.T) {
		os.Setenv("AccessExpiration", "1s")
		service := initService()
		err := service.RegisterUser("megakret", "password")
		assert.Nil(t, err)
		tokens, err := service.LoginUser("megakret", "password")
		assert.Nil(t, err)
		time.Sleep(2 * time.Second)
		_, err = service.Authenticate(tokens.AccessToken)
		assert.ErrorIs(t, err, ErrExpiredToken)
	})
	t.Run("wrong token type", func(t *testing.T) {
		service := initService()
		err := service.RegisterUser("megakret", "password")
		assert.Nil(t, err)
		tokens, err := service.LoginUser("megakret", "password")
		assert.Nil(t, err)
		_, err = service.Authenticate(tokens.RefreshToken)
		assert.ErrorIs(t, err, ErrWrongTokenType)
	})
}
func TestRefreshToken(t *testing.T) {
	t.Run("normal refresh", func(t *testing.T) {
		service := initService()
		err := service.RegisterUser("megakret", "password")
		assert.Nil(t, err)
		tokens, err := service.LoginUser("megakret", "password")
		assert.Nil(t, err)
		newToken, err := service.RefreshToken(tokens.RefreshToken)
		assert.Nil(t, err)
		token, err := service.Authenticate(newToken)
		assert.Nil(t, err)
		username, err := token.Claims.GetSubject()
		assert.Equal(t, "megakret", username)

	})
	t.Run("fake token", func(t *testing.T) {
		service := initService()
		_, err := service.RefreshToken("fake")
		assert.ErrorIs(t, err, ErrFakeToken)
	})
	t.Run("expired token", func(t *testing.T) {
		os.Setenv("RefreshExpiration", "1s")
		service := initService()
		err := service.RegisterUser("megakret", "password")
		assert.Nil(t, err)
		tokens, err := service.LoginUser("megakret", "password")
		assert.Nil(t, err)
		time.Sleep(2 * time.Second)
		_, err = service.RefreshToken(tokens.RefreshToken)
		assert.ErrorIs(t, err, ErrExpiredToken)
	})
	t.Run("wrong token type", func(t *testing.T) {
		service := initService()
		err := service.RegisterUser("megakret", "password")
		assert.Nil(t, err)
		tokens, err := service.LoginUser("megakret", "password")
		assert.Nil(t, err)
		_, err = service.RefreshToken(tokens.AccessToken)
		assert.ErrorIs(t, err, ErrWrongTokenType)
	})
}

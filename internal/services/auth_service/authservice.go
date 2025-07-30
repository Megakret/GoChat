package authservice

import (
	"context"
	"errors"
	"time"

	"github.com/Megakret/GoChat/config"
)

type Repository interface {
	RegisterUser(ctx context.Context, username string, passwordHash []byte) error
	GetPasswordHash(ctx context.Context, username string) ([]byte, error)
}
type Service struct {
	repo              Repository
	secret            []byte
	accessExpiration  time.Duration
	refreshExpiration time.Duration
}
type Tokens struct {
	accessToken  string
	refreshToken string
}

func NewService(repo Repository, cfg *config.Env) *Service {
	return &Service{
		repo:              repo,
		secret:            cfg.Secret,
		accessExpiration:  cfg.AccessExpiraton,
		refreshExpiration: cfg.RefreshExpiration,
	}
}

var ErrExpiredToken = errors.New("token has expired")
var ErrFakeToken = errors.New("your token is fake")
var ErrUserAlreadyExists = errors.New("user with given username already exists")
var ErrWrongPassword = errors.New("wrong password")
var ErrWrongTokenType = errors.New("provided wrong token type")
var ErrUserNotExists = errors.New("user with given username doesnt exist")

func (service *Service) RegisterUser(username string, password string) error {
	panic("not implemented")
}
func (service *Service) LoginUser(username string, password string) (Tokens, error) {
	panic("not implemented")
}

// returns access token
func (service *Service) RefreshToken(refreshToken string) (string, error) {
	panic("not implemented")
}

// returns username
func (service *Service) Authenticate(accessToken string) (string, error) {
	panic("not implemented")
}

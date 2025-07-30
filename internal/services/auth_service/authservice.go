package authservice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Megakret/GoChat/config"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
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
type CustomClaims struct {
	TokenType string `json:"token_type"`
	jwt.RegisteredClaims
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

const DbTimeout = 2 * time.Second
const AccessTag = "access"
const RefreshTag = "refresh"

func (service *Service) RegisterUser(username string, password string) error {
	fail := func(err error) error {
		return fmt.Errorf("AuthService.RegisterUser: %w", err)
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), DbTimeout)
	defer cancel()
	err = service.repo.RegisterUser(ctx, username, passwordHash)
	if err != nil {
		return fail(err)
	}
	return nil
}
func (service *Service) LoginUser(username string, password string) (Tokens, error) {
	fail := func(err error) error {
		return fmt.Errorf("AuthService.LoginUser: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), DbTimeout)
	defer cancel()
	originHash, err := service.repo.GetPasswordHash(ctx, username)
	if err != nil {
		return Tokens{}, fail(err)
	}
	err = bcrypt.CompareHashAndPassword(originHash, []byte(password))
	if err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return Tokens{}, fail(ErrWrongPassword)
		}
		return Tokens{}, fail(err)
	}
	claims := CustomClaims{
		AccessTag,
		jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(service.accessExpiration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   username,
		},
	}
	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	accessTokenS, err := accessToken.SignedString(service.secret)
	if err != nil {
		return Tokens{}, fail(err)
	}
	claims = CustomClaims{
		RefreshTag,
		jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(service.refreshExpiration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   username,
		},
	}
	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	refreshTokenS, err := refreshToken.SignedString(service.secret)
	if err != nil {
		return Tokens{}, fail(err)
	}
	return Tokens{accessTokenS, refreshTokenS}, nil

}

// returns access token
func (service *Service) RefreshToken(refreshToken string) (string, error) {
	fail := func(err error) error {
		return fmt.Errorf("AuthService.RefreshToken: %w", err)
	}
	token, err := jwt.ParseWithClaims(refreshToken, &CustomClaims{}, func(t *jwt.Token) (any, error) {
		return service.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return "", fail(ErrExpiredToken)
		}
		if errors.Is(err, jwt.ErrTokenSignatureInvalid) || errors.Is(err, jwt.ErrTokenMalformed) {
			return "", fail(ErrFakeToken)
		}
		return "", fail(err)
	}
	if token.Claims.(*CustomClaims).TokenType != RefreshTag {
		return "", fail(ErrWrongTokenType)
	}
	username, err := token.Claims.GetSubject()
	if err != nil {
		return "", fail(err)
	}
	claims := CustomClaims{
		AccessTag,
		jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(service.accessExpiration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   username,
		},
	}
	newToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	newTokenS, err := newToken.SignedString(service.secret)
	if err != nil {
		return "", fail(err)
	}
	return newTokenS, nil
}

// returns username
func (service *Service) Authenticate(accessToken string) (string, error) {
	fail := func(err error) error {
		return fmt.Errorf("AuthService.Authenticate: %w", err)
	}
	token, err := jwt.ParseWithClaims(accessToken, &CustomClaims{}, func(t *jwt.Token) (any, error) {
		return service.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return "", fail(ErrExpiredToken)
		}
		if errors.Is(err, jwt.ErrTokenSignatureInvalid) || errors.Is(err, jwt.ErrTokenMalformed) {
			return "", fail(ErrFakeToken)
		}
		return "", fail(err)
	}
	if token.Claims.(*CustomClaims).TokenType != AccessTag {
		return "", fail(ErrWrongTokenType)
	}
	username, err := token.Claims.GetSubject()
	if err != nil {
		return "", fail(err)
	}
	return username, nil
}

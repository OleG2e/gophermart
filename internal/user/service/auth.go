package service

import (
	"crypto/rsa"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gophermart/internal/user/types"
	"gophermart/pkg/config"
)

type AuthService struct {
	config *config.Config
}

func NewAuthService(config *config.Config) *AuthService {
	return &AuthService{config: config}
}

func NewUserFromForm(form types.RegisterForm) (*User, error) {
	hp, hpErr := HashPassword(form.Password)
	if hpErr != nil {
		return nil, hpErr
	}

	return NewUser(form.Login, hp), nil
}

func NewUser(login types.Login, password types.PasswordHash) *User {
	return &User{Login: login, Password: password, UUID: uuid.Must(uuid.NewV7())}
}

type User struct {
	UUID     uuid.UUID          `json:"uuid"`
	Login    types.Login        `json:"login"`
	Password types.PasswordHash `json:"-"`
}

func HashPassword(password types.PasswordPlain) (types.PasswordHash, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}

	return types.PasswordHash(bytes), nil
}

func CheckPasswordHash(password types.PasswordPlain, hash types.PasswordHash) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

type Auth struct {
	user               *User
	privateKey         *rsa.PrivateKey
	accessToken        *jwt.Token
	accessTokenEncoded types.AccessTokenEncoded
}

func (as *AuthService) NewAuth(user *User) (*Auth, error) {
	a := &Auth{user: user}

	pk, parsePkErr := as.parsePrivateKey()
	if parsePkErr != nil {
		return nil, parsePkErr
	}

	a.privateKey = pk

	a.generateAccessToken(as.config.JWT)

	encodeAtErr := a.encodeAccessToken()
	if encodeAtErr != nil {
		return nil, encodeAtErr
	}

	return a, nil
}

func (a *Auth) GetAccessTokenEncoded() types.AccessTokenEncoded {
	return a.accessTokenEncoded
}

func (a *Auth) encodeAccessToken() error {
	signedString, signTokenErr := a.accessToken.SignedString(a.privateKey)
	if signTokenErr != nil {
		return fmt.Errorf("signing access token error: %w", signTokenErr)
	}

	ate := types.AccessTokenEncoded(signedString)

	a.accessTokenEncoded = ate

	return nil
}

func (as *AuthService) EncodeAccessToken(at *jwt.Token) (*types.AccessTokenEncoded, error) {
	pk, parsePkErr := as.parsePrivateKey()
	if parsePkErr != nil {
		return nil, parsePkErr
	}

	signedString, signTokenErr := at.SignedString(pk)
	if signTokenErr != nil {
		return nil, fmt.Errorf("encode access token error: %w", signTokenErr)
	}

	ate := types.AccessTokenEncoded(signedString)

	return &ate, nil
}

func (as *AuthService) parsePrivateKey() (*rsa.PrivateKey, error) {
	keyFile := as.config.JwtPrivateKey

	parsedKey, parseFileErr := jwt.ParseRSAPrivateKeyFromPEM(keyFile)
	if parseFileErr != nil {
		return nil, fmt.Errorf("parse private key error: %w", parseFileErr)
	}

	return parsedKey, nil
}

func (a *Auth) generateAccessToken(jwtConf *config.JWT) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(jwtConf.AccessTokenTTL) * time.Second)),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		Issuer:    jwtConf.Issuer,
		Subject:   a.user.UUID.String(),
		ID:        uuid.New().String(),
		Audience:  []string{"member"},
	}

	a.accessToken = jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
}

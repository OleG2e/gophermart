package service

import (
	"fmt"
	"net/http"

	"github.com/golang-jwt/jwt/v5"
	"gophermart/internal/user/types"
	"gophermart/pkg/config"
)

const AccessTokenCookieName = "accessToken"

type CookieService struct {
	config *config.Config
}

func NewCookieService(config *config.Config) *CookieService {
	return &CookieService{config: config}
}

func (cs *CookieService) ParseAccessToken(req *http.Request) (jwt.MapClaims, error) {
	cookie, cookieErr := req.Cookie(AccessTokenCookieName)
	if cookieErr != nil {
		return nil, fmt.Errorf(`cookie "%s" not found: %w`, AccessTokenCookieName, cookieErr)
	}

	token, tokenErr := jwt.Parse(cookie.Value, func(token *jwt.Token) (any, error) {
		return jwt.ParseRSAPublicKeyFromPEM(cs.config.JwtPublicKey)
	})

	if tokenErr != nil {
		return nil, fmt.Errorf(`parse token "%s" error: %w`, AccessTokenCookieName, tokenErr)
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok {
		return claims, nil
	} else {
		return nil, fmt.Errorf(`claims token "%s" error: %w`, AccessTokenCookieName, tokenErr)
	}
}

func (cs *CookieService) BuildAccessTokenCookie(token types.AccessTokenEncoded) *http.Cookie {
	return &http.Cookie{
		Domain:   cs.config.GetDomain(),
		Name:     AccessTokenCookieName,
		Value:    string(token),
		Path:     "/",
		MaxAge:   cs.config.JWT.AccessTokenTTL,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
}

package jwt

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// 에러 정의
var (
	ErrInvalidToken     = errors.New("유효하지 않은 토큰")
	ErrExpiredToken     = errors.New("만료된 토큰")
	ErrInvalidSignature = errors.New("잘못된 서명")
	ErrInvalidClaims    = errors.New("잘못된 클레임")
	ErrEmptySecret      = errors.New("시크릿이 비어있음")
	ErrEmptyCN          = errors.New("CN이 비어있음")
)

// Claims는 JWT 토큰의 커스텀 클레임 구조체
type Claims struct {
	// Subject: 클라이언트 인증서의 CN (Common Name)
	Subject string `json:"sub"`
	// IssuedAt: 토큰 발급 시간 (Unix timestamp)
	IssuedAt int64 `json:"iat"`
	// ExpiresAt: 토큰 만료 시간 (Unix timestamp)
	ExpiresAt int64 `json:"exp"`
	// jwt.RegisteredClaims를 임베드하여 표준 클레임 지원
	jwt.RegisteredClaims
}

// TokenResponse는 토큰 발급 응답 구조체
type TokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

// GenerateToken은 JWT 토큰을 생성
// cn: 클라이언트 인증서의 Common Name
// secret: HMAC 서명에 사용할 시크릿 키 (최소 32바이트 권장)
// expiryHours: 토큰 만료 시간 (시간 단위)
func GenerateToken(cn string, secret string, expiryHours int) (string, error) {
	// 입력 검증
	if cn == "" {
		return "", ErrEmptyCN
	}
	if secret == "" {
		return "", ErrEmptySecret
	}
	if expiryHours <= 0 {
		expiryHours = 1 // 기본값 1시간
	}

	now := time.Now()
	expiresAt := now.Add(time.Duration(expiryHours) * time.Hour)

	// 클레임 생성
	claims := Claims{
		Subject:   cn,
		IssuedAt:  now.Unix(),
		ExpiresAt: expiresAt.Unix(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   cn,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			Issuer:    "mtls-auth-system",
		},
	}

	// 토큰 생성 (HS256 알고리즘)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// 서명
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		return "", fmt.Errorf("토큰 서명 실패: %w", err)
	}

	return tokenString, nil
}

// ValidateToken은 JWT 토큰을 검증하고 클레임을 반환
// tokenString: 검증할 JWT 토큰 문자열
// secret: HMAC 서명 검증에 사용할 시크릿 키
func ValidateToken(tokenString string, secret string) (*Claims, error) {
	// 입력 검증
	if tokenString == "" {
		return nil, ErrInvalidToken
	}
	if secret == "" {
		return nil, ErrEmptySecret
	}

	// 토큰 파싱 및 검증
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		// 알고리즘 검증 (HS256만 허용)
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("예상하지 않은 서명 알고리즘: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil {
		// 에러 타입에 따른 구체적인 에러 반환
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		if errors.Is(err, jwt.ErrSignatureInvalid) {
			return nil, ErrInvalidSignature
		}
		if errors.Is(err, jwt.ErrTokenMalformed) {
			return nil, ErrInvalidToken
		}
		return nil, fmt.Errorf("토큰 파싱 실패: %w", err)
	}

	// 클레임 추출
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidClaims
	}

	return claims, nil
}

// NewTokenResponse는 토큰 응답 구조체를 생성
func NewTokenResponse(token string, expirySeconds int) *TokenResponse {
	return &TokenResponse{
		AccessToken: token,
		ExpiresIn:   expirySeconds,
		TokenType:   "Bearer",
	}
}

// GetExpiryDuration은 클레임에서 남은 만료 시간을 반환
func (c *Claims) GetExpiryDuration() time.Duration {
	expiresAt := time.Unix(c.ExpiresAt, 0)
	return time.Until(expiresAt)
}

// IsExpired는 토큰이 만료되었는지 확인
func (c *Claims) IsExpired() bool {
	return time.Now().Unix() > c.ExpiresAt
}

package jwt

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/go-redis/redis/v8"
)

// 키 프리픽스
const tokenKeyPrefix = "token:"

// TokenStorage는 Redis 기반 토큰 저장소
type TokenStorage struct {
	client *redis.Client
}

// RedisConfig는 Redis 연결 설정
type RedisConfig struct {
	Host     string
	Port     int
	Password string
	DB       int
}

// NewTokenStorage는 새로운 토큰 저장소를 생성
func NewTokenStorage(cfg RedisConfig) (*TokenStorage, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     10,
		MinIdleConns: 2,
	})

	// 연결 테스트
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("Redis 연결 실패: %w", err)
	}

	log.Printf("[INFO] jwt/storage: Redis 연결 성공 (%s:%d)", cfg.Host, cfg.Port)

	return &TokenStorage{client: client}, nil
}

// SaveToken은 토큰을 Redis에 저장
// cn: 클라이언트 CN (키로 사용)
// token: JWT 토큰 문자열
// expiry: 만료 시간 (TTL)
func (s *TokenStorage) SaveToken(ctx context.Context, cn, token string, expiry time.Duration) error {
	key := tokenKeyPrefix + cn

	err := s.client.Set(ctx, key, token, expiry).Err()
	if err != nil {
		return fmt.Errorf("토큰 저장 실패: %w", err)
	}

	log.Printf("[INFO] jwt/storage: 토큰 저장 완료 (CN: %s, TTL: %v)", cn, expiry)
	return nil
}

// GetToken은 Redis에서 토큰을 조회
// 토큰이 없으면 빈 문자열 반환
func (s *TokenStorage) GetToken(ctx context.Context, cn string) (string, error) {
	key := tokenKeyPrefix + cn

	token, err := s.client.Get(ctx, key).Result()
	if err == redis.Nil {
		// 키가 존재하지 않음
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("토큰 조회 실패: %w", err)
	}

	return token, nil
}

// DeleteToken은 Redis에서 토큰을 삭제
func (s *TokenStorage) DeleteToken(ctx context.Context, cn string) error {
	key := tokenKeyPrefix + cn

	err := s.client.Del(ctx, key).Err()
	if err != nil {
		return fmt.Errorf("토큰 삭제 실패: %w", err)
	}

	log.Printf("[INFO] jwt/storage: 토큰 삭제 완료 (CN: %s)", cn)
	return nil
}

// ExistsToken은 토큰이 존재하는지 확인
func (s *TokenStorage) ExistsToken(ctx context.Context, cn string) (bool, error) {
	key := tokenKeyPrefix + cn

	result, err := s.client.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("토큰 존재 확인 실패: %w", err)
	}

	return result > 0, nil
}

// RefreshTTL은 토큰의 TTL을 갱신
func (s *TokenStorage) RefreshTTL(ctx context.Context, cn string, expiry time.Duration) error {
	key := tokenKeyPrefix + cn

	err := s.client.Expire(ctx, key, expiry).Err()
	if err != nil {
		return fmt.Errorf("TTL 갱신 실패: %w", err)
	}

	return nil
}

// Close는 Redis 연결을 종료
func (s *TokenStorage) Close() error {
	if s.client != nil {
		return s.client.Close()
	}
	return nil
}

// HealthCheck는 Redis 연결 상태를 확인
func (s *TokenStorage) HealthCheck(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

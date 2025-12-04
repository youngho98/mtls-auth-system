package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/youngho98/mtls-auth-system/pkg/config"
	"github.com/youngho98/mtls-auth-system/pkg/jwt"
	"github.com/youngho98/mtls-auth-system/pkg/mtls"
)

// 전역 변수
var (
	cfg          *config.AuthServerConfig
	tokenStorage *jwt.TokenStorage
)

// ErrorResponse는 에러 응답 구조체
type ErrorResponse struct {
	Error string `json:"error"`
}

func main() {
	// 설정 파일 경로 (환경 변수로 오버라이드 가능)
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/auth-server.yaml"
	}

	// 설정 로드
	var err error
	cfg, err = config.LoadAuthServerConfig(configPath)
	if err != nil {
		log.Fatalf("[ERROR] auth-server: 설정 로드 실패: %v", err)
	}

	log.Printf("[INFO] auth-server: 설정 로드 완료 (port: %d)", cfg.Port)

	// JWT 시크릿 환경 변수 오버라이드
	if envSecret := os.Getenv("JWT_SECRET"); envSecret != "" {
		cfg.JWTSecret = envSecret
		log.Printf("[INFO] auth-server: JWT 시크릿 환경 변수에서 로드")
	}

	// Redis 연결
	redisConfig := jwt.RedisConfig{
		Host:     cfg.Redis.Host,
		Port:     cfg.Redis.Port,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	}

	tokenStorage, err = jwt.NewTokenStorage(redisConfig)
	if err != nil {
		log.Fatalf("[ERROR] auth-server: Redis 연결 실패: %v", err)
	}
	defer tokenStorage.Close()

	// mTLS 설정
	tlsConfig, err := mtls.SetupServerTLS(
		cfg.TLS.CertFile,
		cfg.TLS.KeyFile,
		cfg.TLS.CAFile,
	)
	if err != nil {
		log.Fatalf("[ERROR] auth-server: TLS 설정 실패: %v", err)
	}

	// HTTP 라우터 설정
	mux := http.NewServeMux()
	mux.HandleFunc("/token", handleToken)
	mux.HandleFunc("/health", handleHealth)

	// HTTPS 서버 생성
	server := &http.Server{
		Addr:      fmt.Sprintf(":%d", cfg.Port),
		Handler:   mux,
		TLSConfig: tlsConfig,
		// 타임아웃 설정
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// 헬스체크 전용 HTTP 서버 (mTLS 없이 접근 가능)
	go func() {
		healthMux := http.NewServeMux()
		healthMux.HandleFunc("/health", handleHealthSimple)
		healthAddr := ":8080"
		log.Printf("[INFO] auth-server: 헬스체크 HTTP 서버 시작 (http://localhost%s/health)", healthAddr)
		if err := http.ListenAndServe(healthAddr, healthMux); err != nil {
			log.Printf("[ERROR] auth-server: 헬스체크 서버 시작 실패: %v", err)
		}
	}()

	// 서버 시작
	log.Printf("[INFO] auth-server: mTLS 서버 시작 (https://localhost:%d)", cfg.Port)
	log.Printf("[INFO] auth-server: 엔드포인트 - POST /token, GET /health")

	// TLS 서버 시작 (인증서는 TLSConfig에서 이미 로드됨)
	if err := server.ListenAndServeTLS("", ""); err != nil {
		log.Fatalf("[ERROR] auth-server: 서버 시작 실패: %v", err)
	}
}

// handleHealthSimple은 간단한 헬스체크 (Docker 헬스체크용)
func handleHealthSimple(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := tokenStorage.HealthCheck(ctx); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("unhealthy"))
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

// handleToken은 JWT 토큰 발급을 처리
func handleToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendError(w, http.StatusMethodNotAllowed, "POST 메서드만 허용됩니다")
		return
	}

	// mTLS에서 클라이언트 인증서 CN 추출
	cn, err := getClientCN(r.TLS)
	if err != nil {
		log.Printf("[ERROR] auth-server: 클라이언트 CN 추출 실패: %v", err)
		sendError(w, http.StatusUnauthorized, "클라이언트 인증서가 유효하지 않습니다")
		return
	}

	log.Printf("[INFO] auth-server: 토큰 요청 (CN: %s)", cn)

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Redis에서 기존 토큰 확인
	existingToken, err := tokenStorage.GetToken(ctx, cn)
	if err != nil {
		log.Printf("[ERROR] auth-server: Redis 조회 실패: %v", err)
		sendError(w, http.StatusInternalServerError, "토큰 조회 실패")
		return
	}

	// 기존 토큰이 있으면 검증 후 반환
	if existingToken != "" {
		claims, err := jwt.ValidateToken(existingToken, cfg.JWTSecret)
		if err == nil && !claims.IsExpired() {
			log.Printf("[INFO] auth-server: 기존 토큰 반환 (CN: %s)", cn)
			sendTokenResponse(w, existingToken, int(claims.GetExpiryDuration().Seconds()))
			return
		}
		// 토큰이 만료되었거나 유효하지 않으면 삭제
		log.Printf("[INFO] auth-server: 기존 토큰 만료/무효, 새 토큰 생성 (CN: %s)", cn)
		tokenStorage.DeleteToken(ctx, cn)
	}

	// 새 토큰 생성
	expiryHours := 1 // 1시간
	token, err := jwt.GenerateToken(cn, cfg.JWTSecret, expiryHours)
	if err != nil {
		log.Printf("[ERROR] auth-server: 토큰 생성 실패: %v", err)
		sendError(w, http.StatusInternalServerError, "토큰 생성 실패")
		return
	}

	// Redis에 저장
	expiry := time.Duration(expiryHours) * time.Hour
	if err := tokenStorage.SaveToken(ctx, cn, token, expiry); err != nil {
		log.Printf("[ERROR] auth-server: 토큰 저장 실패: %v", err)
		sendError(w, http.StatusInternalServerError, "토큰 저장 실패")
		return
	}

	log.Printf("[INFO] auth-server: 새 토큰 발급 완료 (CN: %s)", cn)
	sendTokenResponse(w, token, expiryHours*3600)
}

// handleHealth는 헬스체크를 처리
func handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendError(w, http.StatusMethodNotAllowed, "GET 메서드만 허용됩니다")
		return
	}

	// Redis 연결 상태 확인
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := tokenStorage.HealthCheck(ctx); err != nil {
		log.Printf("[WARN] auth-server: Redis 헬스체크 실패: %v", err)
		sendJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "unhealthy",
			"redis":  "disconnected",
		})
		return
	}

	sendJSON(w, http.StatusOK, map[string]string{
		"status": "healthy",
		"redis":  "connected",
	})
}

// getClientCN은 TLS 연결에서 클라이언트 인증서의 CN을 추출
func getClientCN(tlsState *tls.ConnectionState) (string, error) {
	if tlsState == nil {
		return "", fmt.Errorf("TLS 연결 상태가 없습니다")
	}

	if len(tlsState.PeerCertificates) == 0 {
		return "", fmt.Errorf("클라이언트 인증서가 없습니다")
	}

	// 첫 번째 인증서가 클라이언트 인증서
	clientCert := tlsState.PeerCertificates[0]
	cn := clientCert.Subject.CommonName

	if cn == "" {
		return "", fmt.Errorf("클라이언트 인증서에 CN이 없습니다")
	}

	return cn, nil
}

// sendTokenResponse는 토큰 응답을 전송
func sendTokenResponse(w http.ResponseWriter, token string, expiresIn int) {
	response := jwt.NewTokenResponse(token, expiresIn)
	sendJSON(w, http.StatusOK, response)
}

// sendJSON은 JSON 응답을 전송
func sendJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// sendError는 에러 응답을 전송
func sendError(w http.ResponseWriter, status int, message string) {
	sendJSON(w, status, ErrorResponse{Error: message})
}

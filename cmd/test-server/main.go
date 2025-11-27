package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/youngho98/mtls-auth-system/pkg/config"
	"github.com/youngho98/mtls-auth-system/pkg/jwt"
)

// 전역 설정
var cfg *config.TestServerConfig

// ErrorResponse는 에러 응답 구조체
type ErrorResponse struct {
	Error string `json:"error"`
}

// DataResponse는 데이터 응답 구조체
type DataResponse struct {
	Message string     `json:"message"`
	Data    DataDetail `json:"data"`
}

// DataDetail은 데이터 상세 구조체
type DataDetail struct {
	Timestamp string `json:"timestamp"`
	Server    string `json:"server"`
	Client    string `json:"client,omitempty"`
}

func main() {
	// 설정 파일 경로 (환경 변수로 오버라이드 가능)
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/test-server.yaml"
	}

	// 설정 로드
	var err error
	cfg, err = config.LoadTestServerConfig(configPath)
	if err != nil {
		log.Fatalf("[ERROR] test-server: 설정 로드 실패: %v", err)
	}

	log.Printf("[INFO] test-server: 설정 로드 완료 (port: %d)", cfg.Port)

	// JWT 시크릿 환경 변수 오버라이드
	if envSecret := os.Getenv("JWT_SECRET"); envSecret != "" {
		cfg.JWTSecret = envSecret
		log.Printf("[INFO] test-server: JWT 시크릿 환경 변수에서 로드")
	}

	// HTTP 라우터 설정
	mux := http.NewServeMux()
	mux.HandleFunc("/api/data", handleData)
	mux.HandleFunc("/health", handleHealth)

	// HTTPS 서버 생성
	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Port),
		Handler: mux,
		// 타임아웃 설정
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// 서버 시작
	log.Printf("[INFO] test-server: HTTPS 서버 시작 (https://localhost:%d)", cfg.Port)
	log.Printf("[INFO] test-server: 엔드포인트 - GET /api/data, GET /health")

	// TLS 서버 시작
	if err := server.ListenAndServeTLS(cfg.TLS.CertFile, cfg.TLS.KeyFile); err != nil {
		log.Fatalf("[ERROR] test-server: 서버 시작 실패: %v", err)
	}
}

// handleData는 보호된 데이터 엔드포인트를 처리
func handleData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendError(w, http.StatusMethodNotAllowed, "GET 메서드만 허용됩니다")
		return
	}

	// Authorization 헤더에서 Bearer 토큰 추출
	token, err := extractBearerToken(r)
	if err != nil {
		log.Printf("[WARN] test-server: 토큰 추출 실패: %v", err)
		sendError(w, http.StatusUnauthorized, "Authorization 헤더가 필요합니다")
		return
	}

	// JWT 토큰 검증
	claims, err := jwt.ValidateToken(token, cfg.JWTSecret)
	if err != nil {
		log.Printf("[WARN] test-server: 토큰 검증 실패: %v", err)

		// 에러 타입에 따른 메시지
		switch err {
		case jwt.ErrExpiredToken:
			sendError(w, http.StatusUnauthorized, "토큰이 만료되었습니다")
		case jwt.ErrInvalidSignature:
			sendError(w, http.StatusUnauthorized, "토큰 서명이 유효하지 않습니다")
		default:
			sendError(w, http.StatusUnauthorized, "유효하지 않은 토큰입니다")
		}
		return
	}

	log.Printf("[INFO] test-server: 인증 성공 (CN: %s)", claims.Subject)

	// 성공 응답
	response := DataResponse{
		Message: "성공!",
		Data: DataDetail{
			Timestamp: time.Now().Format(time.RFC3339),
			Server:    "test-server",
			Client:    claims.Subject,
		},
	}

	sendJSON(w, http.StatusOK, response)
}

// handleHealth는 헬스체크를 처리
func handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendError(w, http.StatusMethodNotAllowed, "GET 메서드만 허용됩니다")
		return
	}

	sendJSON(w, http.StatusOK, map[string]string{
		"status": "healthy",
		"server": "test-server",
	})
}

// extractBearerToken은 Authorization 헤더에서 Bearer 토큰을 추출
func extractBearerToken(r *http.Request) (string, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return "", fmt.Errorf("Authorization 헤더가 없습니다")
	}

	// "Bearer " 접두사 확인
	const bearerPrefix = "Bearer "
	if !strings.HasPrefix(authHeader, bearerPrefix) {
		return "", fmt.Errorf("Bearer 토큰 형식이 아닙니다")
	}

	token := strings.TrimPrefix(authHeader, bearerPrefix)
	if token == "" {
		return "", fmt.Errorf("토큰이 비어있습니다")
	}

	return token, nil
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

package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/youngho98/mtls-auth-system/pkg/config"
)

// 전역 설정
var cfg *config.TestClientConfig

// mTLS 클라이언트
var mtlsClient *http.Client

// 일반 HTTPS 클라이언트
var httpsClient *http.Client

// TokenResponse는 auth-server의 토큰 응답
type TokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

// TestResponse는 테스트 결과 응답
type TestResponse struct {
	Success      bool        `json:"success"`
	TokenStep    *StepResult `json:"token_step"`
	DataStep     *StepResult `json:"data_step"`
	ErrorMessage string      `json:"error_message,omitempty"`
}

// StepResult는 각 단계의 결과
type StepResult struct {
	Success  bool        `json:"success"`
	Status   int         `json:"status"`
	Duration string      `json:"duration"`
	Data     interface{} `json:"data,omitempty"`
	Error    string      `json:"error,omitempty"`
}

func main() {
	// 설정 파일 경로
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/test-client.yaml"
	}

	// 설정 로드
	var err error
	cfg, err = config.LoadTestClientConfig(configPath)
	if err != nil {
		log.Fatalf("[ERROR] test-client: 설정 로드 실패: %v", err)
	}

	log.Printf("[INFO] test-client: 설정 로드 완료 (port: %d)", cfg.Port)

	// mTLS 클라이언트 설정 (auth-server 연결용)
	mtlsClient, err = setupMTLSClient()
	if err != nil {
		log.Fatalf("[ERROR] test-client: mTLS 클라이언트 설정 실패: %v", err)
	}

	// 일반 HTTPS 클라이언트 설정 (test-server 연결용)
	httpsClient, err = setupHTTPSClient()
	if err != nil {
		log.Fatalf("[ERROR] test-client: HTTPS 클라이언트 설정 실패: %v", err)
	}

	// HTTP 라우터 설정
	mux := http.NewServeMux()

	// API 엔드포인트
	mux.HandleFunc("/api/test", handleTest)
	mux.HandleFunc("/health", handleHealth)

	// 정적 파일 제공
	staticDir := "web/static"
	if envStatic := os.Getenv("STATIC_DIR"); envStatic != "" {
		staticDir = envStatic
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir))))

	// 루트 경로 - client.html 제공
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		indexPath := filepath.Join(staticDir, "client.html")
		http.ServeFile(w, r, indexPath)
	})

	// 서버 시작
	addr := fmt.Sprintf(":%d", cfg.Port)
	log.Printf("[INFO] test-client: 웹 서버 시작 (http://localhost%s)", addr)

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[ERROR] test-client: 서버 시작 실패: %v", err)
	}
}

// setupMTLSClient는 mTLS 클라이언트를 설정
func setupMTLSClient() (*http.Client, error) {
	// 클라이언트 인증서 로드
	cert, err := tls.LoadX509KeyPair(cfg.TLS.CertFile, cfg.TLS.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("클라이언트 인증서 로드 실패: %w", err)
	}
	log.Printf("[INFO] test-client: 클라이언트 인증서 로드 완료")

	// CA 인증서 로드
	caCert, err := os.ReadFile(cfg.TLS.CAFile)
	if err != nil {
		return nil, fmt.Errorf("CA 인증서 읽기 실패: %w", err)
	}

	caPool := x509.NewCertPool()
	if !caPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("CA 인증서 풀 추가 실패")
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      caPool,
		MinVersion:   tls.VersionTLS12,
	}

	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		},
	}, nil
}

// setupHTTPSClient는 일반 HTTPS 클라이언트를 설정
func setupHTTPSClient() (*http.Client, error) {
	// CA 인증서 로드
	caCert, err := os.ReadFile(cfg.TLS.CAFile)
	if err != nil {
		return nil, fmt.Errorf("CA 인증서 읽기 실패: %w", err)
	}

	caPool := x509.NewCertPool()
	if !caPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("CA 인증서 풀 추가 실패")
	}

	tlsConfig := &tls.Config{
		RootCAs:    caPool,
		MinVersion: tls.VersionTLS12,
	}

	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		},
	}, nil
}

// handleTest는 전체 테스트 플로우를 처리
func handleTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendError(w, http.StatusMethodNotAllowed, "POST 메서드만 허용됩니다")
		return
	}

	log.Printf("[INFO] test-client: 테스트 요청 시작")

	response := &TestResponse{
		Success: false,
	}

	// Step 1: auth-server에서 토큰 획득 (mTLS)
	tokenResult := requestToken()
	response.TokenStep = tokenResult

	if !tokenResult.Success {
		response.ErrorMessage = "토큰 획득 실패"
		sendJSON(w, http.StatusOK, response)
		return
	}

	// 토큰 추출
	tokenData, ok := tokenResult.Data.(map[string]interface{})
	if !ok {
		response.ErrorMessage = "토큰 응답 파싱 실패"
		sendJSON(w, http.StatusOK, response)
		return
	}

	accessToken, ok := tokenData["access_token"].(string)
	if !ok || accessToken == "" {
		response.ErrorMessage = "access_token이 없습니다"
		sendJSON(w, http.StatusOK, response)
		return
	}

	// Step 2: test-server에서 데이터 조회 (Bearer 토큰)
	dataResult := requestData(accessToken)
	response.DataStep = dataResult

	if !dataResult.Success {
		response.ErrorMessage = "데이터 조회 실패"
		sendJSON(w, http.StatusOK, response)
		return
	}

	// 전체 성공
	response.Success = true
	log.Printf("[INFO] test-client: 테스트 요청 완료 (성공)")
	sendJSON(w, http.StatusOK, response)
}

// requestToken은 auth-server에서 토큰을 요청
func requestToken() *StepResult {
	start := time.Now()
	result := &StepResult{Success: false}

	url := cfg.AuthServerURL + "/token"
	log.Printf("[INFO] test-client: 토큰 요청 -> %s", url)

	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		result.Error = fmt.Sprintf("요청 생성 실패: %v", err)
		result.Duration = time.Since(start).String()
		return result
	}

	resp, err := mtlsClient.Do(req)
	if err != nil {
		result.Error = fmt.Sprintf("요청 실패: %v", err)
		result.Duration = time.Since(start).String()
		log.Printf("[ERROR] test-client: 토큰 요청 실패: %v", err)
		return result
	}
	defer resp.Body.Close()

	result.Status = resp.StatusCode
	result.Duration = time.Since(start).String()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		result.Error = fmt.Sprintf("응답 읽기 실패: %v", err)
		return result
	}

	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		result.Error = fmt.Sprintf("JSON 파싱 실패: %v", err)
		return result
	}

	result.Data = data

	if resp.StatusCode != http.StatusOK {
		result.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))
		return result
	}

	result.Success = true
	log.Printf("[INFO] test-client: 토큰 획득 성공 (%s)", result.Duration)
	return result
}

// requestData는 test-server에서 데이터를 요청
func requestData(token string) *StepResult {
	start := time.Now()
	result := &StepResult{Success: false}

	url := cfg.TestServerURL + "/api/data"
	log.Printf("[INFO] test-client: 데이터 요청 -> %s", url)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		result.Error = fmt.Sprintf("요청 생성 실패: %v", err)
		result.Duration = time.Since(start).String()
		return result
	}

	// Bearer 토큰 헤더 추가
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := httpsClient.Do(req)
	if err != nil {
		result.Error = fmt.Sprintf("요청 실패: %v", err)
		result.Duration = time.Since(start).String()
		log.Printf("[ERROR] test-client: 데이터 요청 실패: %v", err)
		return result
	}
	defer resp.Body.Close()

	result.Status = resp.StatusCode
	result.Duration = time.Since(start).String()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		result.Error = fmt.Sprintf("응답 읽기 실패: %v", err)
		return result
	}

	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		result.Error = fmt.Sprintf("JSON 파싱 실패: %v", err)
		return result
	}

	result.Data = data

	if resp.StatusCode != http.StatusOK {
		result.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))
		return result
	}

	result.Success = true
	log.Printf("[INFO] test-client: 데이터 조회 성공 (%s)", result.Duration)
	return result
}

// handleHealth는 헬스체크를 처리
func handleHealth(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, http.StatusOK, map[string]string{
		"status": "healthy",
		"server": "test-client",
	})
}

// sendJSON은 JSON 응답을 전송
func sendJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// sendError는 에러 응답을 전송
func sendError(w http.ResponseWriter, status int, message string) {
	sendJSON(w, status, map[string]string{"error": message})
}

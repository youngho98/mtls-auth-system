package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/youngho98/mtls-auth-system/pkg/cert"
	"github.com/youngho98/mtls-auth-system/pkg/config"
)

// 전역 설정
var cfg *config.CertIssuerConfig

// IssueRequest는 인증서 발급 요청 구조체
type IssueRequest struct {
	CN           string   `json:"cn"`
	O            string   `json:"o"`
	OU           string   `json:"ou"`
	ValidityDays int      `json:"validity_days"`
	DNSNames     []string `json:"dns_names"`       // 추가 DNS 이름 (SAN)
	SaveToServer bool     `json:"save_to_server"`  // 서버에 파일로 저장할지 여부
	OutputDir    string   `json:"output_dir"`      // 저장 디렉토리
}

// ErrorResponse는 에러 응답 구조체
type ErrorResponse struct {
	Error string `json:"error"`
}

// SuccessResponse는 성공 응답 구조체
type SuccessResponse struct {
	Message string `json:"message"`
}

func main() {
	// 설정 파일 경로 (환경 변수로 오버라이드 가능)
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/cert-issuer.yaml"
	}

	// 설정 로드
	var err error
	cfg, err = config.LoadCertIssuerConfig(configPath)
	if err != nil {
		log.Fatalf("[ERROR] cert-issuer: 설정 로드 실패: %v", err)
	}

	log.Printf("[INFO] cert-issuer: 설정 로드 완료 (port: %d)", cfg.Port)

	// CA 디렉토리 생성
	if err := os.MkdirAll(cfg.CAPath, 0755); err != nil {
		log.Fatalf("[ERROR] cert-issuer: CA 디렉토리 생성 실패: %v", err)
	}

	// HTTP 라우터 설정
	mux := http.NewServeMux()

	// API 라우트
	mux.HandleFunc("/api/ca/generate", handleGenerateCA)
	mux.HandleFunc("/api/ca/status", handleCAStatus)
	mux.HandleFunc("/api/cert/issue", handleIssueCert)
	mux.HandleFunc("/health", handleHealth)

	// 정적 파일 제공
	staticDir := "web/static"
	if envStatic := os.Getenv("STATIC_DIR"); envStatic != "" {
		staticDir = envStatic
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir))))

	// 루트 경로 - index.html 제공
	mux.HandleFunc("/", handleIndex)

	// 서버 시작
	addr := fmt.Sprintf(":%d", cfg.Port)
	log.Printf("[INFO] cert-issuer: 서버 시작 (http://localhost%s)", addr)

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[ERROR] cert-issuer: 서버 시작 실패: %v", err)
	}
}

// handleIndex는 메인 페이지를 제공
func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	staticDir := "web/static"
	if envStatic := os.Getenv("STATIC_DIR"); envStatic != "" {
		staticDir = envStatic
	}

	indexPath := filepath.Join(staticDir, "index.html")
	http.ServeFile(w, r, indexPath)
}

// handleGenerateCA는 Root CA를 생성
func handleGenerateCA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendError(w, http.StatusMethodNotAllowed, "POST 메서드만 허용됩니다")
		return
	}

	log.Printf("[INFO] cert-issuer: CA 생성 요청")

	// CA가 이미 존재하는지 확인
	if cert.CAExists(cfg.CAPath) {
		sendError(w, http.StatusBadRequest, "CA가 이미 존재합니다")
		return
	}

	// CA 설정
	caConfig := cert.CAConfig{
		Path:               cfg.CAPath,
		Organization:       "MyOrg",
		OrganizationalUnit: "Certificate Authority",
		Country:            "KR",
		CommonName:         "MyOrg Root CA",
	}

	// CA 생성
	if err := cert.GenerateCA(caConfig); err != nil {
		log.Printf("[ERROR] cert-issuer: CA 생성 실패: %v", err)
		sendError(w, http.StatusInternalServerError, fmt.Sprintf("CA 생성 실패: %v", err))
		return
	}

	log.Printf("[INFO] cert-issuer: CA 생성 완료")
	sendJSON(w, http.StatusOK, SuccessResponse{Message: "CA가 성공적으로 생성되었습니다"})
}

// handleCAStatus는 CA 상태를 반환
func handleCAStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendError(w, http.StatusMethodNotAllowed, "GET 메서드만 허용됩니다")
		return
	}

	exists := cert.CAExists(cfg.CAPath)
	response := map[string]bool{"exists": exists}
	sendJSON(w, http.StatusOK, response)
}

// handleIssueCert는 인증서를 발급
func handleIssueCert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendError(w, http.StatusMethodNotAllowed, "POST 메서드만 허용됩니다")
		return
	}

	// 요청 파싱
	var req IssueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("[WARN] cert-issuer: 잘못된 요청 형식: %v", err)
		sendError(w, http.StatusBadRequest, "잘못된 JSON 형식입니다")
		return
	}

	// 입력 검증
	if req.CN == "" {
		sendError(w, http.StatusBadRequest, "CN(Common Name)은 필수입니다")
		return
	}
	if req.O == "" {
		req.O = "MyOrg"
	}
	if req.OU == "" {
		req.OU = "Engineering"
	}
	if req.ValidityDays <= 0 {
		req.ValidityDays = 365
	}

	log.Printf("[INFO] cert-issuer: 인증서 발급 요청 (CN: %s, O: %s, OU: %s, 유효기간: %d일, DNS: %v, 서버저장: %v)",
		req.CN, req.O, req.OU, req.ValidityDays, req.DNSNames, req.SaveToServer)

	// CA 존재 확인
	if !cert.CAExists(cfg.CAPath) {
		sendError(w, http.StatusBadRequest, "CA가 존재하지 않습니다. 먼저 CA를 생성하세요")
		return
	}

	// 인증서 발급 옵션 설정
	opts := cert.IssueCertificateOptions{
		CAPath:       cfg.CAPath,
		CN:           req.CN,
		O:            req.O,
		OU:           req.OU,
		ValidDays:    req.ValidityDays,
		DNSNames:     req.DNSNames,
		SaveToServer: req.SaveToServer,
		OutputDir:    req.OutputDir,
	}

	// 인증서 발급
	result, err := cert.IssueCertificateWithOptions(opts)
	if err != nil {
		log.Printf("[ERROR] cert-issuer: 인증서 발급 실패: %v", err)
		sendError(w, http.StatusInternalServerError, fmt.Sprintf("인증서 발급 실패: %v", err))
		return
	}

	// 서버에 저장한 경우 JSON 응답
	if req.SaveToServer {
		log.Printf("[INFO] cert-issuer: 인증서 서버 저장 완료 (CN: %s, 경로: %s)", req.CN, req.OutputDir)
		sendJSON(w, http.StatusOK, SuccessResponse{Message: fmt.Sprintf("인증서가 %s에 저장되었습니다", req.OutputDir)})
		return
	}

	// ZIP 파일 생성
	zipBuffer, err := createZipFile(req.CN, result.CertPEM, result.KeyPEM)
	if err != nil {
		log.Printf("[ERROR] cert-issuer: ZIP 파일 생성 실패: %v", err)
		sendError(w, http.StatusInternalServerError, "ZIP 파일 생성 실패")
		return
	}

	// ZIP 파일 응답
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s-cert.zip\"", req.CN))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", zipBuffer.Len()))
	w.Write(zipBuffer.Bytes())

	log.Printf("[INFO] cert-issuer: 인증서 발급 완료 (CN: %s)", req.CN)
}

// createZipFile은 인증서와 키를 ZIP 파일로 묶음
func createZipFile(cn string, certPEM, keyPEM []byte) (*bytes.Buffer, error) {
	buf := new(bytes.Buffer)
	zipWriter := zip.NewWriter(buf)

	// cert.pem 추가
	certFile, err := zipWriter.Create("cert.pem")
	if err != nil {
		return nil, fmt.Errorf("cert.pem 생성 실패: %w", err)
	}
	if _, err := certFile.Write(certPEM); err != nil {
		return nil, fmt.Errorf("cert.pem 쓰기 실패: %w", err)
	}

	// key.pem 추가
	keyFile, err := zipWriter.Create("key.pem")
	if err != nil {
		return nil, fmt.Errorf("key.pem 생성 실패: %w", err)
	}
	if _, err := keyFile.Write(keyPEM); err != nil {
		return nil, fmt.Errorf("key.pem 쓰기 실패: %w", err)
	}

	if err := zipWriter.Close(); err != nil {
		return nil, fmt.Errorf("ZIP 닫기 실패: %w", err)
	}

	return buf, nil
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

// handleHealth는 헬스 체크 엔드포인트
func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

package cert

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

const (
	// RSA 키 크기 (비트)
	keySize = 2048
	// CA 인증서 유효기간 (년)
	caValidityYears = 10
	// 기본 CA 저장 경로
	defaultCAPath = "certs/ca"
	// CA 인증서 파일명
	caCertFile = "ca.pem"
	// CA 개인키 파일명
	caKeyFile = "ca-key.pem"
)

// CAConfig는 CA 생성 시 사용할 설정
type CAConfig struct {
	// CA 저장 경로 (기본값: certs/ca)
	Path string
	// 조직명
	Organization string
	// 조직 단위
	OrganizationalUnit string
	// 국가 코드
	Country string
	// Common Name
	CommonName string
}

// DefaultCAConfig는 기본 CA 설정을 반환
func DefaultCAConfig() CAConfig {
	return CAConfig{
		Path:               defaultCAPath,
		Organization:       "MyOrg",
		OrganizationalUnit: "Certificate Authority",
		Country:            "KR",
		CommonName:         "MyOrg Root CA",
	}
}

// GenerateCA는 자체 서명된 Root CA 인증서와 개인키를 생성
// 이미 CA가 존재하면 에러를 반환
func GenerateCA(config CAConfig) error {
	if config.Path == "" {
		config.Path = defaultCAPath
	}

	certPath := filepath.Join(config.Path, caCertFile)
	keyPath := filepath.Join(config.Path, caKeyFile)

	// 이미 CA가 존재하는지 확인
	if _, err := os.Stat(certPath); err == nil {
		return fmt.Errorf("CA 인증서가 이미 존재합니다: %s", certPath)
	}
	if _, err := os.Stat(keyPath); err == nil {
		return fmt.Errorf("CA 개인키가 이미 존재합니다: %s", keyPath)
	}

	// 디렉토리 생성
	if err := os.MkdirAll(config.Path, 0755); err != nil {
		return fmt.Errorf("CA 디렉토리 생성 실패: %w", err)
	}

	// RSA 2048비트 개인키 생성
	privateKey, err := rsa.GenerateKey(rand.Reader, keySize)
	if err != nil {
		return fmt.Errorf("RSA 키 생성 실패: %w", err)
	}

	// 시리얼 넘버 생성 (랜덤 128비트)
	serialNumber, err := generateSerialNumber()
	if err != nil {
		return fmt.Errorf("시리얼 넘버 생성 실패: %w", err)
	}

	now := time.Now()

	// CA 인증서 템플릿 생성
	caTemplate := &x509.Certificate{
		// SerialNumber: 인증서 고유 식별자
		// CA가 발급하는 각 인증서는 고유한 시리얼 넘버를 가져야 함
		SerialNumber: serialNumber,

		// Subject: 인증서 소유자 정보
		Subject: pkix.Name{
			CommonName:         config.CommonName,         // CN: 인증서 이름
			Organization:       []string{config.Organization}, // O: 조직명
			OrganizationalUnit: []string{config.OrganizationalUnit}, // OU: 조직 단위
			Country:            []string{config.Country},  // C: 국가 코드
		},

		// NotBefore/NotAfter: 인증서 유효 기간
		NotBefore: now,
		NotAfter:  now.AddDate(caValidityYears, 0, 0),

		// KeyUsage: 키 사용 용도
		// KeyUsageCertSign: 다른 인증서에 서명할 수 있음
		// KeyUsageCRLSign: 인증서 폐기 목록(CRL)에 서명할 수 있음
		// KeyUsageDigitalSignature: 디지털 서명에 사용 가능
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,

		// ExtKeyUsage: 확장 키 사용 용도 (CA는 보통 설정하지 않음)

		// BasicConstraintsValid: Basic Constraints 확장을 활성화
		BasicConstraintsValid: true,

		// IsCA: 이 인증서가 CA임을 표시
		// true로 설정하면 다른 인증서를 서명할 수 있음
		IsCA: true,

		// MaxPathLen: CA 체인의 최대 깊이
		// 0은 이 CA가 최종 인증서만 발급할 수 있음을 의미
		// -1은 제한 없음 (MaxPathLenZero가 false일 때)
		MaxPathLen:     0,
		MaxPathLenZero: true,
	}

	// 자체 서명된 인증서 생성
	// 부모와 자식이 동일 = 자체 서명
	certDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &privateKey.PublicKey, privateKey)
	if err != nil {
		return fmt.Errorf("CA 인증서 생성 실패: %w", err)
	}

	// 인증서를 PEM 형식으로 저장
	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})
	if err := os.WriteFile(certPath, certPEM, 0644); err != nil {
		return fmt.Errorf("CA 인증서 저장 실패: %w", err)
	}

	// 개인키를 PEM 형식으로 저장 (PKCS#1 형식)
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	})
	// 개인키는 소유자만 읽을 수 있도록 권한 설정
	if err := os.WriteFile(keyPath, keyPEM, 0600); err != nil {
		return fmt.Errorf("CA 개인키 저장 실패: %w", err)
	}

	return nil
}

// LoadCA는 파일에서 CA 인증서와 개인키를 로드
func LoadCA(caPath string) (*x509.Certificate, *rsa.PrivateKey, error) {
	if caPath == "" {
		caPath = defaultCAPath
	}

	certPath := filepath.Join(caPath, caCertFile)
	keyPath := filepath.Join(caPath, caKeyFile)

	// CA 인증서 로드
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, fmt.Errorf("CA 인증서 읽기 실패: %w", err)
	}

	certBlock, _ := pem.Decode(certPEM)
	if certBlock == nil {
		return nil, nil, fmt.Errorf("CA 인증서 PEM 디코딩 실패")
	}

	caCert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("CA 인증서 파싱 실패: %w", err)
	}

	// CA 개인키 로드
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("CA 개인키 읽기 실패: %w", err)
	}

	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, nil, fmt.Errorf("CA 개인키 PEM 디코딩 실패")
	}

	caKey, err := x509.ParsePKCS1PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("CA 개인키 파싱 실패: %w", err)
	}

	return caCert, caKey, nil
}

// CertificateResult는 발급된 인증서 결과
type CertificateResult struct {
	// CertPEM: PEM 인코딩된 인증서
	CertPEM []byte
	// KeyPEM: PEM 인코딩된 개인키
	KeyPEM []byte
}

// IssueCertificateOptions는 인증서 발급 옵션
type IssueCertificateOptions struct {
	CAPath       string
	CN           string
	O            string
	OU           string
	ValidDays    int
	DNSNames     []string // 추가 DNS 이름 (SAN)
	SaveToServer bool     // 서버에 파일로 저장할지 여부
	OutputDir    string   // 저장 디렉토리 (SaveToServer가 true일 때)
}

// IssueCertificate는 CA로 서명된 도메인 인증서를 발급
// 파일로 저장하지 않고 PEM 바이트로 반환
func IssueCertificate(caPath, cn, o, ou string, validDays int) (*CertificateResult, error) {
	return IssueCertificateWithOptions(IssueCertificateOptions{
		CAPath:    caPath,
		CN:        cn,
		O:         o,
		OU:        ou,
		ValidDays: validDays,
	})
}

// IssueCertificateWithOptions는 옵션을 사용해 인증서를 발급
func IssueCertificateWithOptions(opts IssueCertificateOptions) (*CertificateResult, error) {
	// CA 로드
	caCert, caKey, err := LoadCA(opts.CAPath)
	if err != nil {
		return nil, fmt.Errorf("CA 로드 실패: %w", err)
	}

	// RSA 2048비트 개인키 생성
	privateKey, err := rsa.GenerateKey(rand.Reader, keySize)
	if err != nil {
		return nil, fmt.Errorf("RSA 키 생성 실패: %w", err)
	}

	// 시리얼 넘버 생성
	serialNumber, err := generateSerialNumber()
	if err != nil {
		return nil, fmt.Errorf("시리얼 넘버 생성 실패: %w", err)
	}

	now := time.Now()

	// DNS 이름 준비 (CN과 localhost는 기본 포함)
	dnsNames := []string{opts.CN, "localhost"}
	for _, dns := range opts.DNSNames {
		// 중복 제거
		found := false
		for _, existing := range dnsNames {
			if existing == dns {
				found = true
				break
			}
		}
		if !found {
			dnsNames = append(dnsNames, dns)
		}
	}

	// 인증서 템플릿 생성
	certTemplate := &x509.Certificate{
		// SerialNumber: 인증서 고유 식별자
		SerialNumber: serialNumber,

		// Subject: 인증서 소유자 정보
		Subject: pkix.Name{
			CommonName:         opts.CN,           // CN: 도메인명 또는 클라이언트 식별자
			Organization:       []string{opts.O},  // O: 조직명
			OrganizationalUnit: []string{opts.OU}, // OU: 조직 단위
		},

		// NotBefore/NotAfter: 인증서 유효 기간
		NotBefore: now,
		NotAfter:  now.AddDate(0, 0, opts.ValidDays),

		// KeyUsage: 키 사용 용도
		// KeyUsageDigitalSignature: TLS 핸드셰이크에서 서명에 사용
		// KeyUsageKeyEncipherment: RSA 키 교환에 사용 (TLS 1.2 이하)
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,

		// ExtKeyUsage: 확장 키 사용 용도
		// ExtKeyUsageServerAuth: TLS 서버 인증에 사용 가능
		// ExtKeyUsageClientAuth: TLS 클라이언트 인증에 사용 가능 (mTLS)
		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageServerAuth,
			x509.ExtKeyUsageClientAuth,
		},

		// BasicConstraintsValid: Basic Constraints 확장을 활성화
		BasicConstraintsValid: true,

		// IsCA: false - 이 인증서는 CA가 아님 (최종 엔티티 인증서)
		IsCA: false,

		// DNSNames: 인증서가 유효한 도메인 목록 (SAN - Subject Alternative Names)
		DNSNames: dnsNames,
	}

	// CA로 서명된 인증서 생성
	certDER, err := x509.CreateCertificate(rand.Reader, certTemplate, caCert, &privateKey.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("인증서 생성 실패: %w", err)
	}

	// PEM 인코딩
	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})

	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	})

	// 서버에 저장 옵션이 활성화된 경우
	if opts.SaveToServer && opts.OutputDir != "" {
		if err := os.MkdirAll(opts.OutputDir, 0755); err != nil {
			return nil, fmt.Errorf("출력 디렉토리 생성 실패: %w", err)
		}

		certPath := filepath.Join(opts.OutputDir, "cert.pem")
		keyPath := filepath.Join(opts.OutputDir, "key.pem")

		if err := os.WriteFile(certPath, certPEM, 0644); err != nil {
			return nil, fmt.Errorf("인증서 파일 저장 실패: %w", err)
		}
		if err := os.WriteFile(keyPath, keyPEM, 0600); err != nil {
			return nil, fmt.Errorf("개인키 파일 저장 실패: %w", err)
		}
	}

	return &CertificateResult{
		CertPEM: certPEM,
		KeyPEM:  keyPEM,
	}, nil
}

// generateSerialNumber는 암호학적으로 안전한 랜덤 시리얼 넘버를 생성
func generateSerialNumber() (*big.Int, error) {
	// 128비트 랜덤 시리얼 넘버 생성
	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, serialNumberLimit)
}

// CAExists는 CA 인증서가 존재하는지 확인
func CAExists(caPath string) bool {
	if caPath == "" {
		caPath = defaultCAPath
	}
	certPath := filepath.Join(caPath, caCertFile)
	_, err := os.Stat(certPath)
	return err == nil
}

// GetCACertPEM은 CA 인증서를 PEM 형식으로 반환
func GetCACertPEM(caPath string) ([]byte, error) {
	if caPath == "" {
		caPath = defaultCAPath
	}
	certPath := filepath.Join(caPath, caCertFile)
	return os.ReadFile(certPath)
}

package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"os"
)

// SetupServerTLS는 mTLS 서버용 TLS 설정을 생성
// 클라이언트 인증서를 필수로 검증함
func SetupServerTLS(certPath, keyPath, caPath string) (*tls.Config, error) {
	// 서버 인증서와 개인키 로드
	serverCert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("서버 인증서 로드 실패: %w", err)
	}
	log.Printf("[INFO] mtls: 서버 인증서 로드 완료 (%s)", certPath)

	// CA 인증서 풀 생성 (클라이언트 인증서 검증용)
	caPool, err := loadCAPool(caPath)
	if err != nil {
		return nil, fmt.Errorf("CA 풀 로드 실패: %w", err)
	}
	log.Printf("[INFO] mtls: CA 인증서 로드 완료 (%s)", caPath)

	// TLS 설정 생성
	tlsConfig := &tls.Config{
		// 서버 인증서 설정
		Certificates: []tls.Certificate{serverCert},

		// 클라이언트 인증서 검증 설정
		// RequireAndVerifyClientCert: 클라이언트는 반드시 유효한 인증서를 제공해야 함
		ClientAuth: tls.RequireAndVerifyClientCert,

		// 클라이언트 인증서를 검증할 CA 풀
		ClientCAs: caPool,

		// 최소 TLS 버전 (TLS 1.2 이상)
		MinVersion: tls.VersionTLS12,

		// 선호하는 암호화 스위트 (보안성 높은 것 우선)
		CipherSuites: []uint16{
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
		},
	}

	log.Printf("[INFO] mtls: 서버 TLS 설정 완료 (ClientAuth: RequireAndVerifyClientCert)")
	return tlsConfig, nil
}

// SetupClientTLS는 mTLS 클라이언트용 TLS 설정을 생성
// 서버 인증서 검증 및 클라이언트 인증서 제공
func SetupClientTLS(certPath, keyPath, caPath string) (*tls.Config, error) {
	// 클라이언트 인증서와 개인키 로드
	clientCert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("클라이언트 인증서 로드 실패: %w", err)
	}
	log.Printf("[INFO] mtls: 클라이언트 인증서 로드 완료 (%s)", certPath)

	// CA 인증서 풀 생성 (서버 인증서 검증용)
	caPool, err := loadCAPool(caPath)
	if err != nil {
		return nil, fmt.Errorf("CA 풀 로드 실패: %w", err)
	}
	log.Printf("[INFO] mtls: CA 인증서 로드 완료 (%s)", caPath)

	// TLS 설정 생성
	tlsConfig := &tls.Config{
		// 클라이언트 인증서 설정
		Certificates: []tls.Certificate{clientCert},

		// 서버 인증서를 검증할 CA 풀
		RootCAs: caPool,

		// 최소 TLS 버전 (TLS 1.2 이상)
		MinVersion: tls.VersionTLS12,
	}

	log.Printf("[INFO] mtls: 클라이언트 TLS 설정 완료")
	return tlsConfig, nil
}

// SetupClientTLSWithServerName은 서버 이름을 지정하여 클라이언트 TLS 설정을 생성
// 서버 인증서의 CN/SAN과 다른 호스트명으로 연결할 때 사용
func SetupClientTLSWithServerName(certPath, keyPath, caPath, serverName string) (*tls.Config, error) {
	tlsConfig, err := SetupClientTLS(certPath, keyPath, caPath)
	if err != nil {
		return nil, err
	}

	// ServerName 설정 (TLS 핸드셰이크에서 서버 인증서 검증에 사용)
	tlsConfig.ServerName = serverName
	log.Printf("[INFO] mtls: ServerName 설정 (%s)", serverName)

	return tlsConfig, nil
}

// loadCAPool은 CA 인증서 파일을 읽어 인증서 풀을 생성
func loadCAPool(caPath string) (*x509.CertPool, error) {
	caCert, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("CA 인증서 읽기 실패: %w", err)
	}

	caPool := x509.NewCertPool()
	if !caPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("CA 인증서를 풀에 추가 실패: 유효하지 않은 PEM 형식")
	}

	return caPool, nil
}

// GetClientCN은 TLS 연결에서 클라이언트 인증서의 CN을 추출
// mTLS 핸드셰이크 후 요청에서 클라이언트 식별에 사용
func GetClientCN(tlsState *tls.ConnectionState) (string, error) {
	if tlsState == nil {
		return "", fmt.Errorf("TLS 연결 상태가 없습니다")
	}

	if len(tlsState.PeerCertificates) == 0 {
		return "", fmt.Errorf("클라이언트 인증서가 없습니다")
	}

	// 첫 번째 인증서가 클라이언트 인증서
	clientCert := tlsState.PeerCertificates[0]
	return clientCert.Subject.CommonName, nil
}

// GetClientCertificate는 TLS 연결에서 클라이언트 인증서를 반환
func GetClientCertificate(tlsState *tls.ConnectionState) (*x509.Certificate, error) {
	if tlsState == nil {
		return nil, fmt.Errorf("TLS 연결 상태가 없습니다")
	}

	if len(tlsState.PeerCertificates) == 0 {
		return nil, fmt.Errorf("클라이언트 인증서가 없습니다")
	}

	return tlsState.PeerCertificates[0], nil
}

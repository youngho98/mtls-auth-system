package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// TLSConfig는 TLS 인증서 경로 설정
type TLSConfig struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
	CAFile   string `yaml:"ca_file"`
}

// RedisConfig는 Redis 연결 설정
type RedisConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

// AuthServerConfig는 인증 서버 설정
type AuthServerConfig struct {
	Port      int         `yaml:"port"`
	TLS       TLSConfig   `yaml:"tls"`
	Redis     RedisConfig `yaml:"redis"`
	LogLevel  string      `yaml:"log_level"`
	JWTSecret string      `yaml:"jwt_secret"`
}

// CertIssuerConfig는 인증서 발급 서버 설정
type CertIssuerConfig struct {
	Port       int       `yaml:"port"`
	TLS        TLSConfig `yaml:"tls"`
	LogLevel   string    `yaml:"log_level"`
	CAPath     string    `yaml:"ca_path"`
	IssuedPath string    `yaml:"issued_path"`
}

// TestServerConfig는 테스트 서버 설정
type TestServerConfig struct {
	Port           int       `yaml:"port"`
	TLS            TLSConfig `yaml:"tls"`
	LogLevel       string    `yaml:"log_level"`
	AuthServerURL  string    `yaml:"auth_server_url"`
	JWTSecret      string    `yaml:"jwt_secret"`
}

// TestClientConfig는 테스트 클라이언트 설정
type TestClientConfig struct {
	Port          int       `yaml:"port"`
	TLS           TLSConfig `yaml:"tls"`
	LogLevel      string    `yaml:"log_level"`
	AuthServerURL string    `yaml:"auth_server_url"`
	TestServerURL string    `yaml:"test_server_url"`
}

// LoadConfig는 YAML 파일을 읽어서 설정 구조체를 반환
func LoadConfig[T any](path string) (*T, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("설정 파일 읽기 실패: %w", err)
	}

	var config T
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("YAML 파싱 실패: %w", err)
	}

	return &config, nil
}

// LoadAuthServerConfig는 인증 서버 설정을 로드
func LoadAuthServerConfig(path string) (*AuthServerConfig, error) {
	return LoadConfig[AuthServerConfig](path)
}

// LoadCertIssuerConfig는 인증서 발급 서버 설정을 로드
func LoadCertIssuerConfig(path string) (*CertIssuerConfig, error) {
	return LoadConfig[CertIssuerConfig](path)
}

// LoadTestServerConfig는 테스트 서버 설정을 로드
func LoadTestServerConfig(path string) (*TestServerConfig, error) {
	return LoadConfig[TestServerConfig](path)
}

// LoadTestClientConfig는 테스트 클라이언트 설정을 로드
func LoadTestClientConfig(path string) (*TestClientConfig, error) {
	return LoadConfig[TestClientConfig](path)
}

// GetRedisAddr는 Redis 연결 주소를 반환
func (r *RedisConfig) GetRedisAddr() string {
	return fmt.Sprintf("%s:%d", r.Host, r.Port)
}

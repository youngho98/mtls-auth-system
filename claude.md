# Claude Code 개발 가이드라인

## 프로젝트 개요
Go 언어로 구현한 mTLS 기반 인증 시스템 및 인증서 발급 서비스

## 프로젝트 구조
```
mtls-auth-system/
├── cmd/
│   ├── auth-server/       # 인증 서버 (mTLS + JWT)
│   ├── cert-issuer/       # 인증서 발급 웹 서비스
│   ├── test-server/       # 테스트용 목표 서버
│   └── test-client/       # 테스트용 클라이언트
├── pkg/
│   ├── mtls/             # mTLS 설정 유틸리티
│   ├── jwt/              # JWT 토큰 생성/검증
│   ├── cert/             # 인증서 생성/서명
│   └── config/           # 설정 파일 로더
├── web/
│   └── static/           # cert-issuer UI용 정적 파일
├── certs/
│   ├── ca/               # CA 인증서 (gitignore)
│   └── issued/           # 발급된 인증서 (gitignore)
├── configs/
│   ├── auth-server.yaml
│   ├── cert-issuer.yaml
│   ├── test-server.yaml
│   └── test-client.yaml
├── docker-compose.yml
├── Dockerfile.auth-server
├── Dockerfile.cert-issuer
├── Dockerfile.test-server
├── Dockerfile.test-client
├── .gitignore
├── README.md
└── go.mod
```

## 코드 작성 규칙

### 일반 원칙
- 가능한 한 표준 라이브러리 사용 (`net/http`, `crypto/tls`, `crypto/x509`)
- 단순하게 유지 - 불필요한 추상화 지양
- 에러 처리: 항상 확인하고 명시적으로 반환
- 가독성을 위한 명확한 변수명 사용
- 복잡한 로직에만 주석 추가

### 네이밍 규칙
```go
// 패키지명: 소문자, 단일 단어
package mtls

// 파일명: 소문자에 언더스코어
tls_config.go

// 함수: CamelCase, 외부 공개 함수는 대문자 시작
func GenerateJWT(claims Claims) (string, error)
func validateCertificate(cert *x509.Certificate) error

// 변수: camelCase
var serverConfig Config
var tlsConfig *tls.Config

// 상수: CamelCase 또는 외부 공개는 UPPER_CASE
const TokenExpiryHours = 1
const defaultPort = 8443
```

### 에러 처리
```go
// 에러를 컨텍스트와 함께 래핑
if err != nil {
    return fmt.Errorf("인증서 로드 실패: %w", err)
}

// 에러를 반환하기 전에 로깅
if err != nil {
    log.Printf("ERROR: %v", err)
    return err
}
```

### 설정 파일
- 모든 설정 파일은 YAML 형식 사용
- `configs/` 디렉토리에 배치
- 합리적인 기본값 포함
- 모든 필드에 주석으로 설명 추가

### TLS/인증서 규칙
- 모든 개인키는 최소 RSA 2048비트
- 인증서 유효기간: 도메인 인증서 1년, CA 10년
- mTLS에서 항상 클라이언트 인증서 검증
- CA 개인키는 안전하게 보관 (애플리케이션과 분리)

### JWT 토큰 규칙
- 만료 시간: 1시간 (3600초)
- 알고리즘: HS256
- Claims에 반드시 포함: `sub` (CN), `exp`, `iat`
- 안전한 랜덤 시크릿으로 서명 (최소 32바이트)

### Redis 연동
- Access Token 저장용으로 사용
- 키 형식: `token:{CN}` → JWT 문자열
- TTL: 1시간 (토큰 만료 시간과 동일)
- 타임아웃을 포함한 커넥션 풀링 사용

### 로깅
- 표준 `log` 패키지 사용
- 형식: `[레벨] 서비스명: 메시지`
- 레벨: INFO, WARN, ERROR
- stdout으로만 출력

### Docker
- 작은 이미지를 위한 멀티 스테이지 빌드
- 빌더로 `golang:1.25-alpine` 사용
- 런타임으로 `scratch` 또는 `alpine` 베이스 이미지 사용
- 필요한 포트만 노출
- 모든 서비스에 헬스 체크 추가
- 서비스 간 통신을 위한 docker-compose 네트워크 사용

### 포트 할당
- `8443`: 인증 서버 (HTTPS/mTLS)
- `8080`: 인증서 발급 웹 UI (HTTP)
- `9443`: 테스트 서버 (토큰 인증 HTTPS)
- `6379`: Redis
- 테스트 클라이언트: 임시 포트

### Git 커밋 메시지
컨벤셔널 커밋 형식 준수:
```
feat: 인증서 서명 엔드포인트 추가
fix: JWT 만료 검증 버그 수정
docs: README에 테스트 가이드 추가
refactor: mTLS 설정 단순화
test: 인증 플로우 통합 테스트 추가
chore: 의존성 업데이트
```

### 테스트 방식
- Docker 환경에서만 통합 테스트
- 개발 중에는 PowerShell 스크립트로 수동 테스트
- README.md에 모든 테스트 시나리오 문서화

### 보안 고려사항
- 인증서나 개인키는 절대 커밋하지 않음
- `certs/` 디렉토리는 `.gitignore` 사용
- 민감한 설정은 환경 변수로 오버라이드 가능하게
- HTTP 요청의 모든 입력값 검증
- 토큰 엔드포인트에 rate limiting (v1에서는 선택사항)

## 개발 워크플로우
1. Windows에서 VS Code로 코드 작성
2. PowerShell 스크립트로 로컬 테스트 (기본 기능)
3. Docker 이미지 빌드
4. Linux에서 docker-compose로 배포
5. 컨테이너 환경에서 통합 테스트 실행

## 의존성
최소한으로 유지:
```go
require (
    github.com/golang-jwt/jwt/v5 v5.2.0
    github.com/go-redis/redis/v8 v8.11.5
    gopkg.in/yaml.v3 v3.0.1
)
```

## API 엔드포인트

### 인증서 발급 서버 (`cert-issuer`)
- `GET /` - 인증서 발급용 웹 UI
- `POST /api/ca/generate` - Root CA 생성
- `POST /api/cert/issue` - 도메인 인증서 발급
  ```json
  {
    "cn": "server-a.example.com",
    "o": "MyOrg",
    "ou": "Engineering",
    "validity_days": 365
  }
  ```
- 응답: 인증서 파일 다운로드

### 인증 서버 (`auth-server`)
- `POST /token` - JWT 토큰 발급 (mTLS 필요)
  ```json
  응답: {
    "access_token": "eyJ...",
    "expires_in": 3600
  }
  ```
- `GET /health` - 헬스 체크

### 테스트 서버 (`test-server`)
- `GET /api/data` - 보호된 엔드포인트 (JWT 헤더 필요)
  ```
  Authorization: Bearer <token>
  ```

### 테스트 클라이언트 (`test-client`)
- "테스트 요청" 버튼이 있는 웹 UI
- 클라이언트 인증서를 사용해 test-server로 요청 전송 (auth-server를 거쳐)

## README 필수 포함 사항
반드시 포함해야 할 것들:
1. 프로젝트 설명 및 아키텍처 다이어그램
2. 사전 요구사항 (Go, Docker, Docker Compose)
3. 빠른 시작 가이드
4. 테스트 가이드
5. 설정 가이드
6. 문제 해결 섹션
7. 아키텍처 결정사항 (왜 Go? 왜 mTLS?)

## 성능 목표
- 토큰 발급: < 50ms
- 인증서 생성: < 200ms
- 100개 이상의 동시 요청 처리

## 피해야 할 일반적인 함정
- 인증서에 `localhost` 사용하지 말 것 - 적절한 도메인 이름 사용
- TLS 설정에서 검증을 위해 항상 `ServerName` 설정
- 인증서 검증 에러 무시하지 말 것
- HTTP 응답 바디를 닫는 것 잊지 말 것
- 정리를 위해 `defer` 사용 (파일 핸들, 연결)

## 명확한 설명을 요청해야 할 때
- 비즈니스 로직 모호함
- 보안 트레이드오프
- 성능 vs. 단순성 결정
- 불확실하면 절대 추측하지 말고 질문할 것!

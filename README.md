# mTLS 인증 시스템

Go 언어로 구현한 **mTLS(Mutual TLS) 기반 인증 시스템** 및 **인증서 발급 서비스**입니다.

클라이언트 인증서를 사용한 상호 인증과 JWT 토큰 기반 API 접근 제어를 구현합니다.

---

## 아키텍처

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           mTLS 인증 시스템 아키텍처                           │
└─────────────────────────────────────────────────────────────────────────────┘

                              ┌─────────────────┐
                              │   Cert Issuer   │
                              │   (포트 8080)    │
                              │   HTTP 웹 UI    │
                              └────────┬────────┘
                                       │
                                       │ CA 생성 / 인증서 발급
                                       ▼
                              ┌─────────────────┐
                              │   certs/ 볼륨   │
                              │  ├── ca/       │
                              │  ├── server/   │
                              │  └── client/   │
                              └────────┬────────┘
                                       │
        ┌──────────────────────────────┼──────────────────────────────┐
        │                              │                              │
        ▼                              ▼                              ▼
┌───────────────┐             ┌───────────────┐             ┌───────────────┐
│  Test Client  │    mTLS     │  Auth Server  │             │  Test Server  │
│  (포트 3000)   │ ─────────▶ │  (포트 8443)   │             │  (포트 9443)   │
│  HTTP 웹 UI   │  클라이언트  │  mTLS + Redis │             │  HTTPS + JWT  │
└───────┬───────┘   인증서     └───────┬───────┘             └───────▲───────┘
        │                              │                              │
        │                              │ JWT 토큰                      │
        │                              ▼                              │
        │                      ┌───────────────┐                      │
        │                      │     Redis     │                      │
        │                      │  (포트 6379)   │                      │
        │                      │  토큰 저장소   │                      │
        │                      └───────────────┘                      │
        │                                                             │
        └─────────────────────────────────────────────────────────────┘
                              Bearer 토큰으로 API 호출

┌─────────────────────────────────────────────────────────────────────────────┐
│                              인증 플로우                                     │
├─────────────────────────────────────────────────────────────────────────────┤
│  1. Test Client가 클라이언트 인증서로 Auth Server에 mTLS 연결                 │
│  2. Auth Server가 인증서 CN을 추출하여 JWT 토큰 생성                          │
│  3. JWT 토큰을 Redis에 저장 (TTL: 1시간)                                     │
│  4. Test Client가 JWT 토큰으로 Test Server의 보호된 API 호출                  │
│  5. Test Server가 JWT 토큰 검증 후 데이터 반환                                │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 기능

### 인증서 관리 (Cert Issuer)
- Root CA 인증서 생성 (RSA 2048비트, 10년 유효)
- 서버/클라이언트 인증서 발급 (CA 서명)
- 웹 UI를 통한 인증서 다운로드 (ZIP)

### 인증 서버 (Auth Server)
- mTLS 기반 클라이언트 인증
- 클라이언트 인증서 CN 추출
- JWT 토큰 발급 (HS256, 1시간 유효)
- Redis 기반 토큰 저장 및 관리

### 테스트 서버 (Test Server)
- JWT Bearer 토큰 검증
- 보호된 API 엔드포인트 제공

### 테스트 클라이언트 (Test Client)
- 전체 인증 플로우 테스트 UI
- mTLS 연결 및 토큰 획득
- API 호출 결과 시각화

---

## 기술 스택

| 기술 | 용도 | 선택 이유 |
|------|------|----------|
| **Go 1.25** | 백엔드 | 강력한 표준 라이브러리 (`crypto/tls`, `crypto/x509`), 단일 바이너리, 빠른 컴파일 |
| **Redis** | 토큰 저장소 | 빠른 Key-Value 저장, TTL 지원, 분산 환경 지원 |
| **Docker** | 컨테이너화 | 일관된 배포 환경, 멀티스테이지 빌드로 작은 이미지 |
| **mTLS** | 상호 인증 | 클라이언트 인증서 기반 강력한 인증 |
| **JWT** | 토큰 | Stateless 인증, 표준화된 토큰 형식 |

### 왜 Go인가?

1. **표준 라이브러리만으로 TLS/인증서 처리 가능**
   - `crypto/tls`: TLS 설정 및 mTLS 구현
   - `crypto/x509`: 인증서 생성, 서명, 검증
   - `crypto/rsa`: RSA 키 생성
   - 외부 OpenSSL 의존성 없음

2. **단일 바이너리 배포**
   - CGO_ENABLED=0으로 정적 빌드
   - scratch 이미지로 ~15MB 컨테이너

3. **동시성 처리**
   - 고루틴 기반 효율적인 연결 처리
   - 100+ 동시 요청 처리 가능

---

## 사전 요구사항

- **Docker** 20.10+
- **Docker Compose** 2.0+
- **Git**

로컬 개발 시:
- **Go** 1.25+

---

## 빠른 시작

### 1. 저장소 클론

```bash
git clone https://github.com/youngho98/mtls-auth-system.git
cd mtls-auth-system
```

### 2. Docker 이미지 빌드

```bash
# Linux/macOS
chmod +x build-docker.sh
./build-docker.sh

# 또는 docker compose로 자동 빌드
docker compose build
```

### 3. 서비스 시작

```bash
docker compose up -d
```

### 4. 인증서 생성

브라우저에서 http://localhost:8080 접속

**Step 1: Root CA 생성**
- "Root CA 생성" 버튼 클릭

**Step 2: 서버 인증서 발급**
- CN: `auth-server` 입력 → 발급 → `certs/server/`에 압축 해제
- CN: `test-server` 입력 → 발급 → 같은 위치에 압축 해제 (덮어쓰기)

**Step 3: 클라이언트 인증서 발급**
- CN: `test-client` 입력 → 발급 → `certs/client/`에 압축 해제

```bash
# 인증서 디렉토리 구조
certs/
├── ca/
│   ├── ca.pem          # Root CA 인증서
│   └── ca-key.pem      # Root CA 개인키
├── server/
│   ├── cert.pem        # 서버 인증서
│   └── key.pem         # 서버 개인키
└── client/
    ├── cert.pem        # 클라이언트 인증서
    └── key.pem         # 클라이언트 개인키
```

### 5. 서비스 재시작

인증서 생성 후 서비스 재시작:

```bash
docker compose restart auth-server test-server test-client
```

### 6. 테스트

브라우저에서 http://localhost:3000 접속
- "테스트 요청" 버튼 클릭
- 성공 시 전체 플로우 결과 확인

---

## 상세 설정

### 인증서 생성 (수동)

cert-issuer 없이 직접 인증서를 생성하려면:

```bash
# 1. CA 생성
mkdir -p certs/ca certs/server certs/client

# Root CA 개인키
openssl genrsa -out certs/ca/ca-key.pem 2048

# Root CA 인증서
openssl req -x509 -new -nodes -key certs/ca/ca-key.pem \
    -sha256 -days 3650 -out certs/ca/ca.pem \
    -subj "/C=KR/O=MyOrg/OU=CA/CN=MyOrg Root CA"

# 2. 서버 인증서
openssl genrsa -out certs/server/key.pem 2048
openssl req -new -key certs/server/key.pem \
    -out certs/server/server.csr \
    -subj "/C=KR/O=MyOrg/OU=Server/CN=auth-server"
openssl x509 -req -in certs/server/server.csr \
    -CA certs/ca/ca.pem -CAkey certs/ca/ca-key.pem \
    -CAcreateserial -out certs/server/cert.pem \
    -days 365 -sha256

# 3. 클라이언트 인증서
openssl genrsa -out certs/client/key.pem 2048
openssl req -new -key certs/client/key.pem \
    -out certs/client/client.csr \
    -subj "/C=KR/O=MyOrg/OU=Client/CN=test-client"
openssl x509 -req -in certs/client/client.csr \
    -CA certs/ca/ca.pem -CAkey certs/ca/ca-key.pem \
    -CAcreateserial -out certs/client/cert.pem \
    -days 365 -sha256
```

### 설정 파일

| 파일 | 설명 |
|------|------|
| `configs/auth-server.yaml` | 인증 서버 설정 |
| `configs/cert-issuer.yaml` | 인증서 발급 서버 설정 |
| `configs/test-server.yaml` | 테스트 서버 설정 |
| `configs/test-client.yaml` | 테스트 클라이언트 설정 |

### 환경 변수

| 변수 | 설명 | 기본값 |
|------|------|--------|
| `CONFIG_PATH` | 설정 파일 경로 | 각 서비스별 기본 경로 |
| `JWT_SECRET` | JWT 서명 시크릿 | config 파일 값 |
| `STATIC_DIR` | 정적 파일 경로 | `/app/web/static` |

**프로덕션 배포 시:**

```yaml
# docker-compose.override.yml
services:
  auth-server:
    environment:
      - JWT_SECRET=${JWT_SECRET}  # 외부에서 주입
```

---

## API 문서

### Auth Server (포트 8443)

#### POST /token
JWT 토큰 발급 (mTLS 필요)

**요청:**
```bash
curl -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem
```

**응답:**
```json
{
    "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
    "expires_in": 3600,
    "token_type": "Bearer"
}
```

#### GET /health
헬스체크

**요청:**
```bash
curl -k https://localhost:8443/health
```

**응답:**
```json
{
    "status": "healthy",
    "redis": "connected"
}
```

---

### Test Server (포트 9443)

#### GET /api/data
보호된 데이터 조회 (Bearer 토큰 필요)

**요청:**
```bash
# 먼저 토큰 획득
TOKEN=$(curl -s -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq -r '.access_token')

# API 호출
curl https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer $TOKEN"
```

**응답:**
```json
{
    "message": "성공!",
    "data": {
        "timestamp": "2024-01-01T12:00:00Z",
        "server": "test-server",
        "client": "test-client"
    }
}
```

**에러 응답 (401):**
```json
{"error": "토큰이 만료되었습니다"}
{"error": "Authorization 헤더가 필요합니다"}
```

#### GET /health
헬스체크

```bash
curl -k https://localhost:9443/health
```

---

### Cert Issuer (포트 8080)

#### POST /api/ca/generate
Root CA 생성

```bash
curl -X POST http://localhost:8080/api/ca/generate
```

**응답:**
```json
{"message": "CA가 성공적으로 생성되었습니다"}
```

#### GET /api/ca/status
CA 존재 여부 확인

```bash
curl http://localhost:8080/api/ca/status
```

**응답:**
```json
{"exists": true}
```

#### POST /api/cert/issue
인증서 발급

```bash
curl -X POST http://localhost:8080/api/cert/issue \
    -H "Content-Type: application/json" \
    -d '{"cn": "my-service", "o": "MyOrg", "ou": "Engineering", "validity_days": 365}' \
    --output my-service-cert.zip
```

---

## 테스트 가이드

> 상세한 테스트 시나리오는 [TESTING.md](TESTING.md)를 참고하세요.

### 통합 테스트 시나리오

#### 시나리오 1: 정상 플로우

1. **토큰 발급 테스트**
```bash
curl -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem
```
예상: 200 OK, JWT 토큰 반환

2. **보호된 API 호출**
```bash
curl https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer <토큰>"
```
예상: 200 OK, 데이터 반환

#### 시나리오 2: 인증서 없이 요청

```bash
curl -k -X POST https://localhost:8443/token
```
예상: TLS 핸드셰이크 실패

#### 시나리오 3: 잘못된 토큰

```bash
curl https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer invalid-token"
```
예상: 401 Unauthorized

#### 시나리오 4: 토큰 없이 요청

```bash
curl -k https://localhost:9443/api/data
```
예상: 401 Unauthorized, "Authorization 헤더가 필요합니다"

### 부하 테스트

```bash
# hey 설치 필요
hey -n 1000 -c 100 \
    -m POST \
    -cert certs/client/cert.pem \
    -key certs/client/key.pem \
    https://localhost:8443/token
```

---

## 문제 해결

### 인증서 관련

**문제: "x509: certificate signed by unknown authority"**
```bash
# CA 인증서가 올바른지 확인
openssl verify -CAfile certs/ca/ca.pem certs/server/cert.pem
```

**문제: "remote error: tls: bad certificate"**
- 클라이언트 인증서가 같은 CA로 서명되었는지 확인
- 인증서 만료 여부 확인:
```bash
openssl x509 -in certs/client/cert.pem -noout -dates
```

### Docker 관련

**문제: 컨테이너가 시작되지 않음**
```bash
# 로그 확인
docker compose logs auth-server

# 인증서 볼륨 확인
docker compose exec auth-server ls -la /certs/
```

**문제: Redis 연결 실패**
```bash
# Redis 상태 확인
docker compose exec redis redis-cli ping
```

### 토큰 관련

**문제: "토큰이 만료되었습니다"**
- 토큰 만료 시간: 1시간
- 새 토큰 요청 필요

**문제: Redis에 토큰이 저장되지 않음**
```bash
# Redis에서 토큰 확인
docker compose exec redis redis-cli keys "token:*"
```

---

## 프로젝트 구조

```
mtls-auth-system/
├── cmd/                          # 실행 파일
│   ├── auth-server/              # 인증 서버
│   │   └── main.go
│   ├── cert-issuer/              # 인증서 발급 서버
│   │   └── main.go
│   ├── test-server/              # 테스트 서버
│   │   └── main.go
│   └── test-client/              # 테스트 클라이언트
│       └── main.go
│
├── pkg/                          # 공유 패키지
│   ├── cert/                     # 인증서 생성/서명
│   │   └── generator.go
│   ├── config/                   # 설정 로더
│   │   └── config.go
│   ├── jwt/                      # JWT 토큰 관리
│   │   ├── token.go              # 생성/검증
│   │   └── storage.go            # Redis 저장
│   └── mtls/                     # mTLS 설정
│       └── config.go
│
├── web/                          # 웹 UI
│   └── static/
│       ├── index.html            # cert-issuer UI
│       └── client.html           # test-client UI
│
├── configs/                      # 설정 파일
│   ├── auth-server.yaml
│   ├── cert-issuer.yaml
│   ├── test-server.yaml
│   └── test-client.yaml
│
├── certs/                        # 인증서 (gitignore)
│   ├── ca/
│   ├── server/
│   └── client/
│
├── Dockerfile.auth-server
├── Dockerfile.cert-issuer
├── Dockerfile.test-server
├── Dockerfile.test-client
├── docker-compose.yml
├── build-docker.sh
├── go.mod
├── go.sum
├── README.md
└── TESTING.md
```

---

## 기여 방법

1. **Fork** 저장소
2. **Feature branch** 생성
   ```bash
   git checkout -b feature/amazing-feature
   ```
3. **Commit** 변경사항
   ```bash
   git commit -m "feat: Add amazing feature"
   ```
4. **Push** 브랜치
   ```bash
   git push origin feature/amazing-feature
   ```
5. **Pull Request** 생성

### 커밋 메시지 규칙

```
feat: 새로운 기능 추가
fix: 버그 수정
docs: 문서 수정
refactor: 코드 리팩토링
test: 테스트 추가/수정
chore: 빌드, 설정 변경
```

---

## 라이선스

MIT License

```
MIT License

Copyright (c) 2024

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## 연락처

- **GitHub Issues**: 버그 리포트, 기능 요청
- **Pull Requests**: 코드 기여

---

Made with Go

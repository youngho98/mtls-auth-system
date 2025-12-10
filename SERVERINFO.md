# 서버 및 인증서 상세 정보

mTLS 인증 시스템의 서버 구성, 인증서 구조, 토큰 관리에 대한 상세 설명입니다.

---

## 서버 구성

```mermaid
graph LR
    subgraph "외부 노출 (브라우저 접근)"
        A[cert-issuer :8080]
        B[test-client :3000]
    end

    subgraph "내부 전용 (Docker 네트워크)"
        C[auth-server :8443]
        D[test-server :9443]
        E[redis :6379]
    end

    style A fill:#e3f2fd
    style B fill:#e3f2fd
    style C fill:#fff8e1
    style D fill:#e8f5e9
    style E fill:#fce4ec
```

### cert-issuer (인증서 발급 서버)

| 항목 | 값 |
|------|-----|
| 포트 | 8080 (HTTP) |
| 외부 노출 | O |
| 역할 | Root CA 생성, 서버/클라이언트 인증서 발급 |
| UI | http://localhost:8080 |
| 인증서 필요 | X (HTTP만 사용) |

**기능:**
- Root CA 생성 (RSA 2048bit, 10년 유효)
- 서버 인증서 발급 (DNS SANs 자동 설정)
- 클라이언트 인증서 발급
- 발급된 인증서 자동 저장 (`/certs/` 볼륨)

---

### auth-server (인증 서버)

| 항목 | 값 |
|------|-----|
| 포트 | 8443 (HTTPS/mTLS) |
| 외부 노출 | X (Docker 내부만) |
| 역할 | 클라이언트 인증서 검증 + JWT 토큰 발급 |
| 인증서 | 서버 인증서 + CA 인증서 |
| 클라이언트 인증 | **필수** (RequireAndVerifyClientCert) |

**mTLS 동작:**
```mermaid
sequenceDiagram
    participant C as test-client
    participant A as auth-server

    C->>A: TLS 연결 요청
    A->>C: 서버 인증서 제시
    C->>C: CA로 서버 인증서 검증
    A->>C: 클라이언트 인증서 요청
    C->>A: 클라이언트 인증서 제시
    A->>A: CA로 클라이언트 인증서 검증
    Note over C,A: 양방향 신뢰 확립
    C->>A: POST /token
    A->>A: CN 추출 (test-client)
    A-->>C: JWT 토큰 반환
```

**API 엔드포인트:**
| 경로 | 메서드 | 설명 |
|------|--------|------|
| `/token` | POST | JWT 토큰 발급 (mTLS 필수) |
| `/health` | GET | 헬스체크 (Redis 연결 상태) |

---

### test-server (테스트 API 서버)

| 항목 | 값 |
|------|-----|
| 포트 | 9443 (HTTPS) |
| 외부 노출 | X (Docker 내부만) |
| 역할 | JWT 토큰 검증 + 보호된 API 제공 |
| 인증서 | 서버 인증서 + CA 인증서 |
| 클라이언트 인증 | X (mTLS 아님, Bearer 토큰 사용) |

**API 엔드포인트:**
| 경로 | 메서드 | 인증 | 설명 |
|------|--------|------|------|
| `/api/data` | GET | Bearer JWT | 보호된 데이터 반환 |
| `/health` | GET | 없음 | 헬스체크 |

---

### test-client (테스트 클라이언트)

| 항목 | 값 |
|------|-----|
| 포트 | 3000 (HTTP) → 내부 8081 |
| 외부 노출 | O |
| 역할 | 전체 인증 플로우 테스트 UI |
| UI | http://localhost:3000 |

**테스트 플로우:**
1. auth-server에 mTLS로 연결 → JWT 획득
2. test-server에 Bearer 토큰으로 API 호출
3. 결과 UI에 표시

---

### redis (토큰 저장소)

| 항목 | 값 |
|------|-----|
| 포트 | 6379 |
| 외부 노출 | X (Docker 내부만) |
| 역할 | JWT 토큰 저장 |
| 데이터 형식 | Key-Value |

**저장 구조:**
```
키: token:{CN}
값: JWT 토큰 문자열
TTL: 1시간 (자동 삭제)
```

예시:
```
token:test-client → eyJhbGciOiJIUzI1NiIs...
```

---

## 인증서 상세

### 저장 위치

```
certs/
├── ca/
│   ├── ca.pem          # Root CA 인증서 (공개)
│   └── ca-key.pem      # Root CA 개인키 (비밀)
├── server/
│   ├── cert.pem        # 서버 인증서
│   └── key.pem         # 서버 개인키
└── client/
    ├── cert.pem        # 클라이언트 인증서
    └── key.pem         # 클라이언트 개인키
```

### 인증서별 상세 정보

#### Root CA

| 항목 | 값 |
|------|-----|
| 파일 | `certs/ca/ca.pem` |
| 알고리즘 | RSA 2048bit |
| 유효기간 | 10년 |
| Subject | CN=MyOrg Root CA, O=MyOrg, C=KR |
| 용도 | 서버/클라이언트 인증서 서명 |

#### 서버 인증서

| 항목 | 값 |
|------|-----|
| 파일 | `certs/server/cert.pem` |
| 알고리즘 | RSA 2048bit |
| 유효기간 | 1년 |
| Subject | CN=server |
| 서명자 | Root CA |
| 사용 서버 | auth-server, test-server (공유) |

**DNS SANs (Subject Alternative Names):**
```
- auth-server
- test-server
- localhost
- mtls-auth-server
- mtls-test-server
```

> 두 서버가 같은 인증서를 공유하므로, DNS SANs에 두 서버 이름이 모두 포함되어 있습니다.

#### 클라이언트 인증서

| 항목 | 값 |
|------|-----|
| 파일 | `certs/client/cert.pem` |
| 알고리즘 | RSA 2048bit |
| 유효기간 | 1년 |
| Subject | CN=test-client |
| 서명자 | Root CA |
| 사용 서버 | test-client |

**CN의 중요성:**
- auth-server가 CN을 추출하여 JWT의 `sub` 클레임으로 사용
- Redis 키로 사용: `token:{CN}`
- 다른 CN으로 발급하면 별도의 클라이언트로 식별됨

---

## JWT 토큰 상세

### 토큰 구조

```json
{
  "header": {
    "alg": "HS256",
    "typ": "JWT"
  },
  "payload": {
    "sub": "test-client",    // 클라이언트 CN
    "iat": 1704067200,       // 발급 시간 (Unix timestamp)
    "exp": 1704070800        // 만료 시간 (발급 + 1시간)
  }
}
```

### 토큰 생명주기

```mermaid
stateDiagram-v2
    [*] --> 토큰없음: 최초 상태
    토큰없음 --> 토큰유효: POST /token (새 발급)
    토큰유효 --> 토큰유효: POST /token (기존 반환)
    토큰유효 --> 토큰만료: 1시간 경과
    토큰만료 --> 토큰유효: POST /token (새 발급)
    토큰만료 --> [*]: Redis TTL 만료 (자동 삭제)
```

### 토큰 재사용 정책

**같은 클라이언트가 토큰을 요청하면:**

| 상황 | 동작 |
|------|------|
| Redis에 토큰 없음 | 새 JWT 생성 → Redis 저장 (TTL 1시간) |
| Redis에 유효한 토큰 존재 | **기존 토큰 그대로 반환** |
| Redis에 만료된 토큰 존재 | 삭제 후 새 JWT 생성 |

> 1시간 내에 같은 클라이언트가 여러 번 요청해도 동일한 JWT가 반환됩니다.

---

## 포트 및 네트워크

### 포트 매핑

| 서비스 | 컨테이너 포트 | 호스트 포트 | 외부 접근 |
|--------|---------------|-------------|-----------|
| cert-issuer | 8080 | 8080 | O |
| test-client | 8081 | 3000 | O |
| auth-server | 8443 | - | X |
| test-server | 9443 | - | X |
| redis | 6379 | - | X |

### Docker 네트워크 통신

```mermaid
graph TB
    subgraph "호스트"
        BROWSER[브라우저]
    end

    subgraph "mtls-network (Docker)"
        CI[cert-issuer]
        TC[test-client]
        AS[auth-server]
        TS[test-server]
        RD[redis]
    end

    BROWSER -->|":8080"| CI
    BROWSER -->|":3000"| TC
    TC -->|"auth-server:8443"| AS
    TC -->|"test-server:9443"| TS
    AS -->|"redis:6379"| RD
```

**내부 통신 URL:**
- test-client → auth-server: `https://auth-server:8443`
- test-client → test-server: `https://test-server:9443`
- auth-server → redis: `redis:6379`

---

## 설정 파일

| 파일 | 서비스 | 주요 설정 |
|------|--------|-----------|
| `configs/auth-server.yaml` | auth-server | TLS 인증서 경로, Redis 연결, JWT 시크릿 |
| `configs/cert-issuer.yaml` | cert-issuer | CA 저장 경로, 인증서 출력 경로 |
| `configs/test-server.yaml` | test-server | TLS 인증서 경로, JWT 시크릿 |
| `configs/test-client.yaml` | test-client | 클라이언트 인증서 경로, 서버 URL |

### 환경 변수 오버라이드

| 변수 | 설명 | 기본값 |
|------|------|--------|
| `CONFIG_PATH` | 설정 파일 경로 | 서비스별 기본값 |
| `JWT_SECRET` | JWT 서명 키 | 설정 파일 값 |
| `STATIC_DIR` | 정적 파일 경로 | `/app/web/static` |

---

## 보안 고려사항

### 현재 구현

| 항목 | 상태 | 설명 |
|------|------|------|
| mTLS | O | auth-server에서 클라이언트 인증서 필수 |
| JWT 서명 | O | HS256, 공유 시크릿 |
| Redis 접근 | 내부만 | Docker 네트워크 내부에서만 접근 |
| 포트 노출 | 최소화 | UI 포트만 외부 노출 |

### 프로덕션 권장사항

| 항목 | 현재 | 권장 |
|------|------|------|
| JWT 시크릿 | 설정 파일 하드코딩 | 환경 변수로 주입 |
| 서버 인증서 | 서버간 공유 | 서버별 분리 |
| Redis | 비밀번호 없음 | 비밀번호 설정 |
| TLS 버전 | TLS 1.2+ | TLS 1.3 권장 |

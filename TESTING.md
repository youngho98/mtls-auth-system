# 테스트 가이드

mTLS 인증 시스템의 상세 테스트 가이드입니다. (Linux 환경)

---

## 목차

1. [사전 요구사항 확인](#사전-요구사항-확인)
2. [테스트 환경 준비](#테스트-환경-준비)
3. [시나리오 1: CA 생성](#시나리오-1-ca-생성)
4. [시나리오 2: 인증서 발급](#시나리오-2-인증서-발급)
5. [시나리오 3: mTLS로 토큰 요청](#시나리오-3-mtls로-토큰-요청)
6. [시나리오 4: 토큰으로 보호된 엔드포인트 접근](#시나리오-4-토큰으로-보호된-엔드포인트-접근)
7. [시나리오 5: 토큰 만료 테스트](#시나리오-5-토큰-만료-테스트)
8. [시나리오 6: 인증서 없이 테스트](#시나리오-6-인증서-없이-테스트)
9. [시나리오 7: 잘못된 토큰 테스트](#시나리오-7-잘못된-토큰-테스트)
10. [웹 UI 테스트](#웹-ui-테스트)
11. [일반적인 문제 해결](#일반적인-문제-해결)

---

## 사전 요구사항 확인

### Docker 확인

```bash
# Docker 버전 확인
docker --version
# 예상: Docker version 20.10.x 이상

# Docker Compose 버전 확인
docker compose version
# 예상: Docker Compose version v2.x.x

# Docker 실행 상태 확인
docker info
```

### 필수 도구 설치

```bash
# curl, jq, openssl 설치 (Ubuntu/Debian)
sudo apt update
sudo apt install -y curl jq openssl unzip

# CentOS/RHEL
sudo yum install -y curl jq openssl unzip
```

### 포트 사용 확인

```bash
# 사용 중인 포트 확인
netstat -tulpn | grep -E "8080|8443|9443|3000|6379"

# 또는
ss -tulpn | grep -E "8080|8443|9443|3000|6379"
```

---

## 테스트 환경 준비

### 1. 서비스 시작

```bash
# 프로젝트 디렉토리로 이동
cd /path/to/mtls-auth-system

# Docker 이미지 빌드 및 서비스 시작
docker compose up -d --build

# 서비스 상태 확인
docker compose ps
```

### 예상 결과:
```
NAME                 STATUS              PORTS
mtls-redis           running             0.0.0.0:6379->6379/tcp
mtls-cert-issuer     running             0.0.0.0:8080->8080/tcp
mtls-auth-server     running (healthy)   0.0.0.0:8443->8443/tcp
mtls-test-server     running (healthy)   0.0.0.0:9443->9443/tcp
mtls-test-client     running (healthy)   0.0.0.0:3000->8081/tcp
```

### 2. 로그 확인

```bash
# 모든 서비스 로그
docker compose logs -f

# 특정 서비스 로그
docker compose logs -f auth-server
```

---

## 시나리오 1: CA 생성

Root CA가 없는 상태에서 CA를 생성합니다.

### 테스트 1-1: CA 상태 확인

```bash
curl http://localhost:8080/api/ca/status
```

**예상 응답 (CA 없음):**
```json
{"exists":false}
```

### 테스트 1-2: CA 생성

```bash
curl -X POST http://localhost:8080/api/ca/generate
```

**예상 응답 (성공):**
```json
{"message":"CA가 성공적으로 생성되었습니다"}
```

### 테스트 1-3: CA 중복 생성 시도

```bash
# 이미 CA가 있는 상태에서 다시 생성 시도
curl -X POST http://localhost:8080/api/ca/generate
```

**예상 응답 (실패, 400):**
```json
{"error":"CA가 이미 존재합니다"}
```

### 테스트 1-4: CA 파일 확인

```bash
# 생성된 CA 파일 확인
ls -la certs/ca/

# CA 인증서 정보 확인
openssl x509 -in certs/ca/ca.pem -noout -subject -dates
```

**예상 결과:**
```
subject=C = KR, O = MyOrg, OU = Certificate Authority, CN = MyOrg Root CA
notBefore=...
notAfter=... (10년 후)
```

---

## 시나리오 2: 인증서 발급

### 테스트 2-1: 서버 인증서 발급

```bash
curl -X POST http://localhost:8080/api/cert/issue \
    -H "Content-Type: application/json" \
    -d '{"cn": "auth-server", "o": "MyOrg", "ou": "Server", "validity_days": 365}' \
    --output auth-server-cert.zip

# ZIP 파일 확인
ls -la auth-server-cert.zip
unzip -l auth-server-cert.zip
```

**예상 결과:**
```
Archive:  auth-server-cert.zip
  Length      Date    Time    Name
---------  ---------- -----   ----
     1234  2024-01-01 12:00   cert.pem
     1679  2024-01-01 12:00   key.pem
```

### 테스트 2-2: 클라이언트 인증서 발급

```bash
curl -X POST http://localhost:8080/api/cert/issue \
    -H "Content-Type: application/json" \
    -d '{"cn": "test-client", "o": "MyOrg", "ou": "Client", "validity_days": 365}' \
    --output test-client-cert.zip
```

### 테스트 2-3: 인증서 압축 해제 및 배치

```bash
# 디렉토리 생성
mkdir -p certs/server certs/client

# 서버 인증서
unzip -o auth-server-cert.zip -d certs/server/

# 클라이언트 인증서
unzip -o test-client-cert.zip -d certs/client/

# 구조 확인
tree certs/
# 또는
find certs/ -type f
```

**예상 결과:**
```
certs/
├── ca
│   ├── ca.pem
│   └── ca-key.pem
├── client
│   ├── cert.pem
│   └── key.pem
└── server
    ├── cert.pem
    └── key.pem
```

### 테스트 2-4: 발급된 인증서 검증

```bash
# 인증서가 CA로 서명되었는지 확인
openssl verify -CAfile certs/ca/ca.pem certs/server/cert.pem
openssl verify -CAfile certs/ca/ca.pem certs/client/cert.pem
```

**예상 결과:**
```
certs/server/cert.pem: OK
certs/client/cert.pem: OK
```

### 테스트 2-5: 서비스 재시작

```bash
docker compose restart auth-server test-server test-client

# 상태 확인 (healthy 될 때까지 대기)
docker compose ps
```

---

## 시나리오 3: mTLS로 토큰 요청

클라이언트 인증서를 사용하여 Auth Server에서 JWT 토큰을 발급받습니다.

### 테스트 3-1: 토큰 발급 요청

```bash
curl -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem
```

**예상 응답 (성공):**
```json
{
    "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
    "expires_in": 3600,
    "token_type": "Bearer"
}
```

### 테스트 3-2: 토큰 저장

```bash
# 토큰을 변수에 저장
TOKEN=$(curl -s -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq -r '.access_token')

echo "Token: $TOKEN"
```

### 테스트 3-3: Redis에서 토큰 확인

```bash
# Redis에 저장된 키 확인
docker compose exec redis redis-cli keys "token:*"

# 토큰 값 확인
docker compose exec redis redis-cli get "token:test-client"

# TTL 확인
docker compose exec redis redis-cli ttl "token:test-client"
```

**예상 결과:**
```
1) "token:test-client"
"eyJhbGciOiJIUzI1NiI..."
(integer) 3598
```

### 테스트 3-4: 동일 클라이언트 재요청

```bash
# 같은 클라이언트로 다시 요청하면 기존 토큰 반환
curl -s -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq .
```

**예상:** 동일한 토큰 반환 (만료 전까지)

---

## 시나리오 4: 토큰으로 보호된 엔드포인트 접근

### 테스트 4-1: 유효한 토큰으로 API 호출

```bash
# 토큰 획득
TOKEN=$(curl -s -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq -r '.access_token')

# API 호출
curl -s https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer $TOKEN" | jq .
```

**예상 응답 (성공):**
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

### 테스트 4-2: 전체 플로우 원라이너

```bash
# 토큰 획득 + API 호출을 한 줄로
curl -s https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer $(curl -s -X POST https://localhost:8443/token \
        --cert certs/client/cert.pem \
        --key certs/client/key.pem \
        --cacert certs/ca/ca.pem | jq -r '.access_token')" | jq .
```

### 테스트 4-3: 헬스체크

```bash
# Auth Server
curl -k https://localhost:8443/health | jq .

# Test Server
curl -k https://localhost:9443/health | jq .
```

**예상 응답:**
```json
{"status":"healthy","redis":"connected"}
{"status":"healthy","server":"test-server"}
```

---

## 시나리오 5: 토큰 만료 테스트

### 테스트 5-1: 토큰 TTL 확인

```bash
docker compose exec redis redis-cli ttl "token:test-client"
```

### 테스트 5-2: 토큰 강제 삭제

```bash
# Redis에서 토큰 삭제
docker compose exec redis redis-cli del "token:test-client"

# 삭제 확인
docker compose exec redis redis-cli get "token:test-client"
```

**예상:** `(nil)`

### 테스트 5-3: 새 토큰 발급 확인

```bash
# 토큰 삭제 후 다시 요청하면 새 토큰 발급
curl -s -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq .
```

### 테스트 5-4: JWT 만료 테스트 (고급)

```bash
# 1. 짧은 만료 시간으로 설정 변경
sed -i 's/token_expiry: 3600/token_expiry: 10/' configs/auth-server.yaml

# 2. 서비스 재시작
docker compose restart auth-server

# 3. 토큰 발급
TOKEN=$(curl -s -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq -r '.access_token')

# 4. 즉시 API 호출 (성공)
curl -s https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer $TOKEN" | jq .

# 5. 15초 대기
echo "15초 대기 중..."
sleep 15

# 6. 다시 API 호출 (실패 예상)
curl -s https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer $TOKEN" | jq .

# 7. 설정 원복
sed -i 's/token_expiry: 10/token_expiry: 3600/' configs/auth-server.yaml
docker compose restart auth-server
```

**예상 응답 (만료 후):**
```json
{"error":"토큰이 만료되었습니다"}
```

---

## 시나리오 6: 인증서 없이 테스트

### 테스트 6-1: 클라이언트 인증서 없이 요청

```bash
curl -X POST https://localhost:8443/token \
    --cacert certs/ca/ca.pem \
    -v 2>&1 | grep -E "(SSL|alert|error)"
```

**예상 결과:**
```
* TLSv1.3 (IN), TLS alert, certificate required
* OpenSSL SSL_connect: SSL_ERROR_SYSCALL
```

### 테스트 6-2: CA 인증서 없이 요청

```bash
curl -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    2>&1 | grep -i "certificate"
```

**예상 결과:**
```
curl: (60) SSL certificate problem: unable to get local issuer certificate
```

### 테스트 6-3: 잘못된 인증서로 요청

```bash
# 다른 CA로 서명된 인증서 생성
openssl req -x509 -newkey rsa:2048 \
    -keyout /tmp/fake-key.pem \
    -out /tmp/fake-cert.pem \
    -days 1 -nodes \
    -subj "/CN=fake-client" 2>/dev/null

# 잘못된 인증서로 요청
curl -X POST https://localhost:8443/token \
    --cert /tmp/fake-cert.pem \
    --key /tmp/fake-key.pem \
    --cacert certs/ca/ca.pem \
    -v 2>&1 | grep -E "(alert|error)"

# 정리
rm /tmp/fake-*.pem
```

**예상 결과:**
```
* TLSv1.3 (IN), TLS alert, unknown CA
```

---

## 시나리오 7: 잘못된 토큰 테스트

### 테스트 7-1: Authorization 헤더 없이 요청

```bash
curl -s https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem | jq .
```

**예상 응답 (401):**
```json
{"error":"Authorization 헤더가 필요합니다"}
```

### 테스트 7-2: 잘못된 토큰 형식

```bash
curl -s https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer invalid-token" | jq .
```

**예상 응답 (401):**
```json
{"error":"유효하지 않은 토큰입니다"}
```

### 테스트 7-3: 변조된 토큰

```bash
# 정상 토큰 획득
TOKEN=$(curl -s -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq -r '.access_token')

# 토큰 마지막 글자 변경 (변조)
TAMPERED_TOKEN="${TOKEN:0:-1}X"

# 변조된 토큰으로 요청
curl -s https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer $TAMPERED_TOKEN" | jq .
```

**예상 응답 (401):**
```json
{"error":"토큰 서명이 유효하지 않습니다"}
```

### 테스트 7-4: Bearer 접두사 누락

```bash
TOKEN=$(curl -s -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq -r '.access_token')

# Bearer 없이 요청
curl -s https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: $TOKEN" | jq .
```

**예상 응답 (401):**
```json
{"error":"Authorization 헤더가 필요합니다"}
```

---

## 웹 UI 테스트

### Cert Issuer UI

```bash
# 브라우저에서 접속
xdg-open http://localhost:8080  # Linux
open http://localhost:8080       # macOS
```

**테스트 항목:**
1. CA 상태 뱃지 확인
2. "Root CA 생성" 버튼 클릭
3. 인증서 발급 폼 작성
4. ZIP 파일 다운로드 확인

### Test Client UI

```bash
xdg-open http://localhost:3000  # Linux
open http://localhost:3000       # macOS
```

**테스트 항목:**
1. "테스트 요청" 버튼 클릭
2. Step 1 (토큰 획득) 결과 확인
3. Step 2 (데이터 조회) 결과 확인
4. 전체 성공/실패 표시 확인

---

## 일반적인 문제 해결

### 문제 1: "connection refused"

```bash
# 서비스 상태 확인
docker compose ps

# 서비스 시작
docker compose up -d

# 로그 확인
docker compose logs auth-server
```

### 문제 2: "certificate required"

```bash
# 인증서 파일 확인
ls -la certs/client/

# 인증서 내용 확인
openssl x509 -in certs/client/cert.pem -noout -subject
```

### 문제 3: "certificate signed by unknown authority"

```bash
# CA로 인증서 검증
openssl verify -CAfile certs/ca/ca.pem certs/client/cert.pem

# CA 인증서 확인
openssl x509 -in certs/ca/ca.pem -noout -issuer -subject
```

### 문제 4: "bad certificate"

```bash
# 인증서 만료 확인
openssl x509 -in certs/client/cert.pem -noout -dates

# 인증서 체인 확인
openssl verify -CAfile certs/ca/ca.pem certs/client/cert.pem
```

### 문제 5: Redis 연결 실패

```bash
# Redis 상태 확인
docker compose exec redis redis-cli ping

# Redis 재시작
docker compose restart redis

# 로그 확인
docker compose logs redis
```

### 문제 6: 인증서 권한 문제

```bash
# 권한 확인
ls -la certs/

# 권한 수정
chmod 644 certs/ca/ca.pem
chmod 644 certs/server/cert.pem certs/client/cert.pem
chmod 600 certs/server/key.pem certs/client/key.pem certs/ca/ca-key.pem
```

### 문제 7: Docker 볼륨 문제

```bash
# 컨테이너 내부 확인
docker compose exec auth-server ls -la /certs/
docker compose exec auth-server cat /certs/ca/ca.pem | head -5
```

---

## 테스트 체크리스트

```bash
# 자동 테스트 스크립트
#!/bin/bash
set -e

echo "=== mTLS 인증 시스템 테스트 ==="

echo -n "[1/10] CA 상태 확인... "
curl -sf http://localhost:8080/api/ca/status | jq -e '.exists' > /dev/null && echo "OK" || echo "FAIL"

echo -n "[2/10] 토큰 발급... "
TOKEN=$(curl -sf -X POST https://localhost:8443/token \
    --cert certs/client/cert.pem \
    --key certs/client/key.pem \
    --cacert certs/ca/ca.pem | jq -r '.access_token')
[ -n "$TOKEN" ] && echo "OK" || echo "FAIL"

echo -n "[3/10] API 호출... "
curl -sf https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer $TOKEN" | jq -e '.message' > /dev/null && echo "OK" || echo "FAIL"

echo -n "[4/10] 토큰 없이 요청 (401 예상)... "
STATUS=$(curl -s -o /dev/null -w "%{http_code}" https://localhost:9443/api/data --cacert certs/ca/ca.pem)
[ "$STATUS" = "401" ] && echo "OK" || echo "FAIL (got $STATUS)"

echo -n "[5/10] 잘못된 토큰 (401 예상)... "
STATUS=$(curl -s -o /dev/null -w "%{http_code}" https://localhost:9443/api/data \
    --cacert certs/ca/ca.pem \
    -H "Authorization: Bearer invalid")
[ "$STATUS" = "401" ] && echo "OK" || echo "FAIL (got $STATUS)"

echo -n "[6/10] Auth Server 헬스체크... "
curl -sf -k https://localhost:8443/health | jq -e '.status == "healthy"' > /dev/null && echo "OK" || echo "FAIL"

echo -n "[7/10] Test Server 헬스체크... "
curl -sf -k https://localhost:9443/health | jq -e '.status == "healthy"' > /dev/null && echo "OK" || echo "FAIL"

echo -n "[8/10] Redis 토큰 저장 확인... "
docker compose exec -T redis redis-cli exists "token:test-client" | grep -q "1" && echo "OK" || echo "FAIL"

echo -n "[9/10] Cert Issuer 접근... "
curl -sf http://localhost:8080/api/ca/status > /dev/null && echo "OK" || echo "FAIL"

echo -n "[10/10] Test Client 접근... "
curl -sf http://localhost:3000/health > /dev/null && echo "OK" || echo "FAIL"

echo "=== 테스트 완료 ==="
```

---

## 정리

```bash
# 서비스 중지
docker compose down

# 볼륨 포함 삭제
docker compose down -v

# 인증서 삭제
rm -rf certs/

# 다운로드한 ZIP 파일 삭제
rm -f *.zip
```

# 테스트 가이드

mTLS 인증 시스템 UI 기반 테스트 가이드입니다.

---

## 테스트 흐름 요약

```
1. Docker 서비스 시작
2. cert-issuer UI에서 CA 생성
3. cert-issuer UI에서 서버/클라이언트 인증서 발급
4. 서비스 재시작
5. test-client UI에서 전체 플로우 테스트
```

---

## Step 1: Docker 서비스 시작

```bash
cd /path/to/mtls-auth-system
docker compose up -d --build
```

### 초기 상태 확인
```bash
docker compose ps
```

**예상 결과:**
| 서비스 | 상태 | 이유 |
|--------|------|------|
| redis | 실행 중 | 인증서 불필요 |
| cert-issuer | 실행 중 | HTTP만 사용 |
| auth-server | 재시작 반복 | 인증서 없음 |
| test-server | 재시작 반복 | 인증서 없음 |
| test-client | 재시작 반복 | 인증서 없음 |

이 상태는 정상입니다. 인증서를 발급하면 해결됩니다.

---

## Step 2: CA 생성 (cert-issuer UI)

### 2-1. 브라우저에서 cert-issuer UI 접속

```
http://localhost:8080
```

### 2-2. Root CA 생성

1. **"Step 1: Root CA 관리"** 섹션 확인
2. CA 상태가 "CA가 없습니다"로 표시됨
3. **"Root CA 생성"** 버튼 클릭
4. 성공 메시지 확인: "CA가 성공적으로 생성되었습니다"
5. CA 상태가 "CA가 존재합니다"로 변경됨

---

## Step 3: 인증서 발급 (cert-issuer UI)

### 3-1. 서버 인증서 발급

1. **"Step 2: 서버/클라이언트 인증서 발급"** 섹션으로 이동
2. **"서버 인증서 발급"** (보라색) 버튼 클릭
3. 성공 메시지 확인: "서버 인증서가 /certs/server/에 저장되었습니다"
4. 인증서 상태에서 "서버 인증서"가 "발급됨"으로 변경됨

**자동 설정되는 값:**
- CN: `server`
- DNS Names: `auth-server`, `test-server`, `localhost`, `mtls-auth-server`, `mtls-test-server`
- 저장 위치: `/certs/server/cert.pem`, `/certs/server/key.pem`

### 3-2. 클라이언트 인증서 발급

1. **"클라이언트 인증서 발급"** (주황색) 버튼 클릭
2. 성공 메시지 확인: "클라이언트 인증서가 /certs/client/에 저장되었습니다"
3. 인증서 상태에서 "클라이언트 인증서"가 "발급됨"으로 변경됨

**자동 설정되는 값:**
- CN: `test-client`
- 저장 위치: `/certs/client/cert.pem`, `/certs/client/key.pem`

---

## Step 4: 서비스 재시작

인증서가 발급되었으므로 재시작 중이던 서비스들을 재시작합니다.

```bash
docker compose restart auth-server test-server test-client
```

### 상태 확인
```bash
docker compose ps
```

**예상 결과:** 모든 서비스가 `running` 상태

### 로그 확인 (선택)
```bash
# 각 서비스 로그 확인
docker compose logs auth-server
docker compose logs test-server
docker compose logs test-client
```

---

## Step 5: 전체 플로우 테스트 (test-client UI)

### 5-1. 브라우저에서 test-client UI 접속

```
http://localhost:3000
```

### 5-2. 테스트 실행

1. **"테스트 요청"** 버튼 클릭
2. 테스트 진행 상황 확인

### 5-3. 결과 확인

**성공 시:**
- 전체 결과: "테스트 성공!" (녹색)
- Step 1 (토큰 획득): 성공 (녹색)
  - HTTP 200
  - access_token 확인 가능
- Step 2 (데이터 조회): 성공 (녹색)
  - HTTP 200
  - 응답 데이터 확인 가능

**실패 시:**
- 전체 결과: "테스트 실패" (빨간색)
- 실패한 Step에서 에러 메시지 확인
- 아래 "문제 해결" 섹션 참조

---

## 전체 테스트 과정 요약

| 단계 | URL | 작업 |
|------|-----|------|
| 1 | - | `docker compose up -d --build` |
| 2 | http://localhost:8080 | Root CA 생성 |
| 3-1 | http://localhost:8080 | 서버 인증서 발급 |
| 3-2 | http://localhost:8080 | 클라이언트 인증서 발급 |
| 4 | - | `docker compose restart auth-server test-server test-client` |
| 5 | http://localhost:3000 | 테스트 요청 버튼 클릭 |

---

## 포트 요약

| 서비스 | URL | 용도 |
|--------|-----|------|
| cert-issuer | http://localhost:8080 | CA 생성, 인증서 발급 UI |
| test-client | http://localhost:3000 | mTLS 테스트 UI |
| auth-server | https://localhost:8443 | mTLS 인증 + JWT 발급 |
| test-server | https://localhost:9443 | JWT 검증 API |
| redis | localhost:6379 | 토큰 저장소 |

---

## 문제 해결

### "서버 인증서 발급에 실패했습니다"

**원인:** CA가 생성되지 않음
**해결:** Step 2에서 CA를 먼저 생성

### 서비스가 계속 재시작됨

**원인:** 인증서 파일이 없음
**해결:** Step 3에서 인증서 발급 후 `docker compose restart`

### test-client에서 "토큰 획득 실패"

```bash
# auth-server 로그 확인
docker compose logs auth-server
```

**가능한 원인:**
1. 클라이언트 인증서가 없음 → Step 3-2 확인
2. 서버 인증서가 없음 → Step 3-1 확인
3. 서비스 재시작 안함 → Step 4 실행

### test-client에서 "데이터 조회 실패"

```bash
# test-server 로그 확인
docker compose logs test-server
```

**가능한 원인:**
1. JWT 토큰이 유효하지 않음
2. test-server가 실행 중이 아님

### 인증서 상태가 "없음"으로 표시됨

브라우저 localStorage 문제일 수 있습니다. 실제 파일 확인:

```bash
# 컨테이너 내부 인증서 확인
docker compose exec cert-issuer ls -la /certs/
docker compose exec cert-issuer ls -la /certs/server/
docker compose exec cert-issuer ls -la /certs/client/
docker compose exec cert-issuer ls -la /certs/ca/
```

---

## 전체 초기화

모든 것을 처음부터 다시 시작하려면:

```bash
# 서비스 중지
docker compose down

# 인증서 삭제
rm -rf certs/*

# 브라우저 localStorage 초기화 (브라우저 개발자 도구에서)
localStorage.clear()

# 이미지 재빌드 및 시작
docker compose up -d --build
```

---

## CLI 테스트 (선택)

UI 대신 CLI로 테스트하려면:

### 토큰 발급
```bash
TOKEN=$(curl -s -X POST https://localhost:8443/token \
  --cert certs/client/cert.pem \
  --key certs/client/key.pem \
  --cacert certs/ca/ca.pem | jq -r '.access_token')

echo "Token: ${TOKEN:0:50}..."
```

### API 호출
```bash
curl -s https://localhost:9443/api/data \
  --cacert certs/ca/ca.pem \
  -H "Authorization: Bearer $TOKEN" | jq .
```

### Redis 토큰 확인
```bash
docker compose exec redis redis-cli keys "token:*"
docker compose exec redis redis-cli get "token:test-client"
```

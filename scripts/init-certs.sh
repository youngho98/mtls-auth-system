#!/bin/sh
# 인증서 초기화 스크립트
# cert-issuer API를 사용해 CA 및 서버 인증서 자동 생성

set -e

CERT_ISSUER_URL="${CERT_ISSUER_URL:-http://cert-issuer:8080}"
CERTS_DIR="${CERTS_DIR:-/certs}"
MAX_RETRIES=30
RETRY_INTERVAL=2

echo "[INFO] 인증서 초기화 시작..."

# cert-issuer 서버가 준비될 때까지 대기
wait_for_cert_issuer() {
    echo "[INFO] cert-issuer 서버 대기 중..."
    retries=0
    while [ $retries -lt $MAX_RETRIES ]; do
        if wget -q -O /dev/null "${CERT_ISSUER_URL}/health" 2>/dev/null; then
            echo "[INFO] cert-issuer 서버 준비됨"
            return 0
        fi
        retries=$((retries + 1))
        echo "[INFO] cert-issuer 대기 중... ($retries/$MAX_RETRIES)"
        sleep $RETRY_INTERVAL
    done
    echo "[ERROR] cert-issuer 서버 연결 실패"
    return 1
}

# CA 생성 (없는 경우)
generate_ca() {
    if [ -f "${CERTS_DIR}/ca/ca.pem" ] && [ -f "${CERTS_DIR}/ca/ca-key.pem" ]; then
        echo "[INFO] CA 인증서가 이미 존재합니다"
        return 0
    fi

    echo "[INFO] CA 인증서 생성 중..."

    response=$(wget -q -O - --post-data='{"cn":"mTLS Root CA","o":"mTLS Auth System","ou":"Security","validity_years":10}' \
        --header="Content-Type: application/json" \
        "${CERT_ISSUER_URL}/api/ca/generate" 2>&1) || {
        echo "[ERROR] CA 생성 실패: $response"
        return 1
    }

    echo "[INFO] CA 인증서 생성 완료"
}

# 서버 인증서 발급
issue_server_cert() {
    local cn="$1"
    local cert_dir="$2"
    local dns_names="$3"

    if [ -f "${cert_dir}/cert.pem" ] && [ -f "${cert_dir}/key.pem" ]; then
        echo "[INFO] ${cn} 인증서가 이미 존재합니다"
        return 0
    fi

    echo "[INFO] ${cn} 서버 인증서 발급 중..."

    # 디렉토리 생성
    mkdir -p "${cert_dir}"

    # 인증서 발급 요청
    response=$(wget -q -O - --post-data="{\"cn\":\"${cn}\",\"o\":\"mTLS Auth System\",\"ou\":\"Server\",\"validity_days\":365,\"dns_names\":[${dns_names}],\"save_to_server\":true,\"output_dir\":\"${cert_dir}\"}" \
        --header="Content-Type: application/json" \
        "${CERT_ISSUER_URL}/api/cert/issue" 2>&1) || {
        echo "[ERROR] ${cn} 인증서 발급 실패: $response"
        return 1
    }

    echo "[INFO] ${cn} 인증서 발급 완료"
}

# 메인 실행
main() {
    wait_for_cert_issuer || exit 1

    # CA 생성
    generate_ca || exit 1

    # auth-server 인증서 발급
    issue_server_cert "auth-server" "${CERTS_DIR}/server" '"auth-server","localhost","mtls-auth-server"'

    # test-server 인증서 발급
    issue_server_cert "test-server" "${CERTS_DIR}/test-server" '"test-server","localhost","mtls-test-server"'

    echo "[INFO] 모든 인증서 초기화 완료"
}

main

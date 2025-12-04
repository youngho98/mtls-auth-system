#!/bin/bash

# mTLS 인증 시스템 Docker 이미지 빌드 스크립트

set -e

echo "=========================================="
echo " mTLS 인증 시스템 - Docker 이미지 빌드"
echo "=========================================="

# 이미지 태그 (기본값: latest)
TAG=${1:-latest}

echo ""
echo "[1/4] cert-issuer 빌드 중..."
docker build -t mtls-cert-issuer:$TAG -f Dockerfile.cert-issuer .

echo ""
echo "[2/4] auth-server 빌드 중..."
docker build -t mtls-auth-server:$TAG -f Dockerfile.auth-server .

echo ""
echo "[3/4] test-server 빌드 중..."
docker build -t mtls-test-server:$TAG -f Dockerfile.test-server .

echo ""
echo "[4/4] test-client 빌드 중..."
docker build -t mtls-test-client:$TAG -f Dockerfile.test-client .

echo ""
echo "=========================================="
echo " 빌드 완료!"
echo "=========================================="
echo ""
echo "생성된 이미지:"
docker images | grep mtls-

echo ""
echo "실행 방법: docker-compose up -d"

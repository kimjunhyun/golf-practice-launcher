#!/bin/bash

echo "🚀 GitHub Private Repository 업로드 시작..."

# GitHub 저장소 URL 설정 (대표님의 username으로 변경)
GITHUB_USERNAME="$1"
if [ -z "$GITHUB_USERNAME" ]; then
    echo "❌ 사용법: ./upload_to_github.sh [GITHUB_USERNAME]"
    echo "예: ./upload_to_github.sh u1lab"
    exit 1
fi

REPO_URL="https://github.com/${GITHUB_USERNAME}/golf-practice-launcher.git"

echo "📡 Remote 저장소 연결: $REPO_URL"
git remote add origin "$REPO_URL"

echo "📤 GitHub에 업로드..."
git push -u origin main

echo "✅ 업로드 완료!"
echo "🔗 저장소 URL: $REPO_URL"

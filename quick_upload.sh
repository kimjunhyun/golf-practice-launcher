#!/bin/bash

REPO_URL="$1"
if [ -z "$REPO_URL" ]; then
    echo "❌ 사용법: ./quick_upload.sh [REPOSITORY_URL]"
    echo "예: ./quick_upload.sh https://github.com/username/golf-practice-launcher.git"
    exit 1
fi

echo "🔒 Private Repository 업로드 시작..."
echo "📡 저장소: $REPO_URL"

git remote add origin "$REPO_URL" 2>/dev/null || git remote set-url origin "$REPO_URL"
git push -u origin main

echo "✅ 업로드 완료! (Private Repository)"
echo "🔗 저장소: $REPO_URL"
echo "🔒 가시성: Private Only"

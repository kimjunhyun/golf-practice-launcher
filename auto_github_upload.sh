#!/bin/bash

# GitHub Personal Access Token으로 자동 업로드
TOKEN="$1"
USERNAME="$2"
REPO_NAME="golf-practice-launcher"

if [ -z "$TOKEN" ] || [ -z "$USERNAME" ]; then
    echo "❌ 사용법: ./auto_github_upload.sh [TOKEN] [USERNAME]"
    echo "TOKEN: GitHub Personal Access Token"
    echo "USERNAME: GitHub username"
    exit 1
fi

echo "🔒 GitHub Private Repository 자동 생성 및 업로드..."

# 1. Repository 생성 (Private)
curl -H "Authorization: token $TOKEN" \
     -d '{"name":"$REPO_NAME","private":true,"description":"Windows automation API server for golf simulator applications"}' \
     https://api.github.com/user/repos

# 2. Remote 추가
git remote add origin https://$USERNAME:$TOKEN@github.com/$USERNAME/$REPO_NAME.git

# 3. 업로드
git push -u origin main

echo "✅ Private Repository 생성 및 업로드 완료!"
echo "🔗 URL: https://github.com/$USERNAME/$REPO_NAME"

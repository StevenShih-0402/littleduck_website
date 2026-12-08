#!/bin/sh
# deploy/ci/backend-bundle.sh
# 組出要上傳到 Hetzner 的部署包 bundle/：compose 檔、渲染好的 Nginx 站台、主機端腳本（含資料庫備份腳本 db-backup.sh、Docker build cache 清理腳本 docker-prune.sh）與映像 tag

# 用法：backend-bundle.sh <staging|production>
# 前置：工作目錄有 .image-ref（image-ref.sh 的輸出）；staging 需 API_STAGING_HOST、production 需 API_HOST。
# db-backup.sh、docker-prune.sh 兩個環境都帶，但排程只裝在 production（見 docs/db-backup-runbook.md、docs/disk-maintenance-runbook.md）。
set -eu

env_name=${1:?用法：backend-bundle.sh <staging|production>}
case "$env_name" in
    staging) compose=docker-compose.staging.yml; site=api-staging ;;
    production) compose=docker-compose.prod.yml; site=api ;;
    *) echo "未知環境：$env_name" >&2; exit 1 ;;
esac
[ -s .image-ref ] || { echo "缺少 .image-ref" >&2; exit 1; }

rm -rf bundle
mkdir -p bundle
cp "backend/$compose" bundle/
cp deploy/edge/install-sites.sh deploy/ci/remote-deploy.sh deploy/backup/db-backup.sh deploy/maintenance/docker-prune.sh bundle/
cp .image-ref bundle/image.txt
sh deploy/edge/render.sh bundle "$site"
ls -l bundle

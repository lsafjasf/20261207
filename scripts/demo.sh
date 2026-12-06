#!/usr/bin/env bash
# 端到端演示：播种 mock 样本 -> 权限视图 -> 逐词确认 -> 批注保护 -> 阶段推进 -> 失败处理。
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8080}"
DATA_DIR="${DATA_DIR:-$(mktemp -d)/notescribe-data}"

viewer="u-viewer"
annotator="u-annotator"
approver="u-approver"
admin="u-admin"

req() {
  local method="$1" path="$2" user="$3" body="${4:-}"
  if [[ -n "$body" ]]; then
    curl -sS -X "$method" -H "Content-Type: application/json" -H "X-User-Id: $user" \
      -d "$body" "$BASE$path"
  else
    curl -sS -X "$method" -H "X-User-Id: $user" "$BASE$path"
  fi
}

echo "== 1. 播种潦草/混写样本（annotator） =="
req POST /api/v1/mock/seed "$annotator"
echo

echo "== 2. viewer 视角：图像路径被脱敏 =="
req GET /api/v1/pages "$viewer"
echo

echo "== 3. annotator 视角：含笔迹区域与失败记录 =="
req GET /api/v1/pages/page-scribble "$annotator" | head -c 900
echo

echo "== 4. 审批员逐词确认 =="
first_pending="$(req GET /api/v1/pages/page-scribble/pending "$approver" \
  | python3 -c 'import json,sys; w=json.load(sys.stdin)[0]; print(w["id"], w["selected"])')"
word_id="$(awk '{print $1}' <<<"$first_pending")"
candidate="$(awk '{print $2}' <<<"$first_pending")"
req POST "/api/v1/words/$word_id/confirm" "$approver" "{\"candidate\":\"$candidate\"}"
echo

echo "== 5. 已确认词的批注回写被拒绝（409） =="
req POST "/api/v1/words/$word_id/annotate" "$annotator" '{"annotation":"尝试覆盖"}'
echo

echo "== 6. 阶段推进到逐词确认 =="
req POST /api/v1/pages/page-scribble/advance "$approver" >/dev/null
req POST /api/v1/pages/page-scribble/advance "$approver"
echo

echo "== 7. 失败记录处理 =="
fid="$(req GET /api/v1/failures "$annotator" | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])')"
req POST "/api/v1/failures/$fid/handle" "$annotator" '{"status":"resolved"}'
echo

echo "== 8. 管理员审计日志 =="
req GET /api/v1/audit "$admin" | python3 -m json.tool | head -30

echo
echo "JSON 数据目录: $DATA_DIR"

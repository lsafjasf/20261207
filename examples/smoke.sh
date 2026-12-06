#!/usr/bin/env bash
# 端到端冒烟：启动服务 -> 登记变更/变异 -> 跑测试 -> 分诊忽略并归档 -> 校验 JSON。
set -euo pipefail

ADDR="${ADDR:-127.0.0.1:18055}"
WORK="$(mktemp -d)"
DATA="${WORK}/data"
BASE="http://${ADDR}"

go build -o "${WORK}/serverd" ./cmd/serverd
"${WORK}/serverd" -addr "${ADDR}" -data "${DATA}" -seed &
SERVER_PID=$!
trap 'kill "${SERVER_PID}" 2>/dev/null || true' EXIT

# 等待健康检查通过。
for _ in $(seq 1 50); do
  if curl -sf "${BASE}/api/health" >/dev/null; then break; fi
  sleep 0.2
done

echo "== 薄弱区域（存活率优先于覆盖率） =="
curl -s "${BASE}/api/weak-areas" | head -c 600; echo

echo "== 存活变异 m-limit 的可复核分诊记录 =="
curl -s "${BASE}/api/triage/m-limit" | head -c 600; echo

echo "== 错误版本忽略应被拒绝（422） =="
curl -s -o /dev/null -w "%{http_code}\n" -X POST \
  "${BASE}/api/triage/m-limit/ignore" \
  -H 'Content-Type: application/json' \
  -d '{"reason":"x","testVersion":"wrong-version"}'

echo "== 正确校验后忽略并归档 =="
curl -s -X POST "${BASE}/api/triage/m-limit/ignore" \
  -H 'Content-Type: application/json' \
  -d '{"reason":"限流边界由外层网关保证","testVersion":"test-2026.12.01","actor":"qa-bot"}' \
  | head -c 400; echo
curl -s -X POST "${BASE}/api/triage/m-limit/archive" | head -c 400; echo

echo "== 归档文件 =="
curl -s "${BASE}/api/archive" | head -c 400; echo

echo "== 按文件版本查询未覆盖路径 =="
curl -s "${BASE}/api/uncovered?path=internal/auth/ratelimit.go&version=v1&sha256=sha-auth-1111" \
  | head -c 500; echo

echo "数据目录: ${DATA}"

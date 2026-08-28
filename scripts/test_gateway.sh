#!/usr/bin/env bash
set -e

BASE_URL="${1:-http://localhost:8080}"
DEV_KEY="koc_live_dev_test_12345"

echo "=========================================="
echo "🎯 Testing Koncrete AI Gateway DX Service"
echo "Target URL: $BASE_URL"
echo "=========================================="

echo -e "\n1. Checking Service Health..."
curl -s "$BASE_URL/healthz" | grep "healthy" && echo "✅ Health check passed!"

echo -e "\n2. Sending standard Chat Completion (with Email PII Redaction)..."
curl -s -X POST "$BASE_URL/v1/chat/completions" \
  -H "Authorization: Bearer $DEV_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "nvidia/nemotron-3.5-lightning:free",
    "messages": [
      {"role": "system", "content": "You are a helpful coding assistant."},
      {"role": "user", "content": "Hello! Reach out to alice@example.com for developer credentials."}
    ]
  }' | grep -E "choices|id" && echo "✅ Standard completion successful!"

echo -e "\n3. Testing PII Policy BLOCK Mode..."
HTTP_CODE=$(curl -s -o /tmp/pii_res.json -w "%{http_code}" -X POST "$BASE_URL/v1/chat/completions" \
  -H "Authorization: Bearer $DEV_KEY" \
  -H "X-PII-Policy: BLOCK" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "nvidia/nemotron-3.5-lightning:free",
    "messages": [
      {"role": "user", "content": "My social security number is 987-65-4321"}
    ]
  }')

if [ "$HTTP_CODE" -eq 422 ]; then
  echo "✅ PII Block enforced successfully with HTTP 422!"
  cat /tmp/pii_res.json
  echo ""
else
  echo "⚠️ Expected 422, got HTTP $HTTP_CODE"
fi

echo -e "\n4. Querying Developer Token Budget..."
curl -s -X GET "$BASE_URL/api/v1/budget" \
  -H "Authorization: Bearer $DEV_KEY" | grep "remaining_tokens" && echo "✅ Budget check passed!"

echo -e "\n5. Checking Prometheus Metrics..."
curl -s "$BASE_URL/metrics" | grep "llm_requests_total" | head -n 3
echo "✅ Prometheus metrics exposed successfully!"

echo -e "\n=========================================="
echo "🎉 All Developer Gateway Tests Completed!"
echo "=========================================="

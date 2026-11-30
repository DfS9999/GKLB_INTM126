#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
WORKSPACE_DIR="$(cd "${REPO_DIR}/.." && pwd)"
export PATH="${REPO_DIR}/bin:${WORKSPACE_DIR}/.local/bin:${WORKSPACE_DIR}/fabric-samples/bin:${PATH}"

BP_URL="${BP_URL:-http://127.0.0.1:8081}"
GYOR_URL="${GYOR_URL:-http://127.0.0.1:8082}"

PASS_COUNT=0

pass() {
    PASS_COUNT=$((PASS_COUNT + 1))
    echo "  [PASS] $1"
}

fail() {
    echo "  [FAIL] $1" >&2
    exit 1
}

assert_eq() {
    local actual="$1"
    local expected="$2"
    local msg="$3"
    if [ "${actual}" != "${expected}" ]; then
        echo "  Response body: ${HTTP_BODY:-<empty>}" >&2
        fail "${msg}: expected '${expected}', got '${actual}'"
    fi
    pass "${msg}"
}

http_req() {
    local method="$1"
    local url="$2"
    local token="${3:-}"
    local body="${4:-}"
    local tmp
    tmp="$(mktemp)"
    local code
    if [ -n "${token}" ] && [ -n "${body}" ]; then
        code="$(curl -sS -o "${tmp}" -w '%{http_code}' -X "${method}" -H "Authorization: Bearer ${token}" -H "Content-Type: application/json" -d "${body}" "${url}")"
    elif [ -n "${token}" ]; then
        code="$(curl -sS -o "${tmp}" -w '%{http_code}' -X "${method}" -H "Authorization: Bearer ${token}" "${url}")"
    elif [ -n "${body}" ]; then
        code="$(curl -sS -o "${tmp}" -w '%{http_code}' -X "${method}" -H "Content-Type: application/json" -d "${body}" "${url}")"
    else
        code="$(curl -sS -o "${tmp}" -w '%{http_code}' -X "${method}" "${url}")"
    fi
    HTTP_CODE="${code}"
    HTTP_BODY="$(cat "${tmp}")"
    rm -f "${tmp}"
}

echo "============================================================"
echo " GKLB_INTM126 End-to-End Integration Test Harness"
echo "============================================================"

echo "[1/8] Checking React SPA serving & /api/info on both organizations"
http_req GET "${BP_URL}/"
assert_eq "${HTTP_CODE}" "200" "TelephelyBudapest serves unified React SPA (200)"
echo "${HTTP_BODY}" | grep -q '<div id="root">' || fail "Budapest index.html missing root mount"
pass "TelephelyBudapest HTML contains React root"

http_req GET "${GYOR_URL}/"
assert_eq "${HTTP_CODE}" "200" "TelephelyGyor serves unified React SPA (200)"
echo "${HTTP_BODY}" | grep -q '<div id="root">' || fail "Gyor index.html missing root mount"
pass "TelephelyGyor HTML contains React root"

http_req GET "${BP_URL}/api/info"
assert_eq "${HTTP_CODE}" "200" "TelephelyBudapest /api/info returns 200"
assert_eq "$(echo "${HTTP_BODY}" | jq -r '.orgMsp')" "TelephelyBudapestMSP" "Port 8081 serves TelephelyBudapestMSP"
BP_HAS_USERS="$(echo "${HTTP_BODY}" | jq -r '.hasUsers')"

http_req GET "${GYOR_URL}/api/info"
assert_eq "${HTTP_CODE}" "200" "TelephelyGyor /api/info returns 200"
assert_eq "$(echo "${HTTP_BODY}" | jq -r '.orgMsp')" "TelephelyGyorMSP" "Port 8082 serves TelephelyGyorMSP"
GYOR_HAS_USERS="$(echo "${HTTP_BODY}" | jq -r '.hasUsers')"

echo "[2/8] Testing Option 2 empty-DB first-user bootstrap & public registration lockout"
if [ "${BP_HAS_USERS}" = "false" ]; then
    http_req POST "${BP_URL}/api/auth/register" "" '{"username":"budapest","password":"pass1234"}'
    assert_eq "${HTTP_CODE}" "201" "TelephelyBudapest empty DB accepts initial user bootstrap (201)"
    BP_TOKEN="$(echo "${HTTP_BODY}" | jq -r '.token')"
else
    http_req POST "${BP_URL}/api/auth/login" "" '{"username":"budapest","password":"pass1234"}'
    assert_eq "${HTTP_CODE}" "200" "TelephelyBudapest login succeeds (200)"
    BP_TOKEN="$(echo "${HTTP_BODY}" | jq -r '.token')"
fi

http_req POST "${BP_URL}/api/auth/register" "" '{"username":"stranger_bp","password":"pass1234"}'
assert_eq "${HTTP_CODE}" "403" "TelephelyBudapest locks public /api/auth/register after first user (403)"

if [ "${GYOR_HAS_USERS}" = "false" ]; then
    http_req POST "${GYOR_URL}/api/auth/register" "" '{"username":"gyor","password":"pass1234"}'
    assert_eq "${HTTP_CODE}" "201" "TelephelyGyor empty DB accepts initial user bootstrap (201)"
    GYOR_TOKEN="$(echo "${HTTP_BODY}" | jq -r '.token')"
else
    http_req POST "${GYOR_URL}/api/auth/login" "" '{"username":"gyor","password":"pass1234"}'
    assert_eq "${HTTP_CODE}" "200" "TelephelyGyor login succeeds (200)"
    GYOR_TOKEN="$(echo "${HTTP_BODY}" | jq -r '.token')"
fi

http_req POST "${GYOR_URL}/api/auth/register" "" '{"username":"stranger_gyor","password":"pass1234"}'
assert_eq "${HTTP_CODE}" "403" "TelephelyGyor locks public /api/auth/register after first user (403)"

echo "[3/8] Testing local per-org user add/delete and JWT isolation"
http_req GET "${GYOR_URL}/api/users" "${BP_TOKEN}"
assert_eq "${HTTP_CODE}" "401" "TelephelyBudapest JWT is rejected by TelephelyGyor (401)"

http_req POST "${BP_URL}/api/users" "${BP_TOKEN}" '{"username":"janos_bp","password":"secret123"}'
assert_eq "${HTTP_CODE}" "201" "Added user janos_bp in TelephelyBudapest"

http_req GET "${GYOR_URL}/api/users" "${GYOR_TOKEN}"
assert_eq "$(echo "${HTTP_BODY}" | jq '[.[] | select(.username=="janos_bp")] | length')" "0" "janos_bp does NOT exist in TelephelyGyor DB"

http_req POST "${BP_URL}/api/auth/login" "" '{"username":"janos_bp","password":"secret123"}'
assert_eq "${HTTP_CODE}" "200" "janos_bp logs in to TelephelyBudapest"
JANOS_TOKEN="$(echo "${HTTP_BODY}" | jq -r '.token')"

http_req DELETE "${BP_URL}/api/users/budapest" "${BP_TOKEN}"
assert_eq "${HTTP_CODE}" "400" "Self-deletion blocked (400)"

http_req DELETE "${BP_URL}/api/users/janos_bp" "${BP_TOKEN}"
assert_eq "${HTTP_CODE}" "200" "Deleted user janos_bp from TelephelyBudapest"

http_req GET "${BP_URL}/api/parts" "${JANOS_TOKEN}"
assert_eq "${HTTP_CODE}" "401" "Deleted user's existing JWT is immediately invalidated (401)"

echo "[4/8] Registering 3 auto part types across both organizations"
SUFFIX="$(date +%s)"
ENG_ID="ENG-${SUFFIX}"
TRN_ID="TRN-${SUFFIX}"
BRK_ID="BRK-${SUFFIX}"

http_req POST "${BP_URL}/api/parts" "${BP_TOKEN}" "{\"typeId\":\"ENG\",\"elementId\":\"${ENG_ID}\",\"mileageKm\":85000,\"fuelType\":\"Diesel\",\"description\":\"2.0 TDI engine registered in Budapest\"}"
assert_eq "${HTTP_CODE}" "201" "TelephelyBudapest registered Engine ${ENG_ID}"
assert_eq "$(echo "${HTTP_BODY}" | jq -r '.ownerOrg')" "TelephelyBudapestMSP" "Engine initial owner is TelephelyBudapestMSP"

http_req POST "${GYOR_URL}/api/parts" "${GYOR_TOKEN}" "{\"typeId\":\"TRN\",\"elementId\":\"${TRN_ID}\",\"gearCount\":6,\"transmissionType\":\"Manual\",\"description\":\"6-speed gearbox registered in Gyor\"}"
assert_eq "${HTTP_CODE}" "201" "TelephelyGyor registered Transmission ${TRN_ID}"
assert_eq "$(echo "${HTTP_BODY}" | jq -r '.ownerOrg')" "TelephelyGyorMSP" "Transmission initial owner is TelephelyGyorMSP"

http_req POST "${BP_URL}/api/parts" "${BP_TOKEN}" "{\"typeId\":\"BRK\",\"elementId\":\"${BRK_ID}\",\"brakeType\":\"Ceramic\",\"padThicknessMm\":12,\"description\":\"Front brake module registered in Budapest\"}"
assert_eq "${HTTP_CODE}" "201" "TelephelyBudapest registered Brake ${BRK_ID}"

echo "[5/8] Verifying ownership guard and moving ${ENG_ID} back and forth between orgs"
http_req POST "${GYOR_URL}/api/parts/ENG/${ENG_ID}/repairs" "${GYOR_TOKEN}" '{"description":"Unauthorized repair"}'
assert_eq "${HTTP_CODE}" "403" "TelephelyGyor blocked from repairing Budapest-owned part (403)"

http_req POST "${BP_URL}/api/parts/ENG/${ENG_ID}/repairs" "${BP_TOKEN}" '{"description":""}'
assert_eq "${HTTP_CODE}" "400" "Empty repair description rejected (400)"

http_req POST "${BP_URL}/api/parts/ENG/${ENG_ID}/repairs" "${BP_TOKEN}" '{"description":"Timing belt replaced in Budapest"}'
assert_eq "${HTTP_CODE}" "200" "TelephelyBudapest logged repair #1 on ${ENG_ID}"
assert_eq "$(echo "${HTTP_BODY}" | jq -r '.lastEvent.description')" "Timing belt replaced in Budapest" "Repair #1 description persisted"

http_req POST "${BP_URL}/api/parts/ENG/${ENG_ID}/transfer" "${BP_TOKEN}" '{"targetOrgMsp":"TelephelyGyorMSP","description":"Shipped engine to Gyor"}'
assert_eq "${HTTP_CODE}" "200" "TelephelyBudapest transferred ${ENG_ID} to TelephelyGyorMSP"
assert_eq "$(echo "${HTTP_BODY}" | jq -r '.ownerOrg')" "TelephelyGyorMSP" "Engine owner is now TelephelyGyorMSP"

http_req POST "${BP_URL}/api/parts/ENG/${ENG_ID}/repairs" "${BP_TOKEN}" '{"description":"Late Budapest repair"}'
assert_eq "${HTTP_CODE}" "403" "TelephelyBudapest blocked from repairing after transfer (403)"

http_req POST "${GYOR_URL}/api/parts/ENG/${ENG_ID}/repairs" "${GYOR_TOKEN}" '{"description":"Turbocharger serviced in Gyor"}'
assert_eq "${HTTP_CODE}" "200" "TelephelyGyor logged repair #2 on ${ENG_ID}"
assert_eq "$(echo "${HTTP_BODY}" | jq -r '.lastEvent.description')" "Turbocharger serviced in Gyor" "Repair #2 description persisted in Gyor"

http_req POST "${GYOR_URL}/api/parts/ENG/${ENG_ID}/transfer" "${GYOR_TOKEN}" '{"targetOrgMsp":"TelephelyBudapestMSP","description":"Returned engine to Budapest"}'
assert_eq "${HTTP_CODE}" "200" "TelephelyGyor transferred ${ENG_ID} back to TelephelyBudapestMSP"
assert_eq "$(echo "${HTTP_BODY}" | jq -r '.ownerOrg')" "TelephelyBudapestMSP" "Engine owner restored to TelephelyBudapestMSP"

echo "[6/8] Verifying composite-key filtering & identical blockchain history on BOTH peers"
http_req GET "${GYOR_URL}/api/parts?typeId=ENG" "${GYOR_TOKEN}"
assert_eq "${HTTP_CODE}" "200" "TelephelyGyor filtered ListParts?typeId=ENG succeeds"
assert_eq "$(echo "${HTTP_BODY}" | jq "[.[] | select(.elementId==\"${ENG_ID}\")] | length")" "1" "Engine ${ENG_ID} visible on Gyor peer"

http_req GET "${BP_URL}/api/parts/ENG/${ENG_ID}/history" "${BP_TOKEN}"
assert_eq "${HTTP_CODE}" "200" "Budapest peer GetPartHistory returns 200"
BP_HIST="${HTTP_BODY}"

http_req GET "${GYOR_URL}/api/parts/ENG/${ENG_ID}/history" "${GYOR_TOKEN}"
assert_eq "${HTTP_CODE}" "200" "Gyor peer GetPartHistory returns 200"
GYOR_HIST="${HTTP_BODY}"

assert_eq "$(echo "${BP_HIST}" | jq 'length')" "5" "Budapest peer reports all 5 immutable ledger transactions"
assert_eq "$(echo "${GYOR_HIST}" | jq 'length')" "5" "Gyor peer reports identical 5 immutable ledger transactions"
assert_eq "$(echo "${BP_HIST}" | jq -r '[.[].txId] | join(",")')" "$(echo "${GYOR_HIST}" | jq -r '[.[].txId] | join(",")')" "TxIDs match identically across both peers"

echo "[7/8] Verifying 7 containers running, zero leftover build containers, and loopback-only port bindings (127.0.0.1)"
RUNNING="$(docker ps --filter 'status=running' --format '{{.Names}}' | grep -E '^(orderer\.example\.com|peer0\.telephely|cc\.telephely|app\.telephely)' | wc -l | tr -d ' ')"
assert_eq "${RUNNING}" "7" "Exactly 7 project Docker containers are running"

NETWORK_TOTAL="$(docker ps -a --filter 'network=autoparts_net' --format '{{.Names}}' | wc -l | tr -d ' ')"
assert_eq "${NETWORK_TOTAL}" "7" "Zero extra or unstarted containers exist on autoparts_net"

FABRIC_LEFTOVERS="$(docker ps -a --filter 'label=org.hyperledger.fabric.chaincode.type=GOLANG' -q | wc -l | tr -d ' ')"
assert_eq "${FABRIC_LEFTOVERS}" "0" "Zero leftover Fabric Docker-builder containers exist"

DEV_PEERS="$(docker ps -a --filter 'name=dev-peer' -q | wc -l | tr -d ' ')"
assert_eq "${DEV_PEERS}" "0" "Zero dynamically spawned dev-peer containers exist"

EXPOSED_PUBLIC="$(docker ps --format '{{.Names}} {{.Ports}}' | grep -E '^(orderer\.example\.com|peer0\.telephely|cc\.telephely|app\.telephely)' | { grep -E '0\.0\.0\.0|:::' || true; } | wc -l | tr -d ' ')"
assert_eq "${EXPOSED_PUBLIC}" "0" "Zero project containers bound to 0.0.0.0 / public interfaces"

echo "[8/8] Verifying identical block height & hash across both peers"
BP_INFO="$(FABRIC_CFG_PATH="${REPO_DIR}/network/peercfg" CORE_PEER_TLS_ENABLED=true CORE_PEER_LOCALMSPID=TelephelyBudapestMSP CORE_PEER_TLS_ROOTCERT_FILE="${REPO_DIR}/network/organizations/peerOrganizations/telephelybudapest.example.com/peers/peer0.telephelybudapest.example.com/tls/ca.crt" CORE_PEER_MSPCONFIGPATH="${REPO_DIR}/network/organizations/peerOrganizations/telephelybudapest.example.com/users/Admin@telephelybudapest.example.com/msp" CORE_PEER_ADDRESS=localhost:7051 peer channel getinfo -c autopartchannel 2>/dev/null | sed 's/^Blockchain info: //')"
GYOR_INFO="$(FABRIC_CFG_PATH="${REPO_DIR}/network/peercfg" CORE_PEER_TLS_ENABLED=true CORE_PEER_LOCALMSPID=TelephelyGyorMSP CORE_PEER_TLS_ROOTCERT_FILE="${REPO_DIR}/network/organizations/peerOrganizations/telephelygyor.example.com/peers/peer0.telephelygyor.example.com/tls/ca.crt" CORE_PEER_MSPCONFIGPATH="${REPO_DIR}/network/organizations/peerOrganizations/telephelygyor.example.com/users/Admin@telephelygyor.example.com/msp" CORE_PEER_ADDRESS=localhost:9051 peer channel getinfo -c autopartchannel 2>/dev/null | sed 's/^Blockchain info: //')"
assert_eq "$(echo "${BP_INFO}" | jq -r '.currentBlockHash')" "$(echo "${GYOR_INFO}" | jq -r '.currentBlockHash')" "Both peers share identical currentBlockHash"

echo "============================================================"
echo " ALL ${PASS_COUNT} E2E ASSERTIONS PASSED!"
echo "============================================================"

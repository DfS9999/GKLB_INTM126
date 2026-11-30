#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
WORKSPACE_DIR="$(cd "${REPO_DIR}/.." && pwd)"

export PATH="${REPO_DIR}/bin:${WORKSPACE_DIR}/.local/bin:${WORKSPACE_DIR}/.local/node/bin:${WORKSPACE_DIR}/fabric-samples/bin:${PATH}"

FABRIC_VERSION="2.5.16"
CHANNEL_NAME="autopartchannel"
CC_NAME="autoparts"
CC_VERSION="1.0"
CC_SEQUENCE="1"
CC_SRC_PATH="${REPO_DIR}/chaincode"

ORDERER_CA="${SCRIPT_DIR}/organizations/ordererOrganizations/example.com/tlsca/tlsca.example.com-cert.pem"
ORDERER_ADMIN_TLS_CERT="${SCRIPT_DIR}/organizations/ordererOrganizations/example.com/orderers/orderer.example.com/tls/server.crt"
ORDERER_ADMIN_TLS_KEY="${SCRIPT_DIR}/organizations/ordererOrganizations/example.com/orderers/orderer.example.com/tls/server.key"

BP_TLS_CA="${SCRIPT_DIR}/organizations/peerOrganizations/telephelybudapest.example.com/peers/peer0.telephelybudapest.example.com/tls/ca.crt"
GYOR_TLS_CA="${SCRIPT_DIR}/organizations/peerOrganizations/telephelygyor.example.com/peers/peer0.telephelygyor.example.com/tls/ca.crt"

ensure_fabric_bins() {
    if command -v cryptogen >/dev/null 2>&1 && command -v configtxgen >/dev/null 2>&1 && \
       command -v osnadmin >/dev/null 2>&1 && command -v peer >/dev/null 2>&1; then
        return 0
    fi
    echo "==> Downloading Hyperledger Fabric v${FABRIC_VERSION} Linux CLI binaries into ${REPO_DIR}/bin"
    local tmp
    tmp="$(mktemp -d)"
    curl -fsSL "https://github.com/hyperledger/fabric/releases/download/v${FABRIC_VERSION}/hyperledger-fabric-linux-amd64-${FABRIC_VERSION}.tar.gz" | tar -xz -C "${tmp}"
    mkdir -p "${REPO_DIR}/bin"
    mv "${tmp}/bin/cryptogen" "${tmp}/bin/configtxgen" "${tmp}/bin/osnadmin" "${tmp}/bin/peer" "${REPO_DIR}/bin/"
    rm -rf "${tmp}"
}

set_org_env() {
    local org="$1"
    export FABRIC_CFG_PATH="${SCRIPT_DIR}/peercfg"
    export CORE_PEER_TLS_ENABLED=true
    if [ "${org}" = "budapest" ]; then
        export CORE_PEER_LOCALMSPID="TelephelyBudapestMSP"
        export CORE_PEER_TLS_ROOTCERT_FILE="${BP_TLS_CA}"
        export CORE_PEER_MSPCONFIGPATH="${SCRIPT_DIR}/organizations/peerOrganizations/telephelybudapest.example.com/users/Admin@telephelybudapest.example.com/msp"
        export CORE_PEER_ADDRESS="localhost:7051"
    else
        export CORE_PEER_LOCALMSPID="TelephelyGyorMSP"
        export CORE_PEER_TLS_ROOTCERT_FILE="${GYOR_TLS_CA}"
        export CORE_PEER_MSPCONFIGPATH="${SCRIPT_DIR}/organizations/peerOrganizations/telephelygyor.example.com/users/Admin@telephelygyor.example.com/msp"
        export CORE_PEER_ADDRESS="localhost:9051"
    fi
}

wait_for_port() {
    local host="$1" port="$2"
    for _ in $(seq 1 25); do
        if (echo > "/dev/tcp/${host}/${port}") >/dev/null 2>&1; then
            return 0
        fi
        sleep 1
    done
    echo "Timed out waiting for ${host}:${port}" >&2
    return 1
}

wait_for_http() {
    local url="$1"
    for _ in $(seq 1 25); do
        if curl -fsS "${url}" >/dev/null 2>&1; then
            return 0
        fi
        sleep 1
    done
    echo "Timed out waiting for ${url}" >&2
    return 1
}

build_chaincode_image() {
    echo "==> Compiling static Go chaincode binary"
    mkdir -p "${CC_SRC_PATH}/bin"
    local mod_flag=""
    [ -d "${CC_SRC_PATH}/vendor" ] && mod_flag="-mod=vendor"
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go -C "${CC_SRC_PATH}" build ${mod_flag} -o bin/autoparts-cc .

    echo "==> Building autoparts-cc:local Docker image"
    docker build -t autoparts-cc:local "${CC_SRC_PATH}"
}

package_ccaas() {
    local tmp
    tmp="$(mktemp -d)"
    mkdir -p "${tmp}/src" "${tmp}/pkg"

    cat > "${tmp}/src/connection.json" <<'EOF'
{
  "address": "cc.{{.peername}}:9999",
  "dial_timeout": "10s",
  "tls_required": false
}
EOF

    cat > "${tmp}/pkg/metadata.json" <<EOF
{
  "type": "ccaas",
  "label": "${CC_NAME}_${CC_VERSION}"
}
EOF

    tar -C "${tmp}/src" -czf "${tmp}/pkg/code.tar.gz" connection.json
    tar -C "${tmp}/pkg" -czf "${SCRIPT_DIR}/${CC_NAME}.tar.gz" metadata.json code.tar.gz
    rm -rf "${tmp}"
}

build_app_image() {
    [ -d "${REPO_DIR}/frontend/node_modules" ] || npm --prefix "${REPO_DIR}/frontend" ci

    echo "==> Building unified React frontend (Vite production bundle)"
    npm --prefix "${REPO_DIR}/frontend" run build
    rm -rf "${REPO_DIR}/backend/web"
    cp -r "${REPO_DIR}/frontend/dist" "${REPO_DIR}/backend/web"

    echo "==> Compiling static Go backend binary"
    mkdir -p "${REPO_DIR}/backend/bin"
    local mod_flag=""
    [ -d "${REPO_DIR}/backend/vendor" ] && mod_flag="-mod=vendor"
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go -C "${REPO_DIR}/backend" build ${mod_flag} -o bin/autoparts-server .

    echo "==> Building autoparts-app:local Docker image"
    docker build -t autoparts-app:local "${REPO_DIR}/backend"
}

network_down() {
    echo "==> Stopping containers and removing volumes"
    docker compose -f "${SCRIPT_DIR}/docker-compose.yaml" down --volumes --remove-orphans || true

    rm -rf "${SCRIPT_DIR}/organizations" "${SCRIPT_DIR}/channel-artifacts" "${SCRIPT_DIR}/${CC_NAME}.tar.gz"
    echo "==> Clean teardown complete"
}

network_up() {
    ensure_fabric_bins
    network_down
    cd "${SCRIPT_DIR}"

    echo "==> 1/7 Generating X.509 certificates via cryptogen"
    cryptogen generate --config="${SCRIPT_DIR}/crypto-config.yaml" --output="${SCRIPT_DIR}/organizations"

    echo "==> 2/7 Generating channel genesis block for '${CHANNEL_NAME}'"
    mkdir -p "${SCRIPT_DIR}/channel-artifacts"
    FABRIC_CFG_PATH="${SCRIPT_DIR}" configtxgen \
        -profile AutoPartChannel \
        -outputBlock "${SCRIPT_DIR}/channel-artifacts/${CHANNEL_NAME}.block" \
        -channelID "${CHANNEL_NAME}"

    echo "==> 3/7 Starting Fabric orderer and 2 organization peers"
    docker compose -f "${SCRIPT_DIR}/docker-compose.yaml" up -d \
        orderer.example.com \
        peer0.telephelybudapest.example.com \
        peer0.telephelygyor.example.com

    wait_for_port 127.0.0.1 7053
    wait_for_port 127.0.0.1 7051
    wait_for_port 127.0.0.1 9051
    sleep 2

    echo "==> 4/7 Joining orderer and peers to '${CHANNEL_NAME}'"
    osnadmin channel join \
        --channelID "${CHANNEL_NAME}" \
        --config-block "${SCRIPT_DIR}/channel-artifacts/${CHANNEL_NAME}.block" \
        -o localhost:7053 \
        --ca-file "${ORDERER_CA}" \
        --client-cert "${ORDERER_ADMIN_TLS_CERT}" \
        --client-key "${ORDERER_ADMIN_TLS_KEY}"

    sleep 2
    set_org_env budapest
    peer channel join -b "${SCRIPT_DIR}/channel-artifacts/${CHANNEL_NAME}.block"

    set_org_env gyor
    peer channel join -b "${SCRIPT_DIR}/channel-artifacts/${CHANNEL_NAME}.block"

    echo "==> 5/7 Building, packaging (CCAAS), and starting Go chaincode '${CC_NAME}'"
    build_chaincode_image
    package_ccaas

    set_org_env budapest
    peer lifecycle chaincode install "${SCRIPT_DIR}/${CC_NAME}.tar.gz"
    local pkg_id
    pkg_id="$(peer lifecycle chaincode calculatepackageid "${SCRIPT_DIR}/${CC_NAME}.tar.gz")"
    echo "    Package ID: ${pkg_id}"

    set_org_env gyor
    peer lifecycle chaincode install "${SCRIPT_DIR}/${CC_NAME}.tar.gz"

    CHAINCODE_ID="${pkg_id}" docker compose -f "${SCRIPT_DIR}/docker-compose.yaml" up -d \
        cc.telephelybudapest \
        cc.telephelygyor

    echo "==> 6/7 Approving (both orgs) and committing '${CC_NAME}' on '${CHANNEL_NAME}'"
    set_org_env budapest
    peer lifecycle chaincode approveformyorg \
        -o localhost:7050 \
        --ordererTLSHostnameOverride orderer.example.com \
        --tls --cafile "${ORDERER_CA}" \
        --channelID "${CHANNEL_NAME}" \
        --name "${CC_NAME}" \
        --version "${CC_VERSION}" \
        --package-id "${pkg_id}" \
        --sequence "${CC_SEQUENCE}"

    set_org_env gyor
    peer lifecycle chaincode approveformyorg \
        -o localhost:7050 \
        --ordererTLSHostnameOverride orderer.example.com \
        --tls --cafile "${ORDERER_CA}" \
        --channelID "${CHANNEL_NAME}" \
        --name "${CC_NAME}" \
        --version "${CC_VERSION}" \
        --package-id "${pkg_id}" \
        --sequence "${CC_SEQUENCE}"

    peer lifecycle chaincode checkcommitreadiness \
        --channelID "${CHANNEL_NAME}" \
        --name "${CC_NAME}" \
        --version "${CC_VERSION}" \
        --sequence "${CC_SEQUENCE}" \
        --output json

    peer lifecycle chaincode commit \
        -o localhost:7050 \
        --ordererTLSHostnameOverride orderer.example.com \
        --tls --cafile "${ORDERER_CA}" \
        --channelID "${CHANNEL_NAME}" \
        --name "${CC_NAME}" \
        --version "${CC_VERSION}" \
        --sequence "${CC_SEQUENCE}" \
        --peerAddresses localhost:7051 --tlsRootCertFiles "${BP_TLS_CA}" \
        --peerAddresses localhost:9051 --tlsRootCertFiles "${GYOR_TLS_CA}"

    echo "==> 7/7 Building and starting org backend containers (ports 8081 & 8082)"
    build_app_image
    docker compose -f "${SCRIPT_DIR}/docker-compose.yaml" up -d \
        app.telephelybudapest \
        app.telephelygyor

    wait_for_http http://127.0.0.1:8081/health
    wait_for_http http://127.0.0.1:8082/health

    echo "==> System is UP!"
    echo "    TelephelyBudapest API: http://localhost:8081"
    echo "    TelephelyGyor API:     http://localhost:8082"
}

network_status() {
    docker ps --format 'table {{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}'
}

case "${1:-}" in
    up)
        network_up
        ;;
    down)
        network_down
        ;;
    rebuild-app)
        build_app_image
        docker compose -f "${SCRIPT_DIR}/docker-compose.yaml" up -d --force-recreate \
            app.telephelybudapest \
            app.telephelygyor
        wait_for_http http://127.0.0.1:8081/health
        wait_for_http http://127.0.0.1:8082/health
        ;;
    status)
        network_status
        ;;
    *)
        echo "Usage: $0 {up|down|rebuild-app|status}"
        exit 1
        ;;
esac

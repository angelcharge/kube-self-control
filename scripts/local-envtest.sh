#!/bin/bash

# Configuration
K8S_BIN_DIR="./bin/k8s/1.35.0-darwin-arm64"
DATA_DIR="/tmp/etcd-data"
KUBECONFIG_PATH="/tmp/admin.kubeconfig"
PID_FILE="/tmp/local-envtest.pids"
LOG_ETCD="/tmp/etcd.log"
LOG_API="/tmp/kube-apiserver.log"

if [[ ! -d "$K8S_BIN_DIR" ]]; then
    echo "❌ Error: k8s binaries not found in $K8S_BIN_DIR."
    echo "💡 Run 'make test' at least once to download them via envtest."
    exit 1
fi

start() {
    if [[ -f "$PID_FILE" ]]; then
        echo "⚠️  It seems local envtest is already running (PID file exists). Run 'stop' first."
        exit 1
    fi

    echo "🚀 Starting etcd..."
    mkdir -p "$DATA_DIR"
    "$K8S_BIN_DIR/etcd" --data-dir="$DATA_DIR" > "$LOG_ETCD" 2>&1 &
    ETCD_PID=$!

    echo "🚀 Starting kube-apiserver..."
    TOKEN_FILE="/tmp/k8s-token.csv"
    CERT_DIR="/tmp/k8s-certs"
    mkdir -p "$CERT_DIR"
    echo "admin,admin,1,\"system:masters\"" > "$TOKEN_FILE"
    
    # Generate Service Account Key
    if [ ! -f "$CERT_DIR/sa.pub" ]; then
        openssl genrsa -out "$CERT_DIR/sa.key" 2048
        openssl rsa -in "$CERT_DIR/sa.key" -pubout -out "$CERT_DIR/sa.pub"
    fi
    
    "$K8S_BIN_DIR/kube-apiserver" \
      --etcd-servers=http://127.0.0.1:2379 \
      --secure-port=6443 \
      --authorization-mode=Node,RBAC \
      --service-cluster-ip-range=10.0.0.0/24 \
      --allow-privileged=true \
      --cert-dir="$CERT_DIR" \
      --service-account-key-file="$CERT_DIR/sa.pub" \
      --service-account-signing-key-file="$CERT_DIR/sa.key" \
      --service-account-issuer="https://kubernetes.default.svc.cluster.local" \
      --token-auth-file="$TOKEN_FILE" \
      --client-ca-file="" \
      --requestheader-allowed-names="" > "$LOG_API" 2>&1 &
    API_PID=$!

    # Save PIDs
    echo "$ETCD_PID" > "$PID_FILE"
    echo "$API_PID" >> "$PID_FILE"

    echo "⏳ Waiting 3 seconds for API server to become ready..."
    sleep 3

    echo "⚙️  Configuring local kubectl context..."
    export KUBECONFIG="$KUBECONFIG_PATH"
    "$K8S_BIN_DIR/kubectl" config set-cluster localctl --server=https://127.0.0.1:6443 --insecure-skip-tls-verify=true
    "$K8S_BIN_DIR/kubectl" config set-credentials admin --token=admin
    "$K8S_BIN_DIR/kubectl" config set-context localctl --cluster=localctl --namespace=default --user=admin
    "$K8S_BIN_DIR/kubectl" config use-context localctl

    echo ""
    echo "========================================================"
    echo "✅ Local Kubernetes Control Plane is running!"
    echo "========================================================"
    echo "To use kubectl in your current terminal, run:"
    echo ""
    echo "    export KUBECONFIG=$KUBECONFIG_PATH"
    echo "    alias kubectl=\"$(pwd)/$K8S_BIN_DIR/kubectl\""
    echo ""
    echo "Test it by running:"
    echo "    kubectl get namespaces"
    echo "========================================================"
}

stop() {
    if [[ -f "$PID_FILE" ]]; then
        echo "🛑 Stopping components via PIDs..."
        while read -r pid; do
          kill "$pid" 2>/dev/null || true
        done < "$PID_FILE"
        rm -f "$PID_FILE"
    else
        echo "⚠️  No PID file found. Attempting pkill..."
        pkill -f "$K8S_BIN_DIR/kube-apiserver" || true
        pkill -f "$K8S_BIN_DIR/etcd" || true
    fi

    echo "🧹 Cleaning up data directories..."
    rm -rf "$DATA_DIR"
    rm -f "$KUBECONFIG_PATH"
    echo "✅ Stopped local Kubernetes Control Plane."
}

status() {
    if [[ -f "$PID_FILE" ]]; then
        echo "✅ Local Control Plane is currently RUNNING."
        echo "Kubeconfig path: $KUBECONFIG_PATH"
    else
        echo "❌ Local Control Plane is STOPPED."
    fi
}

case "$1" in
    start)
        start
        ;;
    stop)
        stop
        ;;
    status)
        status
        ;;
    *)
        echo "Usage: $0 {start|stop|status}"
        exit 1
esac

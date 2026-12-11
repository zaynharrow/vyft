#!/usr/bin/env bash
# Local kind cluster for Vyft development, e2e tests and CI.
#
#   hack/cluster.sh up                  cluster + Gateway API CRDs, no install
#   hack/cluster.sh deploy [--ui] [-- <helm args>]
#                                       build images, install the chart
#   hack/cluster.sh ensure              up, then deploy only if Vyft is missing
#   hack/cluster.sh down                delete the cluster and its kubeconfig
#   hack/cluster.sh reset               down, then deploy
set -euo pipefail

HACK="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${HACK}/.." && pwd)"
source "${HACK}/kind.env"

CLUSTER="${CLUSTER:-vyft}"
KUBECONFIG_PATH="${KUBECONFIG_PATH:-${ROOT}/.kube/config}"
OPERATOR_IMAGE="${OPERATOR_IMAGE:-vyft-operator:dev}"
UI_IMAGE="${UI_IMAGE:-vyft-ui:dev}"
export KUBECONFIG="${KUBECONFIG_PATH}"

kind() {
  if type -P kind >/dev/null; then
    command kind "$@"
  else
    (cd "${ROOT}/apps/operator" && go run "sigs.k8s.io/kind@${KIND_VERSION}" "$@")
  fi
}

load_image() {
  docker build -t "$1" "${@:2}"
  kind load docker-image "$1" --name "${CLUSTER}"
}

up() {
  if ! kind get clusters 2>/dev/null | grep -qx "${CLUSTER}"; then
    kind create cluster --name "${CLUSTER}" --image "${KIND_NODE_IMAGE}" --wait 120s
  elif ! docker inspect -f '{{.State.Running}}' "${CLUSTER}-control-plane" 2>/dev/null | grep -q true; then
    docker start "${CLUSTER}-control-plane" >/dev/null
  fi

  mkdir -p "$(dirname "${KUBECONFIG_PATH}")"
  kind get kubeconfig --name "${CLUSTER}" > "${KUBECONFIG_PATH}"
  chmod 600 "${KUBECONFIG_PATH}"
  kubectl wait --for=condition=Ready node --all --timeout=120s >/dev/null

  local gateway_dir
  gateway_dir="$(cd "${ROOT}/apps/operator" && go mod download sigs.k8s.io/gateway-api && go list -m -f '{{.Dir}}' sigs.k8s.io/gateway-api)"
  kubectl apply --server-side -f "${gateway_dir}/config/crd/standard" >/dev/null

  echo "kind cluster '${CLUSTER}' is up. KUBECONFIG=${KUBECONFIG_PATH}"
}

deploy() {
  local ui=false
  while [ $# -gt 0 ]; do
    case "$1" in
      --ui) ui=true; shift ;;
      --) shift; break ;;
      *) echo "unknown deploy flag: $1" >&2; exit 2 ;;
    esac
  done

  up
  load_image "${OPERATOR_IMAGE}" "${ROOT}/apps/operator"
  local ui_args=(--set ui.enabled=false)
  if [ "${ui}" = true ]; then
    load_image "${UI_IMAGE}" -f "${ROOT}/apps/backend/Dockerfile" "${ROOT}"
    ui_args=(
      --set ui.enabled=true
      --set ui.image.repository="${UI_IMAGE%:*}"
      --set ui.image.tag="${UI_IMAGE##*:}"
      --set ui.image.pullPolicy=Never
    )
  fi

  # Helm installs CRDs only on first install; apply them so reruns upgrade them.
  kubectl apply --server-side -f "${ROOT}/apps/operator/chart/crds" >/dev/null
  helm upgrade --install vyft "${ROOT}/apps/operator/chart" \
    --namespace vyft --create-namespace \
    --set image.repository="${OPERATOR_IMAGE%:*}" \
    --set image.tag="${OPERATOR_IMAGE##*:}" \
    --set image.pullPolicy=Never \
    "${ui_args[@]}" "$@" \
    --wait --timeout 3m
  kubectl -n vyft rollout restart deployment -l app.kubernetes.io/instance=vyft >/dev/null
  kubectl -n vyft rollout status deployment/vyft --timeout=120s
  if [ "${ui}" = true ]; then
    kubectl -n vyft rollout status deployment/vyft-ui --timeout=120s
    echo "UI: kubectl -n vyft port-forward svc/vyft-ui 8080:8080, then http://localhost:8080 (admin / admin)"
  fi
}

ensure() {
  up
  if helm status vyft --namespace vyft >/dev/null 2>&1; then
    echo "Vyft is already installed; run 'pnpm cluster:deploy' to rebuild it."
  else
    deploy
  fi
}

down() {
  kind delete cluster --name "${CLUSTER}"
  rm -f "${KUBECONFIG_PATH}"
}

cmd="${1:-}"
[ $# -gt 0 ] && shift
case "${cmd}" in
  up | deploy | ensure | down) "${cmd}" "$@" ;;
  reset) down && deploy "$@" ;;
  *) sed -n '2,9p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//' >&2; exit 2 ;;
esac

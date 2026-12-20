#!/usr/bin/env bash
# Run only in a fresh Killercoda playground, on its control plane.
set -euo pipefail
mkdir -p evidence
exec > >(tee -a evidence/install.log) 2>&1
kubectl get nodes -o wide
node=$(kubectl get node "$(hostname)" -o jsonpath='{.metadata.labels.kubernetes\.io/hostname}')
test -n "$node"
for bin in ctr docker helm curl; do command -v "$bin"; done
if ! kubectl get deployment metrics-server -n kube-system >/dev/null 2>&1; then
  sed '/- --metric-resolution=/a\        - --kubelet-insecure-tls' metrics-server.yaml | kubectl apply -f -
fi
helm upgrade --install edge ingress-nginx --repo https://kubernetes.github.io/ingress-nginx --set controller.service.type=ClusterIP --set controller.admissionWebhooks.enabled=false
helm upgrade --install mon prometheus --repo https://prometheus-community.github.io/helm-charts --version 31.3.1 -f prom.yaml -f monitor-lite.yaml --set alertmanager.configmapReload.enabled=false --set server.service.type=ClusterIP --set server.service.nodePort=null
kubectl create configmap pulse-views --from-file=Traffic.json --from-file=Quality.json --dry-run=client -o yaml | kubectl apply -f -
helm upgrade --install ui grafana --repo https://grafana.github.io/helm-charts --version 10.5.15 -f grafana.yaml -f grafana-lite.yaml
helm upgrade --install redis oci://registry-1.docker.io/bitnamicharts/redis -f bitnami.yaml --wait --timeout 150s --atomic || kubectl apply -f redis.yaml
docker run --rm -v "$PWD:/src" -w /src -e CGO_ENABLED=0 -e GOMAXPROCS=2 golang:1.26-alpine sh -ec 'go test -v ./... && go build -o pulse-api . && go build -o load/driver ./load'
docker build -t pulse:v2 .
docker build -t pulse-driver:v2 load
docker images pulse
for image in pulse:v2 pulse-driver:v2; do
  docker save "$image" | ctr -n k8s.io images import --platform linux/amd64 -
done
sed "/^    spec:$/a\      nodeSelector: {kubernetes.io/hostname: $node}" app.yaml | kubectl apply -f -
kubectl rollout status deployment/pulse --timeout=180s
kubectl rollout status deployment/edge-ingress-nginx-controller --timeout=180s
kubectl get pods,ingress,hpa
kubectl top pods || true
ip=$(kubectl get svc edge-ingress-nginx-controller -o jsonpath='{.spec.clusterIP}')
curl --retry 10 --retry-delay 2 --retry-all-errors -fsS -H 'Content-Type: application/json' -d '{"timestamp":1750000000,"cpu":50,"rps":501}' "http://$ip/analyze"
curl -fsS "http://$ip/metrics" | grep '^pulse_'

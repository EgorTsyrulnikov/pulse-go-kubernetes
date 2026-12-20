#!/usr/bin/env bash
set -euo pipefail
mkdir -p evidence
sed -i 's/\r$//' load.yaml
kubectl rollout status deployment/ui-grafana --timeout=180s
kubectl rollout status deployment/mon-prometheus-server --timeout=180s
node=$(kubectl get node "$(hostname)" -o jsonpath='{.metadata.labels.kubernetes\.io/hostname}')
prom=$(kubectl get svc mon-prometheus-server -o jsonpath='{.spec.clusterIP}')
alert=$(kubectl get svc mon-alertmanager -o jsonpath='{.spec.clusterIP}')
ui=$(kubectl get svc ui-grafana -o jsonpath='{.spec.clusterIP}')
curl -fsS "http://$ui/api/health" | tee evidence/grafana.json
curl -fsS "http://$ui/api/search" | tee evidence/views.json
kubectl top pods | tee evidence/before.txt
kubectl get hpa | tee -a evidence/before.txt
svc=$(kubectl get svc pulse -o jsonpath='{.spec.clusterIP}')
probe() {
  while true; do
    date +%s | tr '\n' ' '
    curl -s --max-time 1 -o /dev/null -w '%{http_code}\n' "http://$svc/health" || true
    sleep 1
  done
}
for test in sustained peak; do
  name="load-$test"
  args='"500","300"'
  if [ "$test" = peak ]; then args='"1500","30"'; fi
  sed -e "s/load-pulse/$name/g" -e "s/\"500\",\"300\"/$args/" -e 's|http://pulse/analyze|http://edge-ingress-nginx-controller/analyze|' -e "/^    spec:$/a\      nodeSelector: {kubernetes.io/hostname: $node}" load.yaml | kubectl create -f -
  probe > "evidence/$test-health.txt" &
  pid=$!
  trap 'kill "$pid" 2>/dev/null || true' EXIT
  for n in $(seq 1 36); do
    { date -u; kubectl get hpa,deploy,pods; kubectl top pods || true; } | tee -a "evidence/$test.log"
    if [ "$n" = 9 ]; then
      curl -fsS "http://$prom/api/v1/alerts" > evidence/prom-alerts.json
      curl -fsS "http://$alert:9093/api/v2/alerts" > evidence/alerts.json
      curl -fsS "http://$prom/api/v1/targets" > evidence/targets.json
    fi
    if [ "$(kubectl get job "$name" -o jsonpath='{.status.succeeded}')" = 1 ]; then break; fi
    sleep 12
  done
  kill "$pid" 2>/dev/null || true
  trap - EXIT
  awk '$2==200{ok++}END{if(NR) print "health checks",NR,"success %",100*ok/NR}' "evidence/$test-health.txt" | tee "evidence/$test-health-summary.txt"
  kubectl logs "job/$name" | tee "evidence/$test.txt"
  kubectl describe hpa pulse | tee "evidence/$test-hpa.txt"
  kubectl wait --for=condition=complete "job/$name" --timeout=20s
done

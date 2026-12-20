$ErrorActionPreference="Stop"
$endpoint="http://pulse-v2:8080"
function Run-Driver([string]$name,[string]$url,[int]$rate,[int]$seconds,[string]$verb) {
  docker run --rm --network pulse-net pulse-driver:v2 $rate $seconds $url $verb | Tee-Object "logs/$name.txt"
  if($LASTEXITCODE){throw "driver failed"}
}
Run-Driver peak2 "$endpoint/analyze" 1500 30 POST
curl.exe -fsS http://127.0.0.1:18082/metrics > logs/metrics2.txt
foreach($i in 1,2){
  foreach($src in $(if($i -eq 1){'redis','local'}else{'local','redis'})){
    curl.exe -fsS -X POST -d '{"timestamp":1750000000,"cpu":50,"rps":501}' http://127.0.0.1:18082/analyze
    Start-Sleep 1
    Run-Driver "read-$src-$i" "$endpoint/latest?source=$src" 700 15 GET
  }
}
curl.exe -fsS http://127.0.0.1:18082/metrics > logs/after.txt
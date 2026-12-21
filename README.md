# Pulse. Анализ телеметрии на Go

Цырульников Егор

[Отчёт](Report.pdf) · [Презентация PowerPoint](Slides.pptx) · [Презентация PDF](Slides.pdf)

В evidence лежат журналы и снимки реального стенда Killercoda. В logs находятся исходные данные локального сравнения кэша и профилирования.

## Повторение в Killercoda
Открыть https://killercoda.com/playgrounds/scenario/kubernetes и загрузить через Editor архив Killercoda-src.tar.gz в /root. В новой лаборатории на controlplane выполнить

~~~bash
mkdir -p ~/pulse
cd ~/pulse
tar xzf ~/Killercoda-src.tar.gz
bash lab.sh
kubectl top pods
kubectl get hpa
bash measure.sh
~~~

Дождаться числовых значений CPU перед запуском измерений. Для Grafana использовать kubectl port-forward svc/ui-grafana 3000:80. В изолированной лаборатории для Traffic / Ports требуется --address 0.0.0.0. Ссылку лаборатории никому не передавать. Образы собираются только на controlplane. Для другого узла нужен отдельный импорт. Сценарий рассчитан на свежий кластер, установленные Docker, Helm, containerd и kubectl. Изменения после опыта включают ожидание готовности, исправленные имена ресурсов и нормализацию переносов строк. Полный сценарий с этими правками повторно не запускался.

## Локальная проверка
Go 1.26.4, Linux amd64, Docker. Для проверки алгоритмов выполнить go test -v ./... и go vet ./...

~~~bash
CGO_ENABLED=0 go build -o pulse-api .
CGO_ENABLED=0 go build -o load/driver ./load
docker build -t pulse:v2 .
docker build -t pulse-driver:v2 load
docker network create pulse-net
docker run -d --name pulse-redis --network pulse-net redis:7-alpine --maxmemory 64mb --maxmemory-policy allkeys-lru
docker run -d --name pulse-v2 --network pulse-net -p 127.0.0.1:18082:8080 -e REDIS=pulse-redis:6379 pulse:v2
docker run --rm --network pulse-net pulse-driver:v2 500 300 http://pulse-v2:8080/analyze
~~~

Для сравнения чтения запустить compare.ps1 в PowerShell 7. Манифесты предназначены для учебного окружения. Redis без аутентификации, Grafana с анонимным просмотром. Задержка измерена до чтения ответа. Коды 200 не подтверждают запись Redis. Статистика окна независима в каждой реплике.

package main

import (
	"encoding/json"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"log"
	"math"
	"net/http"
	_ "net/http/pprof"
	"os"
	"time"
)

const size = 50

type Event struct {
	Timestamp int64   `json:"timestamp"`
	CPU       float64 `json:"cpu"`
	RPS       float64 `json:"rps"`
}
type Result struct {
	Event
	Forecast float64
	MeanCPU  float64
	Sigma    float64
	Anomaly  bool
	Ready    bool
}
type Window struct {
	items       [size]Event
	next, count int
}

func (w *Window) Add(e Event) Result {
	r := Result{Event: e, Ready: w.count == size}
	if w.count > 0 {
		for _, x := range w.items[:w.count] {
			r.Forecast += x.RPS
			r.MeanCPU += x.CPU
		}
		r.Forecast /= float64(w.count)
		r.MeanCPU /= float64(w.count)
		for _, x := range w.items[:w.count] {
			d := x.RPS - r.Forecast
			r.Sigma += d * d
		}
		r.Sigma = math.Sqrt(r.Sigma / float64(w.count))
		r.Anomaly = r.Ready && math.Abs(e.RPS-r.Forecast) > 2*r.Sigma
	}
	w.items[w.next] = e
	w.next = (w.next + 1) % size
	if w.count < size {
		w.count++
	}
	return r
}

type Job struct {
	event Event
	reply chan Result
}

var jobs = make(chan Job, 1024)
var total = promauto.NewCounter(prometheus.CounterOpts{Name: "pulse_events_total", Help: "Processed samples"})
var spikes = promauto.NewCounter(prometheus.CounterOpts{Name: "pulse_anomalies_total", Help: "RPS outliers"})
var duration = promauto.NewHistogram(prometheus.HistogramOpts{Name: "pulse_seconds", Help: "POST latency", Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, 1}})
var cache *redis.Client

func worker() {
	var window Window
	for job := range jobs {
		r := window.Add(job.event)
		total.Inc()
		if r.Anomaly {
			spikes.Inc()
		}
		job.reply <- r
	}
}
func analyze(w http.ResponseWriter, q *http.Request) {
	start := time.Now()
	defer func() { duration.Observe(time.Since(start).Seconds()) }()
	var e Event
	d := json.NewDecoder(http.MaxBytesReader(w, q.Body, 2048))
	d.DisallowUnknownFields()
	if d.Decode(&e) != nil || e.Timestamp <= 0 || e.CPU < 0 || e.CPU > 100 || e.RPS < 0 || e.RPS > 1e12 {
		http.Error(w, "invalid sample", 400)
		return
	}
	j := Job{e, make(chan Result, 1)}
	select {
	case jobs <- j:
	default:
		http.Error(w, "busy", 503)
		return
	}
	r := <-j.reply
	data, _ := json.Marshal(r)
	if cache != nil {
		save(data)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}
func latest(w http.ResponseWriter, q *http.Request) {
	if cache == nil {
		http.Error(w, "disabled", 503)
		return
	}
	if s := recent.Load(); s != nil && time.Since(s.created) < 50*time.Millisecond && q.URL.Query().Get("source") != "redis" {
		hits.Inc()
		w.Header().Set("Content-Type", "application/json")
		w.Write(s.data)
		return
	}
	data, err := cache.Get(q.Context(), "pulse:last").Bytes()
	if err == redis.Nil {
		http.NotFound(w, q)
		return
	}
	if err != nil {
		http.Error(w, "redis", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if q.URL.Query().Get("source") != "redis" {
		old := recent.Load()
		if old == nil || time.Since(old.created) >= 50*time.Millisecond {
			recent.CompareAndSwap(old, &snapshot{data, time.Now()})
		}
	}
	w.Write(data)
}
func main() {
	if addr := os.Getenv("REDIS"); addr != "" {
		cache = redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1})
		go flush()
	}
	go worker()
	go func() { log.Print(http.ListenAndServe("127.0.0.1:6060", nil)) }()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /analyze", analyze)
	mux.HandleFunc("GET /latest", latest)
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, q *http.Request) { w.Write([]byte("ok")) })
	srv := http.Server{Addr: ":8080", Handler: mux, ReadTimeout: 3 * time.Second, WriteTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

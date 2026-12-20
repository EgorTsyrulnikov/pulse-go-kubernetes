package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"
)

func main() {
	rate, _ := strconv.Atoi(os.Args[1])
	seconds, _ := strconv.Atoi(os.Args[2])
	url := os.Args[3]
	n := rate * seconds
	jobs := make(chan int, rate)
	var mu sync.Mutex
	var wg sync.WaitGroup
	var lat []float64
	miss := 0
	client := http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 32}, Timeout: 2 * time.Second}
	start := time.Now()
	for k := 0; k < 32; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				v := 500 + i%11
				if i%100 == 0 {
					v = 900
				}
				body := fmt.Sprintf(`{"timestamp":%d,"cpu":50,"rps":%d}`, time.Now().Unix(), v)
				t := time.Now()
				var res *http.Response
				var err error
				if len(os.Args) > 4 && os.Args[4] == "GET" {
					res, err = client.Get(url)
				} else {
					res, err = client.Post(url, "application/json", bytes.NewBufferString(body))
				}
				if err != nil {
					continue
				}
				_, err = io.Copy(io.Discard, res.Body)
				res.Body.Close()
				if err != nil || res.StatusCode != 200 {
					continue
				}
				mu.Lock()
				if res.Header.Get("X-Cache") != "" {
					miss++
				}
				lat = append(lat, time.Since(t).Seconds()*1000)
				mu.Unlock()
			}
		}()
	}
	for i := 0; i < n; i++ {
		time.Sleep(time.Until(start.Add(time.Duration(i) * time.Second / time.Duration(rate))))
		jobs <- i
		if (i+1)%(rate*60) == 0 {
			mu.Lock()
			fmt.Printf("minute=%d success=%d cache_headers=%d\n", (i+1)/(rate*60), len(lat), miss)
			mu.Unlock()
		}
	}
	close(jobs)
	wg.Wait()
	elapsed := time.Since(start).Seconds()
	sort.Float64s(lat)
	var sum float64
	for _, x := range lat {
		sum += x
	}
	if len(lat) > 0 {
		fmt.Printf("mean_ms=%.4f\n", sum/float64(len(lat)))
	}
	m := len(lat)
	fmt.Printf("target=%d seconds=%.3f sent=%d ok=%d cache_headers=%d\n", rate, elapsed, n, m, miss)
	if m > 0 {
		fmt.Printf("RPS=%.2f success=%.3f%% p50=%.3f p95=%.3f p99=%.3f ms\n", float64(m)/elapsed, 100*float64(m)/float64(n), lat[m/2], lat[m*95/100], lat[m*99/100])
	}
}

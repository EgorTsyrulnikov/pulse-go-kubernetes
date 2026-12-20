package main

import (
	"math"
	"math/rand"
	"testing"
)

func TestWindow(t *testing.T) {
	var w Window
	for i := 0; i < 50; i++ {
		if w.Add(Event{RPS: 500}).Ready {
			t.Fatal("warmup")
		}
	}
	r := w.Add(Event{RPS: 501})
	if !r.Anomaly || r.Forecast != 500 {
		t.Fatal(r)
	}
	t.Log(r)
}
func TestStream(t *testing.T) {
	var w Window
	g := rand.New(rand.NewSource(42))
	var tp, fp, good, normal, positive int
	for i := 0; i < 10050; i++ {
		v := 500 + g.NormFloat64()*15
		out := i >= 50 && i%150 == 0
		if out {
			v += 200
		}
		r := w.Add(Event{RPS: v})
		if !r.Ready {
			continue
		}
		if out {
			positive++
			if r.Anomaly {
				tp++
			}
			continue
		}
		normal++
		if r.Anomaly {
			fp++
		}
		if math.Abs(v-r.Forecast) <= 0.05*v {
			good++
		}
	}
	acc := 100 * float64(good) / float64(normal)
	fpr := 100 * float64(fp) / float64(normal)
	t.Logf("normal=%d hits=%d accuracy=%.2f%% FP=%d FPR=%.2f%% TP=%d/%d", normal, good, acc, fp, fpr, tp, positive)
	if acc <= 70 || fpr >= 10 || tp < positive*9/10 {
		t.Fail()
	}
}

// Load generator for the batch inference pipeline.
//
// Modes:
//
//	ingest : closed-loop, C concurrent clients POST /inference as fast as possible (worker should be stopped).
//	         Measures load-balancer accept throughput + latency.
//	e2e    : open-loop, POST /inference at a fixed rate for D seconds, then track every request to completion
//	         by polling Redis (pipelined HGET status every 5ms). Measures end-to-end latency + throughput.
//	drain  : push N requests straight into Redis (like the producer), time until all are completed.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"crypto/sha256"
	"encoding/hex"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func loadInputs(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	var xs []struct {
		Input string `json:"input"`
	}
	if err := json.Unmarshal(b, &xs); err != nil {
		panic(err)
	}
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = x.Input
	}
	return out
}

func pct(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	i := int(float64(len(xs)) * p)
	if i >= len(xs) {
		i = len(xs) - 1
	}
	return xs[i]
}

func summary(name string, xs []float64) {
	sort.Float64s(xs)
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	fmt.Printf("%s: n=%d mean=%.1fms p50=%.1fms p95=%.1fms p99=%.1fms max=%.1fms\n", name, len(xs),
		sum/float64(max(1, len(xs))), pct(xs, .50), pct(xs, .95), pct(xs, .99), pct(xs, 1))
}

type sent struct {
	id     string
	t      time.Time
	cached bool
	done   time.Time
	status string
}

func main() {
	mode := flag.String("mode", "e2e", "ingest|e2e|drain")
	data := flag.String("data", "", "inputs json")
	unique := flag.Bool("unique", true, "append a number to every input so the cache never hits")
	rate := flag.Int("rate", 100, "e2e: requests/sec")
	dur := flag.Duration("dur", 30*time.Second, "e2e: send duration")
	conc := flag.Int("c", 50, "ingest: concurrency")
	n := flag.Int("n", 20000, "ingest/drain: total requests")
	timeout := flag.Duration("timeout", 120*time.Second, "e2e/drain: wait for completion")
	flag.Parse()

	inputs := loadInputs(*data)
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379", PoolSize: 64})
	tr := &http.Transport{MaxIdleConns: 1000, MaxIdleConnsPerHost: 1000}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	var seq int64
	mkInput := func() string {
		i := atomic.AddInt64(&seq, 1)
		s := inputs[int(i)%len(inputs)]
		if *unique {
			s = fmt.Sprintf("%s %d", s, i) // short, so inputs stay close to their natural length
		}
		return s
	}
	post := func(in string) (map[string]any, error) {
		body, _ := json.Marshal(map[string]string{"input": in})
		resp, err := client.Post("http://localhost:8080/inference", "application/json", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("status %d: %s", resp.StatusCode, b)
		}
		var m map[string]any
		return m, json.Unmarshal(b, &m)
	}

	switch *mode {
	case "ingest":
		var errs int64
		lat := make([][]float64, *conc)
		var next int64
		var wg sync.WaitGroup
		t0 := time.Now()
		for w := 0; w < *conc; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for atomic.AddInt64(&next, 1) <= int64(*n) {
					s := time.Now()
					if _, err := post(mkInput()); err != nil {
						atomic.AddInt64(&errs, 1)
						continue
					}
					lat[w] = append(lat[w], float64(time.Since(s).Microseconds())/1000)
				}
			}(w)
		}
		wg.Wait()
		el := time.Since(t0)
		all := []float64{}
		for _, l := range lat {
			all = append(all, l...)
		}
		fmt.Printf("ingest: %d requests, c=%d, %.2fs, %.0f req/s, errors=%d\n", *n, *conc, el.Seconds(), float64(len(all))/el.Seconds(), errs)
		summary("accept latency", all)

	case "e2e":
		var mu sync.Mutex
		reqs := []*sent{}
		var errs int64
		var wg sync.WaitGroup
		total := int(float64(*rate) * dur.Seconds())
		interval := time.Second / time.Duration(*rate)
		sendingDone := make(chan struct{})
		pollDone := make(chan struct{})
		go func() {
			defer close(pollDone)
			var deadline time.Time
			for {
				finishedSending := false
				select {
				case <-sendingDone:
					finishedSending = true
					if deadline.IsZero() {
						deadline = time.Now().Add(*timeout)
					}
				default:
				}

				mu.Lock()
				pending := []*sent{}
				for _, r := range reqs {
					if r.status == "" {
						pending = append(pending, r)
					}
				}
				mu.Unlock()
				if finishedSending && (len(pending) == 0 || time.Now().After(deadline)) {
					break
				}
				for i := 0; i < len(pending); i += 500 {
					chunk := pending[i:min(i+500, len(pending))]
					pipe := rdb.Pipeline()
					cmds := make([]*redis.StringCmd, len(chunk))
					for j, r := range chunk {
						cmds[j] = pipe.HGet(ctx, "request:"+r.id, "status")
					}
					pipe.Exec(ctx)
					now := time.Now()
					for j, r := range chunk {
						st, _ := cmds[j].Result()
						if st == "completed" || st == "failed" {
							r.status, r.done = st, now
						}
					}
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()
		t0 := time.Now()
		for i := 0; i < total; i++ {
			target := t0.Add(time.Duration(i) * interval)
			if d := time.Until(target); d > 0 {
				time.Sleep(d)
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				s := time.Now()
				m, err := post(mkInput())
				if err != nil {
					atomic.AddInt64(&errs, 1)
					return
				}
				r := &sent{t: s}
				if c, ok := m["cached"].(bool); ok && c {
					r.cached = true
					r.done = time.Now()
					r.status = "completed"
				} else {
					r.id = m["request_id"].(string)
				}
				mu.Lock()
				reqs = append(reqs, r)
				mu.Unlock()
			}()
		}
		sendEl := time.Since(t0)
		wg.Wait()
		close(sendingDone)
		<-pollDone
		var lastDone time.Time
		lat, latMiss, latHit := []float64{}, []float64{}, []float64{}
		completed, failed, unfinished, hits := 0, 0, 0, 0
		for _, r := range reqs {
			switch r.status {
			case "completed":
				completed++
				l := float64(r.done.Sub(r.t).Microseconds()) / 1000
				lat = append(lat, l)
				if r.cached {
					hits++
					latHit = append(latHit, l)
				} else {
					latMiss = append(latMiss, l)
				}
				if r.done.After(lastDone) {
					lastDone = r.done
				}
			case "failed":
				failed++
			default:
				unfinished++
			}
		}
		fmt.Printf("e2e: offered=%d req/s for %.1fs (%d sent, %d http errors), completed=%d failed=%d unfinished=%d cache_hits=%d (%.1f%%)\n",
			*rate, sendEl.Seconds(), len(reqs), errs, completed, failed, unfinished, hits, 100*float64(hits)/float64(max(1, len(reqs))))
		fmt.Printf("e2e: achieved throughput=%.1f req/s (completed / time from first send to last completion)\n",
			float64(completed)/lastDone.Sub(t0).Seconds())
		summary("end-to-end latency (all)", lat)
		if hits > 0 {
			summary("  cache hits", latHit)
			summary("  cache misses", latMiss)
		}

	case "drain":
		ids := make([]string, *n)
		pipe := rdb.Pipeline()
		for i := range ids {
			in := mkInput()
			h := sha256.Sum256([]byte(in))
			ids[i] = uuid.New().String()
			pipe.HSet(ctx, "request:"+ids[i], "status", "pending", "input", in, "cache_key", hex.EncodeToString(h[:]),
				"created_at", time.Now().Format(time.RFC3339), "retry_count", "0", "max_retries", "3")
		}
		if _, err := pipe.Exec(ctx); err != nil {
			panic(err)
		}
		// push all at once, then time the drain
		args := make([]any, len(ids))
		for i, id := range ids {
			args[i] = id
		}
		t0 := time.Now()
		if err := rdb.LPush(ctx, "request_queue", args...).Err(); err != nil {
			panic(err)
		}
		deadline := t0.Add(*timeout)
		var done, failed int
		for time.Now().Before(deadline) {
			done, failed = 0, 0
			pipe := rdb.Pipeline()
			cmds := make([]*redis.StringCmd, len(ids))
			for i, id := range ids {
				cmds[i] = pipe.HGet(ctx, "request:"+id, "status")
			}
			pipe.Exec(ctx)
			for _, c := range cmds {
				switch s, _ := c.Result(); s {
				case "completed":
					done++
				case "failed":
					failed++
				}
			}
			if done+failed == len(ids) {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		el := time.Since(t0)
		fmt.Printf("drain: %d requests, completed=%d failed=%d in %.2fs => %.1f req/s\n", *n, done, failed, el.Seconds(), float64(done)/el.Seconds())
	}
}

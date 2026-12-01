package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Eight seconds from whisper.cpp samples/jfk.wav (public JFK speech).
//
//go:embed benchmark.wav
var benchmarkAudio []byte

type threadContextKey struct{}
type performanceSample struct {
	Threads      int   `json:"threads"`
	Milliseconds int64 `json:"milliseconds"`
}
type performanceConfig struct {
	Fingerprint string              `json:"fingerprint"`
	Selected    int                 `json:"selected"`
	Samples     []performanceSample `json:"samples"`
	TestedAt    string              `json:"testedAt"`
}

var performanceMu sync.Mutex

func defaultTranscriptionThreads() int { return max(1, min(4, runtime.NumCPU()/2)) }
func transcriptionThreads(ctx context.Context) int {
	if n, ok := ctx.Value(threadContextKey{}).(int); ok {
		return max(1, min(n, runtime.NumCPU()))
	}
	return defaultTranscriptionThreads()
}
func performancePath() string {
	if disk == nil {
		return ""
	}
	return filepath.Join(filepath.Dir(disk.configPath), "transcription-performance.json")
}
func performanceFingerprint() string {
	engine, model, err := whisperPaths()
	if err != nil {
		return ""
	}
	a, ea := os.Stat(engine)
	b, eb := os.Stat(model)
	if ea != nil || eb != nil {
		return ""
	}
	return fmt.Sprintf("%s/%s/%d/%d/%d/%d/%d/v1", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), a.Size(), a.ModTime().UnixNano(), b.Size(), b.ModTime().UnixNano())
}
func loadPerformance() performanceConfig {
	var cfg performanceConfig
	raw, err := os.ReadFile(performancePath())
	if err != nil || json.Unmarshal(raw, &cfg) != nil || cfg.Fingerprint == "" || cfg.Fingerprint != performanceFingerprint() {
		return performanceConfig{}
	}
	cfg.Samples = fasterPerformanceSamples(cfg.Samples)
	return cfg
}

// Retain only measured improvements as resource use increases. A 3% margin
// excludes small differences likely to be measurement noise.
func fasterPerformanceSamples(samples []performanceSample) []performanceSample {
	values := append([]performanceSample(nil), samples...)
	sort.Slice(values, func(i, j int) bool { return values[i].Threads < values[j].Threads })
	result := []performanceSample{}
	for _, s := range values {
		if s.Threads < 1 || s.Threads > runtime.NumCPU() || s.Milliseconds < 1 {
			continue
		}
		if len(result) == 0 || (s.Threads > result[len(result)-1].Threads && s.Milliseconds*100 < result[len(result)-1].Milliseconds*97) {
			result = append(result, s)
		}
	}
	return result
}
func selectedPerformanceThreads(cfg performanceConfig) int {
	for _, s := range cfg.Samples {
		if s.Threads == cfg.Selected {
			return s.Threads
		}
	}
	return defaultTranscriptionThreads()
}
func selectedTranscriptionThreads() int {
	performanceMu.Lock()
	defer performanceMu.Unlock()
	return selectedPerformanceThreads(loadPerformance())
}
func persistPerformance(cfg performanceConfig) error {
	path := performancePath()
	if path == "" {
		return fmt.Errorf("本地配置目录未初始化")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".transcription-performance-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
func performanceResponse(cfg performanceConfig) map[string]any {
	return map[string]any{"logicalProcessors": runtime.NumCPU(), "threads": selectedPerformanceThreads(cfg), "samples": cfg.Samples, "testedAt": cfg.TestedAt, "calibrated": len(cfg.Samples) > 0, "defaultThreads": defaultTranscriptionThreads()}
}
func handlePerformanceStatus(w http.ResponseWriter, r *http.Request) {
	performanceMu.Lock()
	defer performanceMu.Unlock()
	writeJSON(w, http.StatusOK, performanceResponse(loadPerformance()))
}
func localPerformanceRequest(w http.ResponseWriter, r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		writeError(w, http.StatusForbidden, "只允许本地页面修改转写设置")
		return false
	}
	return true
}
func handlePerformanceSave(w http.ResponseWriter, r *http.Request) {
	if !localPerformanceRequest(w, r) {
		return
	}
	// Do not change configuration while a benchmark or transcription is running.
	if !transcriptionLock.TryLock() {
		writeError(w, http.StatusConflict, "请等待本地转写或测速完成")
		return
	}
	defer transcriptionLock.Unlock()
	var input struct {
		Threads int `json:"threads"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
		writeError(w, 400, "设置格式无效")
		return
	}
	performanceMu.Lock()
	defer performanceMu.Unlock()
	cfg := loadPerformance()
	valid := input.Threads == 0
	for _, s := range cfg.Samples {
		if input.Threads == s.Threads {
			valid = true
		}
	}
	if !valid {
		writeError(w, 400, "请先完成本机测速，再选择有效档位")
		return
	}
	cfg.Selected = input.Threads
	cfg.Fingerprint = performanceFingerprint()
	if err := persistPerformance(cfg); err != nil {
		writeError(w, 500, "设置写入失败，原配置保留")
		return
	}
	writeJSON(w, 200, performanceResponse(cfg))
}
func benchmarkCandidates(cpu int) []int {
	result := []int{}
	for _, n := range []int{1, 2, 4, cpu / 2, cpu} {
		n = max(1, min(n, min(cpu, 32)))
		found := false
		for _, v := range result {
			if v == n {
				found = true
			}
		}
		if !found {
			result = append(result, n)
		}
	}
	sort.Ints(result)
	return result
}
func handlePerformanceBenchmark(w http.ResponseWriter, r *http.Request) {
	if !localPerformanceRequest(w, r) {
		return
	}
	if !transcriptionLock.TryLock() {
		writeError(w, 409, "已有转写或测速正在进行")
		return
	}
	defer transcriptionLock.Unlock()
	engine, model, err := whisperPaths()
	if err != nil {
		writeError(w, 503, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	// Warm the model/filesystem once so the first candidate isn't penalized.
	warm, cancelWarm := context.WithTimeout(ctx, 90*time.Second)
	_, err = transcribeWAV(context.WithValue(warm, threadContextKey{}, defaultTranscriptionThreads()), engine, model, benchmarkAudio)
	cancelWarm()
	if err != nil {
		writeError(w, 422, err.Error())
		return
	}
	samples := []performanceSample{}
	for _, n := range benchmarkCandidates(runtime.NumCPU()) {
		var total int64
		good := true
		// Two passes reduce transient load noise; keep model and decoding unchanged.
		for pass := 0; pass < 2; pass++ {
			run, stop := context.WithTimeout(ctx, 90*time.Second)
			start := time.Now()
			_, err = transcribeWAV(context.WithValue(run, threadContextKey{}, n), engine, model, benchmarkAudio)
			stop()
			if ctx.Err() != nil {
				writeError(w, 422, "测速已取消或超时，原设置未改变")
				return
			}
			if err != nil {
				good = false
				break
			}
			total += max(1, time.Since(start).Milliseconds())
		}
		if good {
			samples = append(samples, performanceSample{n, max(1, total/2)})
		}
	}
	samples = fasterPerformanceSamples(samples)
	if len(samples) == 0 {
		writeError(w, 422, "测速未成功，原设置未改变")
		return
	}
	cfg := performanceConfig{Fingerprint: performanceFingerprint(), Samples: samples, Selected: samples[len(samples)-1].Threads, TestedAt: time.Now().UTC().Format(time.RFC3339)}
	performanceMu.Lock()
	defer performanceMu.Unlock()
	if ctx.Err() != nil {
		writeError(w, 422, "测速已取消，原设置未改变")
		return
	}
	if err = persistPerformance(cfg); err != nil {
		writeError(w, 500, "测速完成，但配置保存失败，原设置保留")
		return
	}
	writeJSON(w, 200, performanceResponse(cfg))
}
func transcribeWithFallback(ctx context.Context, engine, model string, data []byte, threads int) (string, int, bool, error) {
	return transcribeWithFallbackRunner(ctx, engine, model, data, threads, transcribeWAV)
}
func transcribeWithFallbackRunner(ctx context.Context, engine, model string, data []byte, threads int, run func(context.Context, string, string, []byte) (string, error)) (string, int, bool, error) {
	text, err := run(context.WithValue(ctx, threadContextKey{}, threads), engine, model, data)
	// Retry only engine exits. Never retry cancel, invalid WAV, missing files,
	// unsupported CPUs/runtimes, or an empty recognition result.
	if err == nil || ctx.Err() != nil || threads <= 1 || !strings.Contains(err.Error(), "[WHISPER_EXIT_") {
		return text, threads, false, err
	}
	lower := max(1, min(defaultTranscriptionThreads(), threads/2))
	text, err = run(context.WithValue(ctx, threadContextKey{}, lower), engine, model, data)
	return text, lower, true, err
}

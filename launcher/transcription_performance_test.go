package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestPerformanceMeasuredLevels(t *testing.T) {
	input := []performanceSample{{4, 140}, {1, 200}, {2, 150}, {2, 100}, {3, 149}, {0, 10}, {runtime.NumCPU() + 1, 1}, {1, -1}}
	got := fasterPerformanceSamples(input)
	for i, s := range got {
		if s.Threads < 1 || s.Threads > runtime.NumCPU() {
			t.Fatal(got)
		}
		if i > 0 && (s.Threads <= got[i-1].Threads || s.Milliseconds*100 >= got[i-1].Milliseconds*97) {
			t.Fatal(got)
		}
	}
	if len(got) == 0 || got[0].Threads != 1 {
		t.Fatal(got)
	}
	if runtime.NumCPU() >= 4 {
		got = fasterPerformanceSamples([]performanceSample{{1, 100}, {2, 98}, {4, 70}})
		if !reflect.DeepEqual(got, []performanceSample{{1, 100}, {4, 70}}) {
			t.Fatal(got)
		}
	}
	if err := validateTranscriptionWAV(benchmarkAudio); err != nil {
		t.Fatal(err)
	}
}
func TestPerformanceCandidates(t *testing.T) {
	for _, cpu := range []int{1, 2, 3, 4, 16, 64, 256} {
		got := benchmarkCandidates(cpu)
		for i, v := range got {
			if v < 1 || v > cpu || v > 32 || (i > 0 && v <= got[i-1]) {
				t.Fatal(cpu, got)
			}
		}
	}
}
func TestPerformanceFallback(t *testing.T) {
	for _, code := range []string{"[WHISPER_EXIT_C0000005]", "[WHISPER_CPU]", "[WHISPER_CANCELED]", "empty result"} {
		calls := []int{}
		run := func(ctx context.Context, _, _ string, _ []byte) (string, error) {
			calls = append(calls, transcriptionThreads(ctx))
			if len(calls) == 1 {
				return "", fmt.Errorf("%s", code)
			}
			return "preserved transcript", nil
		}
		text, n, retried, err := transcribeWithFallbackRunner(context.Background(), "engine", "model", testWAV(), max(2, runtime.NumCPU()), run)
		if strings.Contains(code, "EXIT_") {
			if err != nil || !retried || len(calls) != 2 || text != "preserved transcript" || n >= calls[0] {
				t.Fatal(text, n, retried, err, calls)
			}
		} else if err == nil || retried || len(calls) != 1 {
			t.Fatal(code, calls)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	_, _, retried, _ := transcribeWithFallbackRunner(ctx, "", "", testWAV(), 4, func(context.Context, string, string, []byte) (string, error) {
		calls++
		return "", fmt.Errorf("[WHISPER_EXIT_1]")
	})
	if retried || calls != 1 {
		t.Fatal("retried cancelled operation")
	}
}
func TestPerformancePersistenceAndAPIBounds(t *testing.T) {
	previous := disk
	disk = &diskStore{configPath: filepath.Join(t.TempDir(), "config.json")}
	defer func() { disk = previous }()
	cfg := performanceConfig{Fingerprint: "stale-device", Selected: 2, Samples: []performanceSample{{2, 100}}}
	if err := persistPerformance(cfg); err != nil {
		t.Fatal(err)
	}
	if err := persistPerformance(cfg); err != nil {
		t.Fatal("cannot replace saved settings", err)
	}
	if loadPerformance().Selected != 0 {
		t.Fatal("stale calibration accepted")
	}
	req := httptest.NewRequest("PUT", "http://127.0.0.1/api/transcription/performance", strings.NewReader(`{"threads":999999}`))
	res := httptest.NewRecorder()
	handlePerformanceSave(res, req)
	if res.Code != 400 {
		t.Fatal(res.Code, res.Body.String())
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1/api/transcription/benchmark", nil)
	req.Header.Set("Origin", "https://example.com")
	res = httptest.NewRecorder()
	handlePerformanceBenchmark(res, req)
	if res.Code != 403 {
		t.Fatal("cross origin benchmark", res.Code)
	}
	transcriptionLock.Lock()
	res = httptest.NewRecorder()
	handlePerformanceBenchmark(res, httptest.NewRequest("POST", "http://127.0.0.1/api/transcription/benchmark", nil))
	transcriptionLock.Unlock()
	if res.Code != 409 {
		t.Fatal("parallel benchmark allowed", res.Code)
	}
}

func TestPerformanceSavedSelectionReloads(t *testing.T) {
	previousDisk := disk
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err = os.Mkdir(filepath.Join(root, "whisper"), 0700); err != nil {
		t.Fatal(err)
	}
	engine := "whisper-cli"
	if runtime.GOOS == "windows" {
		engine += ".exe"
	}
	if err = os.WriteFile(filepath.Join(root, "whisper", engine), []byte("test engine"), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(root, "whisper", "ggml-small.en.bin"))
	if err != nil {
		t.Fatal(err)
	}
	err = f.Truncate(487614201)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() { disk = previousDisk; os.Chdir(cwd) }()
	disk = &diskStore{configPath: filepath.Join(root, "config.json")}
	fingerprint := performanceFingerprint()
	if fingerprint == "" {
		t.Fatal("missing fingerprint")
	}
	cfg := performanceConfig{Fingerprint: fingerprint, Selected: 1, Samples: []performanceSample{{1, 100}}, TestedAt: "2026-11-27T00:00:00Z"}
	if err = persistPerformance(cfg); err != nil {
		t.Fatal(err)
	}
	loaded := loadPerformance()
	if selectedPerformanceThreads(loaded) != 1 || len(loaded.Samples) != 1 || loaded.TestedAt != cfg.TestedAt {
		t.Fatal(loaded)
	}
	req := httptest.NewRequest("PUT", "http://127.0.0.1/api/transcription/performance", strings.NewReader(`{"threads":0}`))
	res := httptest.NewRecorder()
	handlePerformanceSave(res, req)
	if res.Code != 200 {
		t.Fatal(res.Code, res.Body.String())
	}
	loaded = loadPerformance()
	if loaded.Selected != 0 || len(loaded.Samples) != 1 || selectedPerformanceThreads(loaded) != defaultTranscriptionThreads() {
		t.Fatal(loaded)
	}
}

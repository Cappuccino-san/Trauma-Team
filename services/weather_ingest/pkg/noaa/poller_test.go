package noaa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNOAAHTTPPoller_200OK_AndDeduplication(t *testing.T) {
	var callNum int32
	var gotUA atomic.Value

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA.Store(r.Header.Get("User-Agent"))
		switch r.URL.Path {
		case "/api/data/metar":
			n := atomic.AddInt32(&callNum, 1)
			if n <= 2 {
				_, _ = w.Write([]byte("KLXV 050650Z 25015KT 10SM SCT070 22/03 A2980 RMK AO2\nKAPA 050650Z 18008KT 10SM FEW060 20/05 A3000 RMK AO2\n"))
			} else {
				// Third poll: KLXV updated, KAPA unchanged
				_, _ = w.Write([]byte("KLXV 050750Z 26018G25KT 6SM BKN040 19/04 A2978 RMK AO2\nKAPA 050650Z 18008KT 10SM FEW060 20/05 A3000 RMK AO2\n"))
			}
		case "/api/data/taf":
			_, _ = w.Write([]byte(FixtureTAF_KAPA))
		case "/api/data/airsigmet":
			_, _ = w.Write([]byte(FixtureSIGMET_Convective))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewWeatherFeedClient()
	cfg := DefaultPollerConfig()
	cfg.Mode = FeedModeLive
	cfg.BaseURL = srv.URL
	cfg.InitialBackoff = 10 * time.Millisecond
	client.ConfigurePoller(cfg)

	ctx := context.Background()

	// Poll 1: both KLXV and KAPA changed relative to initial state
	changed1, hazards1, err := client.PollOnce(ctx, []string{"KLXV", "KAPA"})
	if err != nil {
		t.Fatalf("PollOnce #1 failed: %v", err)
	}
	if ua, _ := gotUA.Load().(string); ua != DefaultNOAAUserAgent {
		t.Errorf("expected User-Agent %q, got %q", DefaultNOAAUserAgent, ua)
	}
	if len(changed1) != 2 {
		t.Fatalf("expected 2 changed METARs on poll #1, got %d", len(changed1))
	}
	if len(hazards1) == 0 {
		t.Errorf("expected parsed SIGMET hazard on poll #1")
	}

	// Poll 2: identical METAR payload -> 0 changed METARs (deduplicated!)
	changed2, _, err := client.PollOnce(ctx, []string{"KLXV", "KAPA"})
	if err != nil {
		t.Fatalf("PollOnce #2 failed: %v", err)
	}
	if len(changed2) != 0 {
		t.Fatalf("expected 0 changed METARs on duplicate poll #2, got %d", len(changed2))
	}

	// Poll 3: only KLXV changed -> 1 changed METAR
	changed3, _, err := client.PollOnce(ctx, []string{"KLXV", "KAPA"})
	if err != nil {
		t.Fatalf("PollOnce #3 failed: %v", err)
	}
	if len(changed3) != 1 || changed3[0].StationID != "KLXV" {
		t.Fatalf("expected only KLXV on poll #3, got %+v", changed3)
	}

	cached, err := client.GetMETAR(ctx, "KLXV")
	if err != nil || cached.VisibilitySM != 6.0 || cached.CeilingAGLFt != 4000.0 {
		t.Errorf("expected updated KLXV in cache (vis=6, ceil=4000), got %+v err=%v", cached, err)
	}
}

func TestNOAAHTTPPoller_503RetryThenSuccess(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/data/metar" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if atomic.AddInt32(&attempts, 1) <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("upstream busy"))
			return
		}
		_, _ = w.Write([]byte("KDEN 050850Z 30012KT 10SM SCT090 14/M02 A3005 RMK AO2\n"))
	}))
	defer srv.Close()

	client := NewWeatherFeedClient()
	cfg := DefaultPollerConfig()
	cfg.Mode = FeedModeLive
	cfg.BaseURL = srv.URL
	cfg.MaxRetries = 3
	cfg.InitialBackoff = 5 * time.Millisecond
	client.ConfigurePoller(cfg)

	changed, _, err := client.PollOnce(context.Background(), []string{"KDEN"})
	if err != nil {
		t.Fatalf("expected retry recovery after two 503s, got err=%v", err)
	}
	if len(changed) != 1 || changed[0].StationID != "KDEN" {
		t.Fatalf("expected KDEN after retry, got %+v", changed)
	}
	if got := atomic.LoadInt32(&attempts); got != 3 {
		t.Errorf("expected exactly 3 HTTP attempts, got %d", got)
	}
}

func TestNOAAHTTPPoller_TimeoutHonorsContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewWeatherFeedClient()
	cfg := DefaultPollerConfig()
	cfg.Mode = FeedModeLive
	cfg.BaseURL = srv.URL
	cfg.MaxRetries = 1
	cfg.InitialBackoff = 5 * time.Millisecond
	client.ConfigurePoller(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, _, err := client.PollOnce(ctx, []string{"KAPA"})
	if err == nil {
		t.Fatalf("expected context deadline exceeded error, got nil")
	}
	if !strings.Contains(err.Error(), "deadline") && !strings.Contains(err.Error(), "canceled") {
		t.Errorf("expected context timeout error, got: %v", err)
	}
}

func TestNOAAHTTPPoller_CorruptLinesSkippedSafely(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/data/metar" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte("NOT_A_VALID_METAR_LINE_AT_ALL\n???\nKASE 050950Z 34008KT 4SM BKN015 02/M01 A2990 RMK AO2\n"))
	}))
	defer srv.Close()

	client := NewWeatherFeedClient()
	cfg := DefaultPollerConfig()
	cfg.Mode = FeedModeLive
	cfg.BaseURL = srv.URL
	cfg.MaxRetries = 0
	client.ConfigurePoller(cfg)

	changed, _, err := client.PollOnce(context.Background(), []string{"KASE"})
	if err != nil {
		t.Fatalf("expected corrupt lines to be skipped cleanly, got err=%v", err)
	}
	if len(changed) != 1 || changed[0].StationID != "KASE" || changed[0].CeilingAGLFt != 1500.0 {
		t.Fatalf("expected valid KASE METAR parsed alongside corrupt lines, got %+v", changed)
	}
}

func TestNOAAOfflineMode_DeduplicatesAndStaysOffline(t *testing.T) {
	client := NewWeatherFeedClient()
	changed1, _, err := client.PollOnce(context.Background(), []string{"KAPA", "KLXV"})
	if err != nil {
		t.Fatalf("offline PollOnce #1 failed: %v", err)
	}
	if len(changed1) != 2 {
		t.Fatalf("expected 2 initial offline stations, got %d", len(changed1))
	}
	changed2, _, err := client.PollOnce(context.Background(), []string{"KAPA", "KLXV"})
	if err != nil {
		t.Fatalf("offline PollOnce #2 failed: %v", err)
	}
	if len(changed2) != 0 {
		t.Fatalf("expected 0 duplicate broadcasts in offline mode, got %d", len(changed2))
	}
}

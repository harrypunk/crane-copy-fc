package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBuildHops(t *testing.T) {
	cfg := chainConfig{
		RelayInvokeURL: "https://cloud.example/invoke",
		LocalInvokeURL: "http://localhost:8080/invoke",
		SrcPrefix:      "docker.io/example",
		RelayPrefix:    "aliyun.example/team",
		DestPrefix:     "gitea.lan/team",
		Images: [][2]string{
			{"app:1", ""},
			{"worker:2", "jobs:2"},
		},
		MaxConcurrent: 4,
		SrcUser:       "source-user",
		SrcPwd:        "source-password",
		RelayUser:     "relay-user",
		RelayPwd:      "relay-password",
		DestUser:      "dest-user",
		DestPwd:       "dest-password",
	}

	hops := buildHops(cfg)
	if hops[0].url != cfg.RelayInvokeURL || hops[1].url != cfg.LocalInvokeURL {
		t.Fatalf("hops use incorrect invoke URLs: %+v", hops)
	}

	wantRelayImages := [][2]string{{"app:1", "app:1"}, {"worker:2", "worker:2"}}
	if !reflect.DeepEqual(hops[0].request.Images, wantRelayImages) {
		t.Errorf("relay images = %v, want %v", hops[0].request.Images, wantRelayImages)
	}
	wantLocalImages := [][2]string{{"app:1", "app:1"}, {"worker:2", "jobs:2"}}
	if !reflect.DeepEqual(hops[1].request.Images, wantLocalImages) {
		t.Errorf("local images = %v, want %v", hops[1].request.Images, wantLocalImages)
	}

	first := hops[0].request
	if first.SrcPrefix != cfg.SrcPrefix || first.DestPrefix != cfg.RelayPrefix ||
		first.SrcUser != cfg.SrcUser || first.SrcPwd != cfg.SrcPwd ||
		first.DestUser != cfg.RelayUser || first.DestPwd != cfg.RelayPwd {
		t.Errorf("first hop has incorrect prefixes or credentials: %+v", first)
	}
	second := hops[1].request
	if second.SrcPrefix != cfg.RelayPrefix || second.DestPrefix != cfg.DestPrefix ||
		second.SrcUser != cfg.RelayUser || second.SrcPwd != cfg.RelayPwd ||
		second.DestUser != cfg.DestUser || second.DestPwd != cfg.DestPwd {
		t.Errorf("second hop has incorrect prefixes or credentials: %+v", second)
	}
	if first.MaxConcurrent != cfg.MaxConcurrent || second.MaxConcurrent != cfg.MaxConcurrent {
		t.Errorf("max_concurrent was not forwarded to both hops")
	}
}

func TestRunDoesNotStartSecondHopAfterImageFailure(t *testing.T) {
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"image":"app:1 -> app:1","error":"copy failed"}]}`))
	}))
	defer relay.Close()

	var localCalled atomic.Bool
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localCalled.Store(true)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(copyResponse{Results: []copyResult{{Image: "app:1 -> app:1"}}})
	}))
	defer local.Close()

	cfg := chainConfig{
		RelayInvokeURL: relay.URL,
		LocalInvokeURL: local.URL,
		SrcPrefix:      "docker.io/example",
		RelayPrefix:    "aliyun.example/team",
		DestPrefix:     "gitea.lan/team",
		Images:         [][2]string{{"app:1", ""}},
	}
	err := run(context.Background(), cfg)
	if err == nil || !strings.Contains(err.Error(), "hop 2/2 was not started") {
		t.Fatalf("run() error = %v, want a fail-fast hop error", err)
	}
	if localCalled.Load() {
		t.Fatal("second hop was called after a first-hop image failure")
	}
}

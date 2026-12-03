package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"reflect"
	"strings"
	"testing"
)

type invocation struct {
	endpoint string
	request  copyRequest
}

type fakeInvoker struct {
	responses []copyResponse
	calls     []invocation
}

func (f *fakeInvoker) invoke(_ context.Context, endpoint string, req copyRequest) (copyResponse, error) {
	f.calls = append(f.calls, invocation{endpoint: endpoint, request: req})
	index := len(f.calls) - 1
	if index >= len(f.responses) {
		return copyResponse{}, fmt.Errorf("unexpected invocation %d", index+1)
	}
	return f.responses[index], nil
}

func testConfig() chainConfig {
	return chainConfig{
		RelayInvokeURL: "https://cloud.example/invoke",
		LocalInvokeURL: "http://localhost:8080/invoke",
		SrcPrefix:      "docker.io/example",
		RelayPrefix:    "aliyun.example/team",
		DestPrefix:     "gitea.lan/team",
		Images: []imageSpec{
			{SrcSuffix: "app:1", RelaySuffix: "app:1", DestSuffix: "app:1"},
			{SrcSuffix: "worker:2", RelaySuffix: "worker:2", DestSuffix: "jobs:2"},
			{SrcSuffix: "nginx:v1", RelaySuffix: "nginx-copy:test123", DestSuffix: "nginx:test123"},
		},
		MaxConcurrent: 4,
		SrcUser:       "source-user",
		SrcPwd:        "source-password",
		RelayUser:     "relay-user",
		RelayPwd:      "relay-password",
		DestUser:      "dest-user",
		DestPwd:       "dest-password",
	}
}

func testRunner(invoker invoker) runner {
	return runner{invoker: invoker, logger: log.New(io.Discard, "", 0)}
}

func TestBuildHops(t *testing.T) {
	cfg := testConfig()
	hops := buildHops(cfg)
	if hops[0].url != cfg.RelayInvokeURL || hops[1].url != cfg.LocalInvokeURL {
		t.Fatalf("hops use incorrect invoke URLs: %+v", hops)
	}

	wantRelayImages := [][2]string{
		{"app:1", "app:1"},
		{"worker:2", "worker:2"},
		{"nginx:v1", "nginx-copy:test123"},
	}
	if !reflect.DeepEqual(hops[0].request.Images, wantRelayImages) {
		t.Errorf("relay images = %v, want %v", hops[0].request.Images, wantRelayImages)
	}
	wantLocalImages := [][2]string{
		{"app:1", "app:1"},
		{"worker:2", "jobs:2"},
		{"nginx-copy:test123", "nginx:test123"},
	}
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

func TestRunnerDoesNotStartSecondHopAfterImageFailure(t *testing.T) {
	invoker := &fakeInvoker{responses: []copyResponse{
		{Results: []copyResult{{Image: "app:1 -> app:1", Error: "copy failed"}}},
	}}
	err := testRunner(invoker).Run(context.Background(), testConfig())
	if err == nil || !strings.Contains(err.Error(), "hop 2/2 was not started") {
		t.Fatalf("Run() error = %v, want a fail-fast hop error", err)
	}
	if len(invoker.calls) != 1 {
		t.Fatalf("invocation count = %d, want 1", len(invoker.calls))
	}
}

func TestRunnerCompletesBothHops(t *testing.T) {
	invoker := &fakeInvoker{responses: []copyResponse{
		{Results: []copyResult{{Image: "first"}, {Image: "second"}, {Image: "third"}}},
		{Results: []copyResult{{Image: "first"}, {Image: "second"}, {Image: "third"}}},
	}}
	if err := testRunner(invoker).Run(context.Background(), testConfig()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(invoker.calls) != 2 {
		t.Fatalf("invocation count = %d, want 2", len(invoker.calls))
	}
	if invoker.calls[0].endpoint != testConfig().RelayInvokeURL || invoker.calls[1].endpoint != testConfig().LocalInvokeURL {
		t.Errorf("hops called in incorrect order: %+v", invoker.calls)
	}
}

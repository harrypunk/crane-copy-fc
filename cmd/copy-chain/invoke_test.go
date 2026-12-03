package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPInvoker(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/invoke" {
			t.Errorf("request = %s %s, want POST /invoke", r.Method, r.URL.Path)
		}
		if contentType := r.Header.Get("Content-Type"); contentType != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", contentType)
		}

		var req copyRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		results := make([]copyResult, len(req.Images))
		for i, pair := range req.Images {
			results[i].Image = pair[0] + " -> " + pair[1]
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(copyResponse{Results: results})
	}))
	defer server.Close()

	invoker := &httpInvoker{client: server.Client()}
	req := copyRequest{Images: [][2]string{{"app:1", "app:1"}}}
	response, err := invoker.invoke(context.Background(), server.URL+"/invoke", req)
	if err != nil {
		t.Fatalf("invoke() error = %v", err)
	}
	if len(response.Results) != 1 || response.Results[0].Image != "app:1 -> app:1" {
		t.Errorf("invoke() response = %+v", response)
	}
}

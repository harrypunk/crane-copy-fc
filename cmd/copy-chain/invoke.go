package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const maxResponseSize = 10 << 20 // 10 MiB

type copyRequest struct {
	SrcPrefix     string      `json:"src_prefix"`
	DestPrefix    string      `json:"dest_prefix"`
	Images        [][2]string `json:"images"`
	MaxConcurrent int         `json:"max_concurrent"`
	SrcUser       string      `json:"src_user"`
	SrcPwd        string      `json:"src_pwd"`
	DestUser      string      `json:"dest_user"`
	DestPwd       string      `json:"dest_pwd"`
}

type copyResult struct {
	Image string `json:"image"`
	Src   string `json:"src"`
	Dest  string `json:"dest"`
	Error string `json:"error,omitempty"`
}

type copyResponse struct {
	Results []copyResult `json:"results"`
}

// invoker isolates the workflow from the transport used to call /invoke.
type invoker interface {
	invoke(ctx context.Context, endpoint string, req copyRequest) (copyResponse, error)
}

type httpInvoker struct {
	client *http.Client
}

func (i *httpInvoker) invoke(ctx context.Context, endpoint string, req copyRequest) (response copyResponse, err error) {
	body, err := json.Marshal(req)
	if err != nil {
		return response, fmt.Errorf("encode request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return response, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := i.client.Do(httpReq)
	if err != nil {
		return response, err
	}
	defer func() {
		if closeErr := httpResp.Body.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close response body: %w", closeErr)
		}
	}()

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(httpResp.Body, 64<<10))
		return response, fmt.Errorf("server returned %s: %s", httpResp.Status, strings.TrimSpace(string(body)))
	}

	dec := json.NewDecoder(io.LimitReader(httpResp.Body, maxResponseSize))
	if err := dec.Decode(&response); err != nil {
		return response, fmt.Errorf("decode response: %w", err)
	}
	if len(response.Results) != len(req.Images) {
		return response, fmt.Errorf("server returned %d results for %d images", len(response.Results), len(req.Images))
	}

	return response, nil
}

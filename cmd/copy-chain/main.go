package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const maxResponseSize = 10 << 20 // 10 MiB

type chainConfig struct {
	RelayInvokeURL string      `json:"relay_invoke_url"`
	LocalInvokeURL string      `json:"local_invoke_url"`
	SrcPrefix      string      `json:"src_prefix"`
	RelayPrefix    string      `json:"relay_prefix"`
	DestPrefix     string      `json:"dest_prefix"`
	Images         [][2]string `json:"images"`
	MaxConcurrent  int         `json:"max_concurrent"`
	SrcUser        string      `json:"src_user"`
	SrcPwd         string      `json:"src_pwd"`
	RelayUser      string      `json:"relay_user"`
	RelayPwd       string      `json:"relay_pwd"`
	DestUser       string      `json:"dest_user"`
	DestPwd        string      `json:"dest_pwd"`
}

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

type hop struct {
	name    string
	url     string
	src     string
	dest    string
	request copyRequest
}

func loadConfig(path string) (cfg chainConfig, err error) {
	f, err := os.Open(path)
	if err != nil {
		return cfg, fmt.Errorf("open config: %w", err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close config: %w", closeErr)
		}
	}()

	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("decode config: %w", err)
	}
	if err := ensureJSONEnd(dec); err != nil {
		return cfg, fmt.Errorf("decode config: %w", err)
	}

	return cfg, nil
}

func ensureJSONEnd(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}

func validateConfig(cfg chainConfig) error {
	for name, rawURL := range map[string]string{
		"relay_invoke_url": cfg.RelayInvokeURL,
		"local_invoke_url": cfg.LocalInvokeURL,
	} {
		u, err := url.Parse(rawURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("%s must be a valid HTTP(S) URL", name)
		}
	}

	for name, value := range map[string]string{
		"src_prefix":   cfg.SrcPrefix,
		"relay_prefix": cfg.RelayPrefix,
		"dest_prefix":  cfg.DestPrefix,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", name)
		}
	}

	if len(cfg.Images) == 0 {
		return fmt.Errorf("images must contain at least one [src_suffix, dest_suffix] pair")
	}
	for i, pair := range cfg.Images {
		if strings.TrimSpace(pair[0]) == "" {
			return fmt.Errorf("images[%d] has an empty src_suffix", i)
		}
	}

	return nil
}

func buildHops(cfg chainConfig) [2]hop {
	relayImages := make([][2]string, len(cfg.Images))
	localImages := make([][2]string, len(cfg.Images))
	for i, pair := range cfg.Images {
		destSuffix := pair[1]
		if destSuffix == "" {
			destSuffix = pair[0]
		}
		relayImages[i] = [2]string{pair[0], pair[0]}
		localImages[i] = [2]string{pair[0], destSuffix}
	}

	return [2]hop{
		{
			name: "source to relay",
			url:  cfg.RelayInvokeURL,
			src:  cfg.SrcPrefix,
			dest: cfg.RelayPrefix,
			request: copyRequest{
				SrcPrefix:     cfg.SrcPrefix,
				DestPrefix:    cfg.RelayPrefix,
				Images:        relayImages,
				MaxConcurrent: cfg.MaxConcurrent,
				SrcUser:       cfg.SrcUser,
				SrcPwd:        cfg.SrcPwd,
				DestUser:      cfg.RelayUser,
				DestPwd:       cfg.RelayPwd,
			},
		},
		{
			name: "relay to destination",
			url:  cfg.LocalInvokeURL,
			src:  cfg.RelayPrefix,
			dest: cfg.DestPrefix,
			request: copyRequest{
				SrcPrefix:     cfg.RelayPrefix,
				DestPrefix:    cfg.DestPrefix,
				Images:        localImages,
				MaxConcurrent: cfg.MaxConcurrent,
				SrcUser:       cfg.RelayUser,
				SrcPwd:        cfg.RelayPwd,
				DestUser:      cfg.DestUser,
				DestPwd:       cfg.DestPwd,
			},
		},
	}
}

func invoke(ctx context.Context, client *http.Client, endpoint string, req copyRequest) (response copyResponse, err error) {
	body, err := json.Marshal(req)
	if err != nil {
		return response, fmt.Errorf("encode request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return response, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := client.Do(httpReq)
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

func logResults(results []copyResult) error {
	failures := 0
	for _, result := range results {
		if result.Error != "" {
			failures++
			log.Printf("  failed: %s: %s", result.Image, result.Error)
			continue
		}
		log.Printf("  success: %s", result.Image)
	}
	if failures > 0 {
		return fmt.Errorf("%d image copy(ies) failed", failures)
	}
	return nil
}

func run(ctx context.Context, cfg chainConfig) error {
	if err := validateConfig(cfg); err != nil {
		return err
	}

	client := &http.Client{} // No overall timeout: large image copies may take a long time.
	hops := buildHops(cfg)
	for i, hop := range hops {
		log.Printf("hop %d/2 started: %s (%s -> %s)", i+1, hop.name, hop.src, hop.dest)
		started := time.Now()
		response, err := invoke(ctx, client, hop.url, hop.request)
		if err != nil {
			return fmt.Errorf("hop %d/2 failed: %w", i+1, err)
		}
		log.Printf("hop %d/2 response received after %s", i+1, time.Since(started).Round(time.Second))
		if err := logResults(response.Results); err != nil {
			if i == 0 {
				return fmt.Errorf("hop 1/2 failed; hop 2/2 was not started: %w", err)
			}
			return fmt.Errorf("hop 2/2 failed: %w", err)
		}
		log.Printf("hop %d/2 completed successfully", i+1)
	}

	log.Printf("all two-hop copies completed successfully")
	return nil
}

func main() {
	configPath := flag.String("config", "copy-chain.json", "path to the two-hop copy JSON config")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}
}

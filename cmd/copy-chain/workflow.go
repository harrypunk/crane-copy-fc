package main

import (
	"context"
	"fmt"
	"log"
	"time"
)

type hop struct {
	name    string
	url     string
	src     string
	dest    string
	request copyRequest
}

func buildHops(cfg chainConfig) [2]hop {
	relayImages := make([][2]string, len(cfg.Images))
	localImages := make([][2]string, len(cfg.Images))
	for i, image := range cfg.Images {
		relayImages[i] = [2]string{image.SrcSuffix, image.RelaySuffix}
		localImages[i] = [2]string{image.RelaySuffix, image.DestSuffix}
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

// runner coordinates the two hops and depends only on the invoker interface.
type runner struct {
	invoker invoker
	logger  *log.Logger
}

func (r runner) Run(ctx context.Context, cfg chainConfig) error {
	if err := validateConfig(cfg); err != nil {
		return err
	}

	hops := buildHops(cfg)
	for i, hop := range hops {
		r.logger.Printf("hop %d/2 started: %s (%s -> %s)", i+1, hop.name, hop.src, hop.dest)
		started := time.Now()
		response, err := r.invoker.invoke(ctx, hop.url, hop.request)
		if err != nil {
			return fmt.Errorf("hop %d/2 failed: %w", i+1, err)
		}
		r.logger.Printf("hop %d/2 response received after %s", i+1, time.Since(started).Round(time.Second))
		if err := r.logResults(response.Results); err != nil {
			if i == 0 {
				return fmt.Errorf("hop 1/2 failed; hop 2/2 was not started: %w", err)
			}
			return fmt.Errorf("hop 2/2 failed: %w", err)
		}
		r.logger.Printf("hop %d/2 completed successfully", i+1)
	}

	r.logger.Printf("all two-hop copies completed successfully")
	return nil
}

func (r runner) logResults(results []copyResult) error {
	failures := 0
	for _, result := range results {
		if result.Error != "" {
			failures++
			r.logger.Printf("  failed: %s: %s", result.Image, result.Error)
			continue
		}
		r.logger.Printf("  success: %s", result.Image)
	}
	if failures > 0 {
		return fmt.Errorf("%d image copy(ies) failed", failures)
	}
	return nil
}

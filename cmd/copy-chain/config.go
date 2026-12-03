package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
)

type chainConfig struct {
	RelayInvokeURL string      `json:"relay_invoke_url"`
	LocalInvokeURL string      `json:"local_invoke_url"`
	SrcPrefix      string      `json:"src_prefix"`
	RelayPrefix    string      `json:"relay_prefix"`
	DestPrefix     string      `json:"dest_prefix"`
	Images         []imageSpec `json:"images"`
	MaxConcurrent  int         `json:"max_concurrent"`
	SrcUser        string      `json:"src_user"`
	SrcPwd         string      `json:"src_pwd"`
	RelayUser      string      `json:"relay_user"`
	RelayPwd       string      `json:"relay_pwd"`
	DestUser       string      `json:"dest_user"`
	DestPwd        string      `json:"dest_pwd"`
}

// imageSpec supports both the original two-suffix form and the three-suffix
// form with an independently named relay image.
type imageSpec struct {
	SrcSuffix   string
	RelaySuffix string
	DestSuffix  string
}

func (s *imageSpec) UnmarshalJSON(data []byte) error {
	var suffixes []string
	if err := json.Unmarshal(data, &suffixes); err != nil {
		return fmt.Errorf("image must be an array of strings: %w", err)
	}
	if len(suffixes) != 2 && len(suffixes) != 3 {
		return fmt.Errorf("image must be [src, dest] or [src, relay, dest]")
	}

	spec := imageSpec{
		SrcSuffix:   suffixes[0],
		RelaySuffix: suffixes[0],
		DestSuffix:  suffixes[0],
	}
	if len(suffixes) == 2 {
		spec.DestSuffix = suffixes[1]
	} else {
		spec.RelaySuffix = suffixes[1]
		spec.DestSuffix = suffixes[2]
	}
	if spec.RelaySuffix == "" {
		spec.RelaySuffix = spec.SrcSuffix
	}
	if spec.DestSuffix == "" {
		spec.DestSuffix = spec.SrcSuffix
	}

	*s = spec
	return nil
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
		return fmt.Errorf("images must contain at least one entry")
	}
	for i, image := range cfg.Images {
		if strings.TrimSpace(image.SrcSuffix) == "" {
			return fmt.Errorf("images[%d] has an empty src_suffix", i)
		}
	}

	return nil
}

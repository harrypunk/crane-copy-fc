package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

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

	// No overall HTTP timeout: large image copies may take a long time.
	workflow := runner{
		invoker: &httpInvoker{client: &http.Client{}},
		logger:  log.Default(),
	}
	if err := workflow.Run(ctx, cfg); err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}
}

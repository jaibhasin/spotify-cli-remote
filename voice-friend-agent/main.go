package main

import (
	"log"
	"net/http"
)

func main() {
	cfg, err := LoadConfig()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	server, err := NewServer(cfg)
	if err != nil {
		log.Fatalf("server error: %v", err)
	}

	if err := server.ValidateConfig(); err != nil {
		log.Printf("warning: %v", err)
	}

	addr := ":" + cfg.Port
	log.Printf("voice friend agent listening on %s", addr)
	if err := http.ListenAndServe(addr, server.Routes()); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}


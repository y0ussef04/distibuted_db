package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("addr", ":8080", "http listen address")
	staticDir := flag.String("static", "web/static", "static files directory")
	flag.Parse()

	// Static files
	fs := http.FileServer(http.Dir(*staticDir))
	http.Handle("/", fs)

	// API
	http.HandleFunc("/query", queryHandler)
	http.HandleFunc("/logs", logsHandler)
	http.HandleFunc("/nodes", nodesHandler)

	srv := &http.Server{
		Addr:         *addr,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("Starting web server on %s, serving %s", *addr, *staticDir)
	if err := srv.ListenAndServe(); err != nil {
		log.Printf("server stopped: %v", err)
		os.Exit(1)
	}
}

package main

import (
	"eraofarcane/api"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/match"
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", ":9090", "HTTP listen address, e.g. 127.0.0.1:9090 for local play")
	testRooms := flag.Bool("test-rooms", true, "enable the playtest room and its state editing API")
	adventureDir := flag.String("adventure-dir", "saves/adventure", "private directory for adventure progress")
	flag.Parse()

	// Load compiled supported card definitions.
	if err := cards.LoadCards(); err != nil {
		log.Fatalf("Failed to load cards: %v", err)
	}

	// Set card DB reference for game engine.
	game.SetCardDB(cards.PlayableCardDB)

	// Register explicit card effects. Runtime never parses card text for behavior.
	game.RegisterAllCardEffects()

	// Create room manager
	rm := match.NewRoomManager()

	// Setup routes
	mux := http.NewServeMux()
	api.SetupRoutesWithOptions(mux, rm, api.RouteOptions{TestRooms: *testRooms, AdventureDir: *adventureDir})

	server := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	log.Printf("Server listening on %s", *addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

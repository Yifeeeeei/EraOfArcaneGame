package main

import (
	"context"
	"eraofarcane/api"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/match"
	"flag"
	"log"
	"net"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", ":9090", "HTTP listen address, e.g. 127.0.0.1:9090 for local play")
	testRooms := flag.Bool("test-rooms", true, "enable the playtest room and its state editing API")
	adventureDir := flag.String("adventure-dir", "saves/adventure", "private directory for adventure progress")
	roomLogLimit := flag.Int("room-log-limit", 100, "most recent closed room logs to keep (0 disables logging without deleting existing files)")
	duelDir := flag.String("duel-dir", "saves/duels", "private 1v1 turn saves and local operator mailbox")
	duelLimit := flag.Int("duel-limit", 100, "closed human 1v1 saves to keep (0 disables saving and recovery)")
	flag.Parse()
	if *roomLogLimit < 0 {
		log.Fatal("-room-log-limit must be nonnegative")
	}

	// Load compiled supported card definitions.
	if err := cards.LoadCards(); err != nil {
		log.Fatalf("Failed to load cards: %v", err)
	}

	// Set card DB reference for game engine.
	game.SetCardDB(cards.PlayableCardDB)

	// Register explicit card effects. Runtime never parses card text for behavior.
	game.RegisterAllCardEffects()

	// A second launch on the same address must not prune the running
	// server's log directory before learning that the port is in use.
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("Server failed to listen: %v", err)
	}
	rm := match.NewRoomManager()
	if err := rm.ConfigureDuelSaves(*duelDir, *duelLimit); err != nil {
		log.Fatalf("[DuelSave] initialization failed: %v", err)
	}
	if *duelLimit > 0 {
		log.Printf("[DuelSave] human 1v1 saves enabled in %s (keep %d closed)", *duelDir, *duelLimit)
		go func() {
			if err := rm.ServeDuelAdmin(context.Background(), *duelDir); err != nil {
				log.Printf("[DuelSave] local restore commands unavailable: %v", err)
			}
		}()
	}
	if err := rm.ConfigureRoomLogs(*roomLogLimit); err != nil {
		log.Printf("[RoomLog] initialization failed: %v", err)
	}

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
	log.Printf("Server listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

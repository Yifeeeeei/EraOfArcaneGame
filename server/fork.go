package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"time"

	"eraofarcane/match"
)

// The socket lives in the API container, outside all mounted volumes.
const forkSocket = "/tmp/arcane-fork.sock"

type forkRequest struct {
	MatchID string
	Seq     uint64
}

type forkReply struct {
	match.ForkResult
	Error string `json:"error,omitempty"`
}

var matchUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

func runFork(req forkRequest) error {
	if !matchUUID.MatchString(req.MatchID) || req.Seq == 0 {
		return errors.New("用法: arcane -fork <match_id> -seq <正整数>")
	}
	conn, err := net.DialTimeout("unix", forkSocket, 3*time.Second)
	if err != nil {
		return fmt.Errorf("请在正在运行的云端 API 容器内执行: %w", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return err
	}
	var reply forkReply
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return err
	}
	if reply.Error != "" {
		return errors.New(reply.Error)
	}
	return json.NewEncoder(os.Stdout).Encode(reply.ForkResult)
}

func serveForks(ctx context.Context, rm *match.RoomManager) error {
	// A container restart may leave the previous socket inode behind.
	if err := os.Remove(forkSocket); err != nil && !os.IsNotExist(err) {
		return err
	}
	ln, err := net.Listen("unix", forkSocket)
	if err != nil {
		return err
	}
	if err := os.Chmod(forkSocket, 0600); err != nil {
		ln.Close()
		return err
	}
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			handleFork(conn, rm)
		}
	}()
	return nil
}

func handleFork(conn net.Conn, rm *match.RoomManager) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	var req forkRequest
	if json.NewDecoder(io.LimitReader(conn, 512)).Decode(&req) != nil || !matchUUID.MatchString(req.MatchID) || req.Seq == 0 {
		return
	}
	result, err := rm.ForkDuel(req.MatchID, req.Seq)
	reply := forkReply{ForkResult: result}
	if err != nil {
		reply.Error = err.Error()
	}
	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	json.NewEncoder(conn).Encode(reply)
}

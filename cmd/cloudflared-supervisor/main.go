package main

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	path := env("DATILO_CLOUDFLARE_TOKEN_FILE", "/run/datilo-connectors/cloudflare.token")
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var child *exec.Cmd
	var done chan error
	active := ""
	stop := func() {
		if child == nil {
			return
		}
		_ = child.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = child.Process.Kill()
			<-done
		}
		child, done, active = nil, nil, ""
	}
	for {
		select {
		case <-signals:
			stop()
			return
		case err := <-done:
			if err != nil {
				log.Printf("cloudflared exited; retrying")
			}
			child, done, active = nil, nil, ""
		case <-ticker.C:
			token, err := os.ReadFile(path)
			if err != nil {
				if child != nil {
					stop()
				}
				continue
			}
			value := strings.TrimSpace(string(token))
			if value == "" {
				if child != nil {
					stop()
				}
				continue
			}
			sum := sha256.Sum256([]byte(value))
			fingerprint := hex.EncodeToString(sum[:])
			if child != nil && fingerprint == active {
				continue
			}
			if child != nil {
				stop()
			}
			cmd := exec.Command("cloudflared", "tunnel", "--no-autoupdate", "run", "--token-file", path)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Start(); err != nil {
				log.Printf("could not start cloudflared: %v", err)
				continue
			}
			child, active, done = cmd, fingerprint, make(chan error, 1)
			go func(c *exec.Cmd, ch chan error) { ch <- c.Wait() }(child, done)
		}
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

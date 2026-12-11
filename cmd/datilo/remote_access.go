package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/term"
)

var tailscaleLoginURL = regexp.MustCompile(`https://login\.tailscale\.com/a/[A-Za-z0-9_-]+`)

type remoteAccessView struct {
	Tailscale struct {
		Available bool   `json:"available"`
		Connected bool   `json:"connected"`
		Hostname  string `json:"hostname,omitempty"`
		LoginURL  string `json:"loginUrl,omitempty"`
		Error     string `json:"error,omitempty"`
	} `json:"tailscale"`
	Cloudflare struct {
		Available  bool `json:"available"`
		Configured bool `json:"configured"`
	} `json:"cloudflare"`
}

func (s *server) remoteAccessStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.remoteAccess(r.Context()))
}

func (s *server) setupRemoteAccessStatus(w http.ResponseWriter, r *http.Request) {
	if !s.allowBootstrapRequest(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.remoteAccess(r.Context()))
}

func (s *server) setupStartTailscaleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.allowBootstrapRequest(w, r) {
		return
	}
	s.startTailscaleLogin(w, r)
}

func (s *server) setupConfigureTailscaleServe(w http.ResponseWriter, r *http.Request) {
	if !s.allowBootstrapRequest(w, r) {
		return
	}
	s.configureTailscaleServe(w, r)
}

func (s *server) setupConfigureCloudflare(w http.ResponseWriter, r *http.Request) {
	if !s.allowBootstrapRequest(w, r) {
		return
	}
	s.configureCloudflare(w, r)
}

func (s *server) allowBootstrapRequest(w http.ResponseWriter, r *http.Request) bool {
	if !s.isBootstrapOpen() {
		writeJSON(w, http.StatusConflict, response{Error: "setup_already_complete"})
		return false
	}
	if r.Method != http.MethodGet && !s.sameOrigin(r) {
		writeJSON(w, http.StatusForbidden, response{Error: "cross_origin_request"})
		return false
	}
	return true
}

func (s *server) remoteAccess(ctx context.Context) remoteAccessView {
	var view remoteAccessView
	if info, err := os.Stat(env("DATILO_TAILSCALE_SOCKET", "/run/tailscale/tailscaled.sock")); err == nil {
		view.Tailscale.Available = info.Mode()&os.ModeSocket != 0
	}
	view.Cloudflare.Available = true
	view.Cloudflare.Configured = fileExists(filepath.Join(s.connectorDir, "cloudflare.token"))
	if !view.Tailscale.Available {
		view.Tailscale.Error = "connector_not_running"
		return view
	}
	output, err := s.runTailscale(ctx, "status", "--json")
	if err != nil {
		view.Tailscale.Error = "status_unavailable"
		return view
	}
	var status struct {
		BackendState string `json:"BackendState"`
		Self         struct {
			DNSName string `json:"DNSName"`
		} `json:"Self"`
	}
	if json.Unmarshal(output, &status) != nil {
		view.Tailscale.Error = "invalid_status"
		return view
	}
	view.Tailscale.Connected = status.BackendState == "Running"
	view.Tailscale.Hostname = strings.TrimSuffix(status.Self.DNSName, ".")
	return view
}

func (s *server) startTailscaleLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	output, err := s.runTailscale(ctx, "up", "--hostname=datilo", "--accept-dns=false")
	view := s.remoteAccess(ctx)
	if err != nil && !tailscaleLoginURL.Match(output) {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "tailscale_start_failed"})
		return
	}
	view.Tailscale.LoginURL = string(tailscaleLoginURL.Find(output))
	writeJSON(w, http.StatusOK, view)
}

func (s *server) configureTailscaleServe(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	status := s.remoteAccess(ctx)
	if !status.Tailscale.Connected {
		writeJSON(w, http.StatusConflict, response{Error: "tailscale_login_required"})
		return
	}
	if _, err := s.runTailscale(ctx, "serve", "--bg", "--https=443", "http://datilo:8080"); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "tailscale_serve_failed"})
		return
	}
	if actor := currentIdentity(r).ID; actor != 0 {
		s.audit(r.Context(), actor, "remote.tailscale.serve", "tailscale", "success")
	}
	writeJSON(w, http.StatusOK, s.remoteAccess(ctx))
}

func (s *server) configureCloudflare(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	defer r.Body.Close()
	var input struct {
		Token string `json:"token"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || strings.ContainsAny(input.Token, "\r\n\x00") {
		writeJSON(w, http.StatusUnprocessableEntity, response{Error: "invalid_tunnel_token"})
		return
	}
	input.Token = strings.TrimSpace(input.Token)
	if len(input.Token) < 30 || len(input.Token) > 4096 {
		writeJSON(w, http.StatusUnprocessableEntity, response{Error: "invalid_tunnel_token"})
		return
	}
	if err := os.MkdirAll(s.connectorDir, 0700); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "connector_storage_unavailable"})
		return
	}
	if err := writeSecret(filepath.Join(s.connectorDir, "cloudflare.token"), input.Token+"\n"); err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "connector_save_failed"})
		return
	}
	_ = os.Chmod(s.connectorDir, 0700)
	if actor := currentIdentity(r).ID; actor != 0 {
		s.audit(r.Context(), actor, "remote.cloudflare.configure", "cloudflare-tunnel", "success")
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": true, "restartRequired": false})
}

func (s *server) disconnectRemoteAccess(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	switch provider {
	case "cloudflare":
		if err := os.Remove(filepath.Join(s.connectorDir, "cloudflare.token")); err != nil && !os.IsNotExist(err) {
			writeJSON(w, http.StatusInternalServerError, response{Error: "connector_disconnect_failed"})
			return
		}
	case "tailscale":
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if _, err := s.runTailscale(ctx, "logout"); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, response{Error: "connector_disconnect_failed"})
			return
		}
	default:
		writeJSON(w, http.StatusNotFound, response{Error: "provider_not_found"})
		return
	}
	s.audit(r.Context(), currentIdentity(r).ID, "remote."+provider+".disconnect", provider, "success")
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) runTailscale(parent context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	socket := env("DATILO_TAILSCALE_SOCKET", "/run/tailscale/tailscaled.sock")
	commandArgs := append([]string{"--socket=" + socket}, args...)
	return exec.CommandContext(ctx, s.tailscaleCLI, commandArgs...).Output()
}

func writeSecret(path, value string) error {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%x.tmp", path, nonce)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.WriteString(value); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err = f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Chmod(path, 0600)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func tailscaleCLISetup() {
	cli := env("DATILO_TAILSCALE_CLI", "/tailscale")
	socket := env("DATILO_TAILSCALE_SOCKET", "/run/tailscale/tailscaled.sock")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, cli, "--socket="+socket, "up", "--hostname=datilo", "--accept-dns=false").CombinedOutput()
	url := tailscaleLoginURL.Find(output)
	if len(url) != 0 {
		fmt.Printf("Open this one-time Tailscale login URL in a browser: %s\n", url)
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Tailscale setup failed: %v\n%s", err, output)
		os.Exit(1)
	}
	if out, err := exec.CommandContext(ctx, cli, "--socket="+socket, "serve", "--bg", "--https=443", "http://datilo:8080").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "Tailscale Serve setup failed: %v\n%s", err, out)
		os.Exit(1)
	}
	fmt.Println("Tailscale Serve is configured. Open the device's HTTPS URL from the Tailscale admin console.")
}

func cloudflareCLISetup() {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintln(os.Stderr, "Cloudflare tunnel token must be entered in an interactive terminal.")
		os.Exit(2)
	}
	fmt.Print("Paste the Cloudflare Tunnel token (input hidden): ")
	value, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not read token: %v\n", err)
		os.Exit(1)
	}
	defer clear(value)
	if len(value) < 30 || len(value) > 4096 || strings.ContainsAny(string(value), "\r\n\x00") {
		fmt.Fprintln(os.Stderr, "Invalid Cloudflare Tunnel token.")
		os.Exit(2)
	}
	dir := env("DATILO_CONNECTOR_DIR", "/run/datilo-connectors")
	if err := os.MkdirAll(dir, 0700); err != nil {
		log.Fatalf("connector storage unavailable: %v", err)
	}
	if err := writeSecret(filepath.Join(dir, "cloudflare.token"), string(value)+"\n"); err != nil {
		log.Fatalf("could not store tunnel token: %v", err)
	}
	fmt.Println("Cloudflare Tunnel token stored in the protected connector volume. Start the cloudflared Compose service to connect it.")
}

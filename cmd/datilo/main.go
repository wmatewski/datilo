package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	webassets "github.com/wmatewski/datilo/web"
	"golang.org/x/crypto/argon2"
	_ "modernc.org/sqlite"
)

type server struct {
	db              *sql.DB
	dataRoot        string
	connectorDir    string
	tailscaleCLI    string
	trustedProxyIPs map[string]bool
	frontend        fs.FS
	hashing         chan struct{}
	rateMu          sync.Mutex
	logins          map[string][]time.Time
}

type setupRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Language string `json:"language"`
	Theme    string `json:"theme"`
}

type response struct {
	Error string `json:"error,omitempty"`
}

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "tailscale":
			if len(os.Args) == 3 && os.Args[2] == "setup" {
				tailscaleCLISetup()
				return
			}
			log.Fatal("usage: datilo tailscale setup")
		case "cloudflare":
			if len(os.Args) == 3 && os.Args[2] == "setup" {
				cloudflareCLISetup()
				return
			}
			log.Fatal("usage: datilo cloudflare setup")
		case "version":
			fmt.Println("datilo dev")
			return
		case "healthcheck":
			resp, err := http.Get("http://127.0.0.1:8080/api/v1/healthz")
			if err != nil {
				log.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				log.Fatalf("unhealthy status: %s", resp.Status)
			}
			return
		}
	}

	addr := env("DATILO_ADDR", ":8080")
	stateDir := env("DATILO_STATE_DIR", "./state")
	dataRoot := env("DATILO_DATA_DIR", "./data")
	connectorDir := env("DATILO_CONNECTOR_DIR", "/run/datilo-connectors")
	trustedProxyIPs := map[string]bool{}
	for _, value := range strings.Split(env("DATILO_TRUSTED_PROXY_IPS", "172.30.40.2,172.30.40.3"), ",") {
		if ip := net.ParseIP(strings.TrimSpace(value)); ip != nil {
			trustedProxyIPs[ip.String()] = true
		}
	}
	if info, err := os.Stat(stateDir); err != nil || !info.IsDir() {
		log.Fatalf("state directory is missing or unavailable; refusing to create a fallback: %s", stateDir)
	}
	db, err := sql.Open("sqlite", filepath.Join(stateDir, "datilo.db"))
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	if _, err = db.Exec(`PRAGMA foreign_keys = ON; PRAGMA journal_mode = WAL;`); err != nil {
		log.Fatalf("configure database: %v", err)
	}
	if err = migrate(db); err != nil {
		log.Fatalf("initialize database: %v", err)
	}

	assets, err := fs.Sub(webassets.StaticFiles, "dist")
	if err != nil {
		log.Fatalf("load embedded frontend: %v", err)
	}
	s := &server{db: db, dataRoot: dataRoot, connectorDir: connectorDir, tailscaleCLI: env("DATILO_TAILSCALE_CLI", "/tailscale"), trustedProxyIPs: trustedProxyIPs, frontend: assets, hashing: make(chan struct{}, 1), logins: map[string][]time.Time{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/setup/status", s.setupStatus)
	mux.HandleFunc("POST /api/v1/setup", s.createAdministrator)
	mux.HandleFunc("GET /api/v1/setup/connectors", s.setupRemoteAccessStatus)
	mux.HandleFunc("POST /api/v1/setup/connectors/tailscale/login", s.setupStartTailscaleLogin)
	mux.HandleFunc("POST /api/v1/setup/connectors/tailscale/serve", s.setupConfigureTailscaleServe)
	mux.HandleFunc("POST /api/v1/setup/connectors/cloudflare-tunnel", s.setupConfigureCloudflare)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.Handle("GET /api/v1/auth/session", s.requireSession(false, http.HandlerFunc(s.sessionStatus)))
	mux.Handle("POST /api/v1/auth/logout", s.requireSession(false, http.HandlerFunc(s.logout)))
	mux.Handle("GET /api/v1/admin/users", s.requireSession(true, http.HandlerFunc(s.listUsers)))
	mux.Handle("POST /api/v1/admin/users", s.requireSession(true, http.HandlerFunc(s.createUser)))
	mux.Handle("PATCH /api/v1/admin/users/{id}", s.requireSession(true, http.HandlerFunc(s.updateUser)))
	mux.Handle("GET /api/v1/admin/remote-access", s.requireSession(true, http.HandlerFunc(s.remoteAccessStatus)))
	mux.Handle("POST /api/v1/admin/remote-access/tailscale/login", s.requireSession(true, http.HandlerFunc(s.startTailscaleLogin)))
	mux.Handle("POST /api/v1/admin/remote-access/tailscale/serve", s.requireSession(true, http.HandlerFunc(s.configureTailscaleServe)))
	mux.Handle("POST /api/v1/admin/remote-access/cloudflare-tunnel", s.requireSession(true, http.HandlerFunc(s.configureCloudflare)))
	mux.Handle("DELETE /api/v1/admin/remote-access/{provider}", s.requireSession(true, http.HandlerFunc(s.disconnectRemoteAccess)))
	mux.Handle("GET /api/v1/files", s.requireSession(false, http.HandlerFunc(s.listFiles)))
	mux.Handle("GET /api/v1/files/trash", s.requireSession(false, http.HandlerFunc(s.listTrash)))
	mux.Handle("POST /api/v1/files/directories", s.requireSession(false, http.HandlerFunc(s.createDirectory)))
	mux.Handle("POST /api/v1/files/upload", s.requireSession(false, http.HandlerFunc(s.uploadFile)))
	mux.Handle("GET /api/v1/files/content", s.requireSession(false, http.HandlerFunc(s.downloadFile)))
	mux.Handle("POST /api/v1/files/operations", s.requireSession(false, http.HandlerFunc(s.fileOperation)))
	mux.HandleFunc("GET /api/v1/healthz", s.health)
	mux.Handle("/", s.webApp())

	h := s.httpsGate(securityHeaders(mux))
	listener := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Datilo listening on %s", addr)
	log.Printf("Initial setup is available over HTTP only on a trusted, isolated LAN. Normal access requires HTTPS.")
	if cert, key := os.Getenv("DATILO_TLS_CERT"), os.Getenv("DATILO_TLS_KEY"); cert != "" && key != "" {
		tlsAddr := env("DATILO_HTTPS_ADDR", ":8443")
		tlsServer := &http.Server{Addr: tlsAddr, Handler: h, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
		go func() {
			log.Printf("HTTPS listener on %s (TLS certificate configured)", tlsAddr)
			if err := tlsServer.ListenAndServeTLS(cert, key); !errors.Is(err, http.ErrServerClosed) {
				log.Fatalf("serve HTTPS: %v", err)
			}
		}()
	}
	if err := listener.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve HTTP: %v", err)
	}
}

func (s *server) secureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if r.Header.Get("X-Forwarded-Proto") != "https" {
		return false
	}
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	ip := net.ParseIP(remote)
	return ip != nil && s.trustedProxyIPs[ip.String()]
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY,
	username TEXT NOT NULL UNIQUE,
	email TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL CHECK (role IN ('admin', 'user')),
	disabled_at TEXT,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS instance_settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	csrf_token TEXT NOT NULL,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS audit_events (
	id INTEGER PRIMARY KEY,
	actor_id INTEGER,
	action TEXT NOT NULL,
	target TEXT NOT NULL,
	outcome TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS trash_entries (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	key TEXT NOT NULL,
	original_path TEXT NOT NULL,
	deleted_at TEXT NOT NULL,
	UNIQUE(user_id,key)
);`)
	if err != nil {
		return err
	}
	// This project is pre-release. Upgrade the original scaffold table in place.
	var disabledColumn int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('users') WHERE name='disabled_at'`).Scan(&disabledColumn); err != nil {
		return err
	}
	if disabledColumn == 0 {
		_, err = db.Exec(`ALTER TABLE users ADD COLUMN disabled_at TEXT`)
	}
	return err
}

func (s *server) setupStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.isBootstrapOpen() {
		if !s.dataMountReady() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"state": "storage-unavailable", "message": "The configured data directory is missing or unavailable. Check the persistent data mount."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"state": "setup-required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"state": "application-ready"})
}

func (s *server) createAdministrator(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.sameOrigin(r) {
		writeJSON(w, http.StatusForbidden, response{Error: "cross_origin_request"})
		return
	}
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeJSON(w, http.StatusUnsupportedMediaType, response{Error: "json_required"})
		return
	}
	if !s.isBootstrapOpen() {
		http.Error(w, "Secure connection required. Configure trusted HTTPS before using Datilo.", http.StatusUpgradeRequired)
		return
	}
	if !s.dataMountReady() {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "storage_unavailable"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	defer r.Body.Close()
	var input setupRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_request"})
		return
	}
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	address, addressErr := mail.ParseAddress(input.Email)
	if !usernamePattern.MatchString(input.Username) || addressErr != nil || address.Address != input.Email || len(input.Email) > 254 || len(input.Password) < 12 || len(input.Password) > 1024 {
		writeJSON(w, http.StatusUnprocessableEntity, response{Error: "invalid_fields"})
		return
	}
	if input.Language != "en" && input.Language != "pl" {
		input.Language = "en"
	}
	if input.Theme != "system" && input.Theme != "light" && input.Theme != "dark" {
		input.Theme = "system"
	}
	select {
	case s.hashing <- struct{}{}:
		defer func() { <-s.hashing }()
	default:
		writeJSON(w, http.StatusTooManyRequests, response{Error: "setup_busy"})
		return
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		log.Printf("password hash failed: %v", err)
		writeJSON(w, http.StatusInternalServerError, response{Error: "setup_failed"})
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "setup_failed"})
		return
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRowContext(r.Context(), `SELECT count(*) FROM users`).Scan(&count); err != nil || count != 0 {
		writeJSON(w, http.StatusConflict, response{Error: "setup_already_complete"})
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO users (username,email,password_hash,role,created_at) VALUES (?,?,?,'admin',?)`, input.Username, input.Email, hash, time.Now().UTC().Format(time.RFC3339)); err != nil {
		writeJSON(w, http.StatusConflict, response{Error: "setup_already_complete"})
		return
	}
	for key, value := range map[string]string{"language": input.Language, "theme": input.Theme} {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO instance_settings (key,value) VALUES (?,?)`, key, value); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Error: "setup_failed"})
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "setup_failed"})
		return
	}
	_, _ = s.db.ExecContext(r.Context(), `INSERT INTO audit_events (actor_id,action,target,outcome,created_at) VALUES (1,'setup.admin.create','admin','success',?)`, time.Now().UTC().Format(time.RFC3339))
	writeJSON(w, http.StatusCreated, map[string]string{"state": "administrator-created", "next": "https-required"})
}

func (s *server) httpsGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.secureRequest(r) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/v1/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		if s.isBootstrapOpen() && isBootstrapRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
		if r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUpgradeRequired)
			_, _ = io.WriteString(w, `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark"><title>Secure connection required · Datilo</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f5f6fa;color:#202538;font:16px/1.6 system-ui,sans-serif}.card{max-width:34rem;margin:1.5rem;padding:2.5rem;border:1px solid #e3e5ee;border-radius:1.25rem;background:white;box-shadow:0 20px 60px #25315b12}.icon{display:grid;place-items:center;width:3rem;height:3rem;border-radius:1rem;background:#efefff;color:#5257c9;font-size:1.5rem}h1{margin:1.5rem 0 .5rem;font-size:1.8rem;line-height:1.2}p{color:#626b7e}.brand{margin-top:2rem;color:#788094;font-size:.85rem}@media(prefers-color-scheme:dark){body{background:#171923;color:#f5f6fa}.card{background:#20232f;border-color:#343747}.icon{background:#30314c;color:#b9baff}p,.brand{color:#abb1c0}}</style><main class="card"><div class="icon" aria-hidden="true">🔒</div><h1>A secure connection is required</h1><p>Datilo protects your account and files with HTTPS. Open the secure address configured for this server, such as its Tailscale or Cloudflare Tunnel URL.</p><div class="brand">Datilo · Private by design</div></main></html>`)
			return
		}
		http.Error(w, "Secure connection required.", http.StatusUpgradeRequired)
	})
}

func isBootstrapRequest(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r.URL.Path == "/" || r.URL.Path == "/index.html" || r.URL.Path == "/favicon.ico" || strings.HasPrefix(r.URL.Path, "/assets/") || r.URL.Path == "/api/v1/setup/status" || r.URL.Path == "/api/v1/setup/connectors"
	}
	return r.Method == http.MethodPost && (r.URL.Path == "/api/v1/setup" || r.URL.Path == "/api/v1/setup/connectors/tailscale/login" || r.URL.Path == "/api/v1/setup/connectors/tailscale/serve" || r.URL.Path == "/api/v1/setup/connectors/cloudflare-tunnel")
}

func (s *server) isBootstrapOpen() bool {
	var count int
	return s.db.QueryRow(`SELECT count(*) FROM users`).Scan(&count) == nil && count == 0
}

func (s *server) dataMountReady() bool {
	info, err := os.Stat(s.dataRoot)
	return err == nil && info.IsDir()
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.db.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) webApp() http.Handler {
	files := http.FileServer(http.FS(s.frontend))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if f, err := s.frontend.Open(strings.TrimPrefix(r.URL.Path, "/")); err == nil {
			f.Close()
			files.ServeHTTP(w, r)
			return
		}
		r.URL.Path = "/"
		files.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", err
	}
	derived := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=2$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(derived)), nil
}

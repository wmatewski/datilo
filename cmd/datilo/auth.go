package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const sessionCookie = "datilo_session"
const sessionLifetime = 12 * time.Hour

type identity struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	CSRF     string `json:"csrf,omitempty"`
}

type identityKey struct{}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.secureRequest(r) {
		http.Error(w, "Secure connection required.", http.StatusUpgradeRequired)
		return
	}
	if !s.sameOrigin(r) || !isJSON(r) {
		writeJSON(w, http.StatusForbidden, response{Error: "invalid_request_origin"})
		return
	}
	if !s.allowLogin(r.RemoteAddr) {
		writeJSON(w, http.StatusTooManyRequests, response{Error: "login_throttled"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	defer r.Body.Close()
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_request"})
		return
	}
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	if !usernamePattern.MatchString(input.Username) || len(input.Password) > 1024 {
		writeJSON(w, http.StatusUnauthorized, response{Error: "invalid_credentials"})
		return
	}
	var user identity
	var passwordHash string
	var disabled sql.NullString
	err := s.db.QueryRowContext(r.Context(), `SELECT id,username,role,password_hash,disabled_at FROM users WHERE username=?`, input.Username).Scan(&user.ID, &user.Username, &user.Role, &passwordHash, &disabled)
	if err != nil || disabled.Valid || !verifyPassword(passwordHash, input.Password) {
		writeJSON(w, http.StatusUnauthorized, response{Error: "invalid_credentials"})
		return
	}
	token, err := randomToken(32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "login_failed"})
		return
	}
	csrf, err := randomToken(32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "login_failed"})
		return
	}
	tokenHash := sha256.Sum256([]byte(token))
	created := time.Now().UTC()
	expires := created.Add(sessionLifetime)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "login_failed"})
		return
	}
	defer tx.Rollback()
	if oldCookie, err := r.Cookie(sessionCookie); err == nil && oldCookie.Value != "" {
		oldHash := sha256.Sum256([]byte(oldCookie.Value))
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash=?`, fmt.Sprintf("%x", oldHash)); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Error: "login_failed"})
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO sessions (token_hash,csrf_token,user_id,created_at,expires_at) VALUES (?,?,?,?,?)`, fmt.Sprintf("%x", tokenHash), csrf, user.ID, created.Format(time.RFC3339), expires.Format(time.RFC3339)); err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "login_failed"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "login_failed"})
		return
	}
	s.audit(r.Context(), user.ID, "auth.login", "user", "success")
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", Expires: expires, MaxAge: int(sessionLifetime.Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	user.CSRF = csrf
	writeJSON(w, http.StatusOK, user)
}

func (s *server) requireSession(admin bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !s.secureRequest(r) {
			http.Error(w, "Secure connection required.", http.StatusUpgradeRequired)
			return
		}
		cookie, err := r.Cookie(sessionCookie)
		if err != nil || cookie.Value == "" {
			writeJSON(w, http.StatusUnauthorized, response{Error: "authentication_required"})
			return
		}
		hash := sha256.Sum256([]byte(cookie.Value))
		var user identity
		var csrf, expires string
		var disabled sql.NullString
		err = s.db.QueryRowContext(r.Context(), `SELECT u.id,u.username,u.role,u.disabled_at,s.csrf_token,s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, fmt.Sprintf("%x", hash)).Scan(&user.ID, &user.Username, &user.Role, &disabled, &csrf, &expires)
		if err != nil || disabled.Valid {
			writeJSON(w, http.StatusUnauthorized, response{Error: "authentication_required"})
			return
		}
		expiresAt, err := time.Parse(time.RFC3339, expires)
		if err != nil || time.Now().UTC().After(expiresAt) {
			_, _ = s.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash=?`, fmt.Sprintf("%x", hash))
			writeJSON(w, http.StatusUnauthorized, response{Error: "session_expired"})
			return
		}
		if admin && user.Role != "admin" {
			writeJSON(w, http.StatusForbidden, response{Error: "administrator_required"})
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !s.sameOrigin(r) || !hmac.Equal([]byte(r.Header.Get("X-CSRF-Token")), []byte(csrf)) {
				writeJSON(w, http.StatusForbidden, response{Error: "csrf_failed"})
				return
			}
		}
		user.CSRF = csrf
		ctx := context.WithValue(r.Context(), identityKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *server) sessionStatus(w http.ResponseWriter, r *http.Request) {
	user := currentIdentity(r)
	writeJSON(w, http.StatusOK, user)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		hash := sha256.Sum256([]byte(cookie.Value))
		_, _ = s.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash=?`, fmt.Sprintf("%x", hash))
	}
	user := currentIdentity(r)
	s.audit(r.Context(), user.ID, "auth.logout", "user", "success")
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `SELECT id,username,email,role,disabled_at,created_at FROM users ORDER BY id`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "user_list_failed"})
		return
	}
	defer rows.Close()
	type userView struct {
		ID         int64  `json:"id"`
		Username   string `json:"username"`
		Email      string `json:"email"`
		Role       string `json:"role"`
		DisabledAt string `json:"disabledAt,omitempty"`
		CreatedAt  string `json:"createdAt"`
	}
	users := []userView{}
	for rows.Next() {
		var user userView
		var disabled sql.NullString
		if err := rows.Scan(&user.ID, &user.Username, &user.Email, &user.Role, &disabled, &user.CreatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Error: "user_list_failed"})
			return
		}
		if disabled.Valid {
			user.DisabledAt = disabled.String
		}
		users = append(users, user)
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	defer r.Body.Close()
	var input struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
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
	if input.Role != "user" && input.Role != "admin" {
		input.Role = "user"
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "user_create_failed"})
		return
	}
	result, err := s.db.ExecContext(r.Context(), `INSERT INTO users (username,email,password_hash,role,created_at) VALUES (?,?,?,?,?)`, input.Username, input.Email, hash, input.Role, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		writeJSON(w, http.StatusConflict, response{Error: "user_already_exists"})
		return
	}
	id, _ := result.LastInsertId()
	current := currentIdentity(r)
	s.audit(r.Context(), current.ID, "admin.user.create", fmt.Sprintf("user:%d", id), "success")
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "username": input.Username, "email": input.Email, "role": input.Role})
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_user_id"})
		return
	}
	var input struct {
		Disabled *bool `json:"disabled"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&input) != nil || input.Disabled == nil {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_request"})
		return
	}
	current := currentIdentity(r)
	if id == current.ID && *input.Disabled {
		writeJSON(w, http.StatusUnprocessableEntity, response{Error: "cannot_disable_current_user"})
		return
	}
	var disabledAt any
	if *input.Disabled {
		disabledAt = time.Now().UTC().Format(time.RFC3339)
	}
	result, err := s.db.ExecContext(r.Context(), `UPDATE users SET disabled_at=? WHERE id=?`, disabledAt, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "user_update_failed"})
		return
	}
	changed, _ := result.RowsAffected()
	if changed == 0 {
		writeJSON(w, http.StatusNotFound, response{Error: "user_not_found"})
		return
	}
	if *input.Disabled {
		_, _ = s.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id=?`, id)
	}
	s.audit(r.Context(), current.ID, "admin.user.update", fmt.Sprintf("user:%d", id), "success")
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "disabled": *input.Disabled})
}

func (s *server) audit(ctx context.Context, actor int64, action, target, outcome string) {
	_, _ = s.db.ExecContext(ctx, `INSERT INTO audit_events (actor_id,action,target,outcome,created_at) VALUES (?,?,?,?,?)`, actor, action, target, outcome, time.Now().UTC().Format(time.RFC3339))
}

func (s *server) allowLogin(remote string) bool {
	if host, _, err := net.SplitHostPort(remote); err == nil {
		remote = host
	}
	cutoff := time.Now().Add(-15 * time.Minute)
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	attempts := s.logins[remote][:0]
	for _, attempt := range s.logins[remote] {
		if attempt.After(cutoff) {
			attempts = append(attempts, attempt)
		}
	}
	if len(attempts) >= 8 {
		s.logins[remote] = attempts
		return false
	}
	s.logins[remote] = append(attempts, time.Now())
	return true
}

func (s *server) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || !strings.EqualFold(parsed.Host, r.Host) {
		return false
	}
	if s.secureRequest(r) {
		return parsed.Scheme == "https"
	}
	return parsed.Scheme == "http"
}

func isJSON(r *http.Request) bool {
	return strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json")
}

func currentIdentity(r *http.Request) identity {
	user, _ := r.Context().Value(identityKey{}).(identity)
	return user
}

func randomToken(size int) (string, error) {
	value := make([]byte, size)
	if _, err := io.ReadFull(rand.Reader, value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}
	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil || memory < 8*1024 || memory > 256*1024 || iterations < 1 || iterations > 10 || parallelism < 1 || parallelism > 8 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) < 16 || len(expected) > 64 {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expected)))
	return hmac.Equal(actual, expected)
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxUploadBytes = 100 << 20

type fileEntry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Directory bool   `json:"directory"`
	Size      int64  `json:"size"`
	Modified  string `json:"modifiedAt"`
}

func (s *server) openUserRoot(userID int64) (*os.Root, error) {
	root, err := os.OpenRoot(s.dataRoot)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	userName := strconv.FormatInt(userID, 10)
	info, err := root.Lstat(userName)
	if errors.Is(err, os.ErrNotExist) {
		if err := root.Mkdir(userName, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, err = root.Lstat(userName)
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("user storage namespace is unavailable")
	}
	userRoot, err := root.OpenRoot(userName)
	if err != nil {
		return nil, err
	}
	trashInfo, err := userRoot.Lstat(".datilo-trash")
	if errors.Is(err, os.ErrNotExist) {
		if err := userRoot.Mkdir(".datilo-trash", 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			userRoot.Close()
			return nil, err
		}
		trashInfo, err = userRoot.Lstat(".datilo-trash")
	}
	if err != nil || !trashInfo.IsDir() || trashInfo.Mode()&os.ModeSymlink != 0 {
		userRoot.Close()
		return nil, fmt.Errorf("trash storage is unavailable")
	}
	return userRoot, nil
}

func cleanRelativePath(value string) (string, error) {
	if value == "" || value == "." {
		return ".", nil
	}
	if strings.ContainsAny(value, "\\\x00") || strings.HasPrefix(value, "/") {
		return "", fmt.Errorf("invalid path")
	}
	cleaned := path.Clean(value)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned != value {
		return "", fmt.Errorf("invalid path")
	}
	for _, part := range strings.Split(cleaned, "/") {
		if part == "." || part == ".." || strings.HasPrefix(part, ".datilo-") {
			return "", fmt.Errorf("invalid path")
		}
	}
	return cleaned, nil
}

func validLeaf(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 255 && !strings.ContainsAny(name, "/\\\x00") && !strings.HasPrefix(name, ".datilo-")
}

func (s *server) listFiles(w http.ResponseWriter, r *http.Request) {
	directory, err := cleanRelativePath(r.URL.Query().Get("path"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_path"})
		return
	}
	root, err := s.openUserRoot(currentIdentity(r).ID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "storage_unavailable"})
		return
	}
	defer root.Close()
	dir, err := root.Open(directory)
	if err != nil {
		writeJSON(w, http.StatusNotFound, response{Error: "directory_not_found"})
		return
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "directory_read_failed"})
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
	})
	result := make([]fileEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".datilo-") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		fullPath := name
		if directory != "." {
			fullPath = path.Join(directory, name)
		}
		result = append(result, fileEntry{Name: name, Path: fullPath, Directory: info.IsDir(), Size: info.Size(), Modified: info.ModTime().UTC().Format(time.RFC3339)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": directory, "entries": result})
}

func (s *server) createDirectory(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, 8<<10, &input) || !validLeaf(input.Name) {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_request"})
		return
	}
	directory, err := cleanRelativePath(input.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_path"})
		return
	}
	root, err := s.openUserRoot(currentIdentity(r).ID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "storage_unavailable"})
		return
	}
	defer root.Close()
	parent := directory
	if parent == "." {
		parent = ""
	}
	newPath := path.Join(parent, input.Name)
	if err := root.Mkdir(newPath, 0o750); err != nil {
		if errors.Is(err, os.ErrExist) {
			writeJSON(w, http.StatusConflict, response{Error: "name_already_exists"})
		} else {
			writeJSON(w, http.StatusInternalServerError, response{Error: "directory_create_failed"})
		}
		return
	}
	user := currentIdentity(r)
	s.audit(r.Context(), user.ID, "file.directory.create", newPath, "success")
	writeJSON(w, http.StatusCreated, map[string]string{"path": newPath})
}

func (s *server) uploadFile(w http.ResponseWriter, r *http.Request) {
	directory, err := cleanRelativePath(r.URL.Query().Get("path"))
	name := r.URL.Query().Get("name")
	if err != nil || !validLeaf(name) {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_upload_target"})
		return
	}
	root, err := s.openUserRoot(currentIdentity(r).ID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "storage_unavailable"})
		return
	}
	defer root.Close()
	destination := path.Join(directory, name)
	if _, err := root.Stat(destination); err == nil {
		writeJSON(w, http.StatusConflict, response{Error: "name_already_exists"})
		return
	}
	token, err := randomToken(16)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "upload_failed"})
		return
	}
	temporary := ".datilo-upload-" + token
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "upload_failed"})
		return
	}
	limited := http.MaxBytesReader(w, r.Body, maxUploadBytes)
	defer limited.Close()
	written, copyErr := io.Copy(file, limited)
	if copyErr == nil {
		copyErr = file.Sync()
	}
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		_ = root.Remove(temporary)
		var tooLarge *http.MaxBytesError
		if errors.As(copyErr, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, response{Error: "upload_too_large"})
		} else {
			writeJSON(w, http.StatusInternalServerError, response{Error: "upload_failed"})
		}
		return
	}
	if err := root.Link(temporary, destination); err != nil {
		_ = root.Remove(temporary)
		if errors.Is(err, os.ErrExist) {
			writeJSON(w, http.StatusConflict, response{Error: "name_already_exists"})
		} else {
			writeJSON(w, http.StatusInternalServerError, response{Error: "upload_finalize_failed"})
		}
		return
	}
	_ = root.Remove(temporary)
	user := currentIdentity(r)
	s.audit(r.Context(), user.ID, "file.upload", destination, "success")
	writeJSON(w, http.StatusCreated, map[string]any{"path": destination, "size": written})
}

func (s *server) downloadFile(w http.ResponseWriter, r *http.Request) {
	filePath, err := cleanRelativePath(r.URL.Query().Get("path"))
	if err != nil || filePath == "." {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_path"})
		return
	}
	root, err := s.openUserRoot(currentIdentity(r).ID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "storage_unavailable"})
		return
	}
	defer root.Close()
	file, err := root.Open(filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `attachment; filename="download"`)
	http.ServeContent(w, r, "download", info.ModTime(), file)
}

func (s *server) fileOperation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Action      string `json:"action"`
		Source      string `json:"source"`
		Destination string `json:"destination"`
		Name        string `json:"name"`
		TrashID     int64  `json:"trashId"`
	}
	if !decodeJSON(w, r, 8<<10, &input) {
		writeJSON(w, http.StatusBadRequest, response{Error: "invalid_request"})
		return
	}
	root, err := s.openUserRoot(currentIdentity(r).ID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{Error: "storage_unavailable"})
		return
	}
	defer root.Close()
	user := currentIdentity(r)
	switch input.Action {
	case "rename":
		source, sourceErr := cleanRelativePath(input.Source)
		if sourceErr != nil || source == "." || !validLeaf(input.Name) {
			writeJSON(w, http.StatusBadRequest, response{Error: "invalid_operation"})
			return
		}
		destination := path.Join(path.Dir(source), input.Name)
		if path.Dir(source) == "." {
			destination = input.Name
		}
		if _, err := root.Lstat(destination); err == nil {
			writeJSON(w, http.StatusConflict, response{Error: "name_already_exists"})
			return
		}
		if err := root.Rename(source, destination); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Error: "rename_failed"})
			return
		}
		s.audit(r.Context(), user.ID, "file.rename", source, "success")
		writeJSON(w, http.StatusOK, map[string]string{"path": destination})
	case "move":
		source, sourceErr := cleanRelativePath(input.Source)
		destination, destinationErr := cleanRelativePath(input.Destination)
		if sourceErr != nil || destinationErr != nil || source == "." || destination == "." || source == destination || strings.HasPrefix(destination, source+"/") {
			writeJSON(w, http.StatusBadRequest, response{Error: "invalid_operation"})
			return
		}
		if _, err := root.Lstat(destination); err == nil {
			writeJSON(w, http.StatusConflict, response{Error: "name_already_exists"})
			return
		}
		if err := root.Rename(source, destination); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Error: "move_failed"})
			return
		}
		s.audit(r.Context(), user.ID, "file.move", source, "success")
		writeJSON(w, http.StatusOK, map[string]string{"path": destination})
	case "trash":
		source, sourceErr := cleanRelativePath(input.Source)
		if sourceErr != nil || source == "." {
			writeJSON(w, http.StatusBadRequest, response{Error: "invalid_operation"})
			return
		}
		key, err := randomToken(18)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Error: "trash_failed"})
			return
		}
		result, err := s.db.ExecContext(r.Context(), `INSERT INTO trash_entries (user_id,key,original_path,deleted_at) VALUES (?,?,?,?)`, user.ID, key, source, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Error: "trash_failed"})
			return
		}
		trashID, _ := result.LastInsertId()
		if err := root.Rename(source, path.Join(".datilo-trash", key)); err != nil {
			_, _ = s.db.ExecContext(r.Context(), `DELETE FROM trash_entries WHERE id=?`, trashID)
			writeJSON(w, http.StatusInternalServerError, response{Error: "trash_failed"})
			return
		}
		s.audit(r.Context(), user.ID, "file.trash", source, "success")
		writeJSON(w, http.StatusOK, map[string]any{"trashId": trashID})
	case "restore":
		var key, original string
		if err := s.db.QueryRowContext(r.Context(), `SELECT key,original_path FROM trash_entries WHERE id=? AND user_id=?`, input.TrashID, user.ID).Scan(&key, &original); err != nil {
			writeJSON(w, http.StatusNotFound, response{Error: "trash_entry_not_found"})
			return
		}
		if _, err := root.Lstat(original); err == nil {
			writeJSON(w, http.StatusConflict, response{Error: "restore_target_exists"})
			return
		}
		if err := root.Rename(path.Join(".datilo-trash", key), original); err != nil {
			writeJSON(w, http.StatusInternalServerError, response{Error: "restore_failed"})
			return
		}
		_, _ = s.db.ExecContext(r.Context(), `DELETE FROM trash_entries WHERE id=? AND user_id=?`, input.TrashID, user.ID)
		s.audit(r.Context(), user.ID, "file.restore", original, "success")
		writeJSON(w, http.StatusOK, map[string]string{"path": original})
	default:
		writeJSON(w, http.StatusBadRequest, response{Error: "unsupported_operation"})
	}
}

func (s *server) listTrash(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `SELECT id,original_path,deleted_at FROM trash_entries WHERE user_id=? ORDER BY deleted_at DESC`, currentIdentity(r).ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, response{Error: "trash_list_failed"})
		return
	}
	defer rows.Close()
	type item struct {
		ID        int64  `json:"id"`
		Path      string `json:"path"`
		DeletedAt string `json:"deletedAt"`
	}
	items := []item{}
	for rows.Next() {
		var value item
		if rows.Scan(&value.ID, &value.Path, &value.DeletedAt) == nil {
			items = append(items, value)
		}
	}
	writeJSON(w, http.StatusOK, items)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, max int64, target any) bool {
	if !isJSON(r) {
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, max)
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(target) == nil
}

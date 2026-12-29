package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"media-viewer/internal/database"
	"media-viewer/internal/logging"
)

// HiddenItemsRequest names the files and folders to hide or unhide.
type HiddenItemsRequest struct {
	Paths []string `json:"paths"`
}

// maxHiddenPaths caps one hide or unhide request.
const maxHiddenPaths = 10000

// ShowHiddenMiddleware includes hidden items in browsing results for requests
// that carry showHidden=true.
func ShowHiddenMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("showHidden") == "true" {
			r = r.WithContext(database.WithHidden(r.Context()))
		}
		next.ServeHTTP(w, r)
	})
}

// HideItems hides files and folders from browsing.
func (h *Handlers) HideItems(w http.ResponseWriter, r *http.Request) {
	h.setHidden(w, r, h.db.HideItems)
}

// UnhideItems makes hidden files and folders visible again.
func (h *Handlers) UnhideItems(w http.ResponseWriter, r *http.Request) {
	h.setHidden(w, r, h.db.UnhideItems)
}

func (h *Handlers) setHidden(w http.ResponseWriter, r *http.Request, apply func(context.Context, []string) error) {
	var req HiddenItemsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	paths := slices.DeleteFunc(req.Paths, func(p string) bool { return strings.Trim(p, "/.") == "" })
	if len(paths) == 0 || len(paths) > maxHiddenPaths {
		http.Error(w, "Between 1 and 10000 paths are required", http.StatusBadRequest)
		return
	}

	if err := apply(r.Context(), paths); err != nil {
		logging.Error("Failed to update hidden items: %v", err)
		http.Error(w, "Failed to update hidden items", http.StatusInternalServerError)
		return
	}

	if h.thumbGen.IsEnabled() {
		for _, dir := range hiddenThumbnailDirs(h.mediaDir, paths) {
			if err := h.thumbGen.InvalidateThumbnail(dir); err != nil {
				logging.Warn("Failed to invalidate thumbnail for %s: %v", dir, err)
			}
		}
	}

	writeJSONStatus(w, "ok")
}

// hiddenThumbnailDirs returns the folders whose thumbnails may include one of
// paths: every ancestor inside the media directory.
func hiddenThumbnailDirs(mediaDir string, paths []string) []string {
	var dirs []string
	for _, p := range paths {
		for dir := path.Dir(strings.Trim(p, "/")); dir != "." && dir != "/"; dir = path.Dir(dir) {
			full := filepath.Join(mediaDir, dir)
			if isSubPath(mediaDir, full) {
				dirs = append(dirs, full)
			}
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

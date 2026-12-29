package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"media-viewer/internal/database"
)

func setupHiddenHandlerTest(t *testing.T) *Handlers {
	t.Helper()
	h, _ := setupCollectionsHandlerTest(t)

	ctx := context.Background()
	batch, err := h.db.BeginBatch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var upsertErr error
	for _, f := range []database.MediaFile{
		{Name: "trips", Path: "trips", Type: database.FileTypeFolder},
		{Name: "a.jpg", Path: "trips/a.jpg", ParentPath: "trips", Type: database.FileTypeImage},
		{Name: "b.jpg", Path: "trips/b.jpg", ParentPath: "trips", Type: database.FileTypeImage},
	} {
		f.ModTime = time.Now()
		if err := batch.UpsertFile(ctx, &f); err != nil {
			upsertErr = err
		}
	}
	if err := h.db.EndBatch(batch, upsertErr); err != nil {
		t.Fatal(err)
	}
	return h
}

func hiddenRequest(handler http.HandlerFunc, method, url, body string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	ShowHiddenMiddleware(handler).ServeHTTP(w, req)
	return w
}

func listTrips(t *testing.T, h *Handlers, query string) (items []database.MediaFile, etag string) {
	t.Helper()
	w := hiddenRequest(h.ListFiles, http.MethodGet, "/api/files?path=trips"+query, "")
	if w.Code != http.StatusOK {
		t.Fatalf("ListFiles: %d %s", w.Code, w.Body)
	}
	var listing database.DirectoryListing
	if err := json.Unmarshal(w.Body.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	return listing.Items, w.Header().Get("ETag")
}

func TestHideAndUnhideItems(t *testing.T) {
	h := setupHiddenHandlerTest(t)

	w := hiddenRequest(h.HideItems, http.MethodPost, "/api/hidden", `{"paths":["trips/a.jpg"]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("HideItems: %d %s", w.Code, w.Body)
	}
	if items, _ := listTrips(t, h, ""); len(items) != 1 || items[0].Path != "trips/b.jpg" {
		t.Errorf("after hide: %+v", items)
	}

	items, _ := listTrips(t, h, "&showHidden=true")
	if len(items) != 2 || !items[0].Hidden || items[1].Hidden {
		t.Errorf("showHidden: %+v", items)
	}

	w = hiddenRequest(h.UnhideItems, http.MethodDelete, "/api/hidden", `{"paths":["trips/a.jpg"]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("UnhideItems: %d %s", w.Code, w.Body)
	}
	if items, _ := listTrips(t, h, ""); len(items) != 2 {
		t.Errorf("after unhide: %+v", items)
	}
}

func TestHiddenHandlersRejectBadRequests(t *testing.T) {
	h := setupHiddenHandlerTest(t)

	for _, body := range []string{"", "{", `{}`, `{"paths":[]}`, `{"paths":["", "/"]}`} {
		for name, handler := range map[string]http.HandlerFunc{"hide": h.HideItems, "unhide": h.UnhideItems} {
			w := hiddenRequest(handler, http.MethodPost, "/api/hidden", body)
			if w.Code != http.StatusBadRequest {
				t.Errorf("%s %q: got %d, want 400", name, body, w.Code)
			}
		}
	}
}

// A browser must not be told its cached listing is current after hidden state
// changes, even though the items themselves are the same.
func TestHiddenStateChangesListingETag(t *testing.T) {
	h := setupHiddenHandlerTest(t)

	_, before := listTrips(t, h, "&showHidden=true")
	hiddenRequest(h.HideItems, http.MethodPost, "/api/hidden", `{"paths":["trips/a.jpg"]}`)
	_, after := listTrips(t, h, "&showHidden=true")

	if before == after {
		t.Errorf("ETag unchanged after hiding: %s", before)
	}
}

// Folder thumbnails are built from their contents, so they must be rebuilt.
func TestHidingInvalidatesAncestorFolderThumbnails(t *testing.T) {
	mediaDir := t.TempDir()

	got := hiddenThumbnailDirs(mediaDir, []string{"trips/2024/a.jpg", "trips/b.jpg", "c.jpg"})
	want := []string{filepath.Join(mediaDir, "trips"), filepath.Join(mediaDir, "trips", "2024")}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %v, want %v", got, want)
	}

	// Traversal never reaches outside the media directory.
	if got := hiddenThumbnailDirs(mediaDir, []string{"../../etc/passwd"}); len(got) != 0 {
		t.Errorf("traversal: %v", got)
	}
}

// Swapping which file is hidden keeps the count, types and times the same.
func TestSwappingHiddenFileChangesListingETag(t *testing.T) {
	h := setupHiddenHandlerTest(t)

	hiddenRequest(h.HideItems, http.MethodPost, "/api/hidden", `{"paths":["trips/a.jpg"]}`)
	_, before := listTrips(t, h, "")
	hiddenRequest(h.UnhideItems, http.MethodDelete, "/api/hidden", `{"paths":["trips/a.jpg"]}`)
	hiddenRequest(h.HideItems, http.MethodPost, "/api/hidden", `{"paths":["trips/b.jpg"]}`)
	_, after := listTrips(t, h, "")

	if before == after {
		t.Errorf("ETag unchanged although the listing differs: %s", before)
	}
}

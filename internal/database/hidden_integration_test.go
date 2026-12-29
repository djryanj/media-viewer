package database

import (
	"context"
	"sort"
	"strings"
	"testing"
	"time"
)

// seedHiddenTestLibrary creates:
//
//	photos/            a.jpg, b.jpg, list.wpl
//	photos/private/    c.jpg, deep/d.jpg
//	photos2/           e.jpg   (shares the "photos" prefix on purpose)
func seedHiddenTestLibrary(t *testing.T, db *Database) {
	t.Helper()

	file := func(path string, kind FileType) MediaFile {
		parent, name := "", path
		if i := strings.LastIndex(path, "/"); i >= 0 {
			parent, name = path[:i], path[i+1:]
		}
		return MediaFile{Name: name, Path: path, ParentPath: parent, Type: kind, ModTime: time.Now()}
	}

	seedCollectionTestFiles(t, db, []MediaFile{
		file("photos", FileTypeFolder),
		file("photos/a.jpg", FileTypeImage),
		file("photos/b.jpg", FileTypeImage),
		file("photos/list.wpl", FileTypePlaylist),
		file("photos/private", FileTypeFolder),
		file("photos/private/c.jpg", FileTypeImage),
		file("photos/private/deep", FileTypeFolder),
		file("photos/private/deep/d.jpg", FileTypeImage),
		file("photos2", FileTypeFolder),
		file("photos2/e.jpg", FileTypeImage),
	})

	for _, path := range []string{
		"photos/a.jpg", "photos/b.jpg", "photos/private/c.jpg", "photos/private/deep/d.jpg", "photos2/e.jpg",
	} {
		if err := db.AddTagToFile(context.Background(), path, "trip"); err != nil {
			t.Fatalf("AddTagToFile: %v", err)
		}
	}
}

func setupHiddenTest(t *testing.T) *Database {
	t.Helper()
	db, _ := setupTestDB(t)
	t.Cleanup(func() { _ = db.Close() })
	seedHiddenTestLibrary(t, db)
	return db
}

func hide(t *testing.T, db *Database, paths ...string) {
	t.Helper()
	if err := db.HideItems(context.Background(), paths); err != nil {
		t.Fatalf("HideItems: %v", err)
	}
}

func sortedPaths(items []MediaFile) string {
	paths := make([]string, 0, len(items))
	for i := range items {
		paths = append(paths, items[i].Path)
	}
	sort.Strings(paths)
	return strings.Join(paths, " ")
}

func assertPaths(t *testing.T, what string, items []MediaFile, want string) {
	t.Helper()
	if got := sortedPaths(items); got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func TestIntegrationHiddenItemsLeaveDirectoryListings(t *testing.T) {
	db := setupHiddenTest(t)
	ctx := context.Background()
	hide(t, db, "photos/a.jpg", "photos/private")

	listing, err := db.ListDirectory(ctx, ListOptions{Path: "photos"})
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "listing", listing.Items, "photos/b.jpg photos/list.wpl")
	if listing.TotalItems != 2 {
		t.Errorf("TotalItems = %d, want 2", listing.TotalItems)
	}

	filtered, err := db.ListDirectory(ctx, ListOptions{Path: "photos", FilterType: "image"})
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "filtered listing", filtered.Items, "photos/b.jpg")
	if filtered.TotalItems != 1 {
		t.Errorf("filtered TotalItems = %d, want 1", filtered.TotalItems)
	}

	root, err := db.ListDirectory(ctx, ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range root.Items {
		if item.Path == "photos" && item.ItemCount != 2 {
			t.Errorf("photos ItemCount = %d, want 2", item.ItemCount)
		}
	}

	summary, err := db.GetDirectorySummary(ctx, "photos", SortByName, SortAsc)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 2 {
		t.Errorf("summary Total = %d, want 2", summary.Total)
	}
}

func TestIntegrationHiddenFolderHidesEverythingInside(t *testing.T) {
	db := setupHiddenTest(t)
	ctx := context.Background()
	hide(t, db, "photos")

	root, err := db.ListDirectory(ctx, ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// photos2 only shares a name prefix and must stay.
	assertPaths(t, "root", root.Items, "photos2")

	inside, err := db.ListDirectory(ctx, ListOptions{Path: "photos/private/deep"})
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "nested", inside.Items, "")

	playlists, err := db.GetAllPlaylists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "playlists", playlists, "")
}

func TestIntegrationHiddenItemsLeaveMediaSearchAndTags(t *testing.T) {
	db := setupHiddenTest(t)
	ctx := context.Background()
	hide(t, db, "photos/a.jpg", "photos/private")

	media, err := db.GetMediaInDirectory(ctx, "photos", SortByName, SortAsc)
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "media", media, "photos/b.jpg")

	paged, total, err := db.GetMediaInDirectoryPaged(ctx, "photos", SortByName, SortAsc, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "paged media", paged, "photos/b.jpg")
	if total != 1 {
		t.Errorf("paged total = %d, want 1", total)
	}

	// "photos2" only shares a name prefix with "photos" and must stay.
	for query, want := range map[string]string{
		"photos":          "photos photos/b.jpg photos/list.wpl photos2 photos2/e.jpg",
		"tag:trip":        "photos/b.jpg photos2/e.jpg",
		"trip":            "photos/b.jpg photos2/e.jpg",
		"private":         "",
		"tag:trip -tag:x": "photos/b.jpg photos2/e.jpg",
	} {
		result, err := db.Search(ctx, SearchOptions{Query: query, PageSize: 50})
		if err != nil {
			t.Fatalf("Search(%q): %v", query, err)
		}
		assertPaths(t, "search "+query, result.Items, want)
		if result.TotalItems != len(result.Items) {
			t.Errorf("search %q TotalItems = %d, want %d", query, result.TotalItems, len(result.Items))
		}
	}

	byTag, err := db.GetFilesByTag(ctx, "trip", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "by tag", byTag.Items, "photos/b.jpg photos2/e.jpg")
	if byTag.TotalItems != 2 {
		t.Errorf("by tag TotalItems = %d, want 2", byTag.TotalItems)
	}

	suggestions, err := db.SearchSuggestions(ctx, "c.jpg", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range suggestions {
		if s.Path == "photos/private/c.jpg" {
			t.Errorf("suggestions include hidden file: %+v", s)
		}
	}
}

func TestIntegrationShowHiddenReturnsAndMarksHiddenItems(t *testing.T) {
	db := setupHiddenTest(t)
	hide(t, db, "photos/a.jpg", "photos/private")
	ctx := WithHidden(context.Background())

	listing, err := db.ListDirectory(ctx, ListOptions{Path: "photos"})
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "listing", listing.Items, "photos/a.jpg photos/b.jpg photos/list.wpl photos/private")
	if listing.TotalItems != 4 {
		t.Errorf("TotalItems = %d, want 4", listing.TotalItems)
	}
	for _, item := range listing.Items {
		want := item.Path == "photos/a.jpg" || item.Path == "photos/private"
		if item.Hidden != want || item.HiddenInherited {
			t.Errorf("%s: hidden=%v inherited=%v", item.Path, item.Hidden, item.HiddenInherited)
		}
	}

	inside, err := db.ListDirectory(ctx, ListOptions{Path: "photos/private"})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range inside.Items {
		if !item.Hidden || !item.HiddenInherited {
			t.Errorf("%s: hidden=%v inherited=%v, want both", item.Path, item.Hidden, item.HiddenInherited)
		}
	}

	result, err := db.Search(ctx, SearchOptions{Query: "tag:trip", PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalItems != 5 {
		t.Errorf("search TotalItems = %d, want 5", result.TotalItems)
	}
}

func TestIntegrationUnhideAndPathNormalisation(t *testing.T) {
	db := setupHiddenTest(t)
	ctx := context.Background()

	// Surrounding slashes are trimmed, repeats ignored, and the root is never hidden.
	hide(t, db, "/photos/a.jpg/", "photos/a.jpg", "", "/", ".")
	listing, err := db.ListDirectory(ctx, ListOptions{Path: "photos"})
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "listing", listing.Items, "photos/b.jpg photos/list.wpl photos/private")

	if err := db.UnhideItems(ctx, []string{"photos/a.jpg"}); err != nil {
		t.Fatal(err)
	}
	listing, err = db.ListDirectory(ctx, ListOptions{Path: "photos"})
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "after unhide", listing.Items, "photos/a.jpg photos/b.jpg photos/list.wpl photos/private")
}

func TestIntegrationHiddenItemsAndFolderThumbnailSources(t *testing.T) {
	db := setupHiddenTest(t)
	ctx := context.Background()
	hide(t, db, "photos/a.jpg", "photos/private")

	files, err := db.GetMediaFilesInFolder(ctx, "photos", 10)
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "thumbnail files", files, "photos/b.jpg")

	subfolders, err := db.GetSubfolders(ctx, "photos")
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "thumbnail subfolders", subfolders, "")

	// A hidden folder keeps its own thumbnail for when hidden items are shown.
	files, err = db.GetMediaFilesInFolder(ctx, "photos/private", 10)
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "hidden folder's own files", files, "photos/private/c.jpg")
}

func TestIntegrationHiddenItemsStayInFavoritesAndCollections(t *testing.T) {
	db := setupHiddenTest(t)
	ctx := context.Background()
	if err := db.AddFavorite(ctx, "photos/a.jpg", "a.jpg", FileTypeImage); err != nil {
		t.Fatal(err)
	}
	collection, err := db.CreateCollection(ctx, "Trip", []string{"photos/a.jpg"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hide(t, db, "photos/a.jpg")

	favorites, err := db.GetFavorites(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "favorites", favorites, "photos/a.jpg")

	items, err := db.GetCollectionItems(ctx, collection.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertPaths(t, "collection", items, "photos/a.jpg")
}

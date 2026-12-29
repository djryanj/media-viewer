package database

import (
	"time"

	"media-viewer/internal/mediatypes"
)

// FileType re-exported for convenience
type FileType = mediatypes.FileType

// Re-exported FileType constants from mediatypes package for convenience.
// These allow consumers of the database package to use FileType constants
// without importing mediatypes directly.
const (
	// FileTypeFolder represents a directory.
	FileTypeFolder = mediatypes.FileTypeFolder
	// FileTypeImage represents an image file.
	FileTypeImage = mediatypes.FileTypeImage
	// FileTypeVideo represents a video file.
	FileTypeVideo = mediatypes.FileTypeVideo
	// FileTypePlaylist represents a playlist file.
	FileTypePlaylist = mediatypes.FileTypePlaylist
	// FileTypeOther represents an unknown or unsupported file type.
	FileTypeOther = mediatypes.FileTypeOther
)

// MediaFile represents a file or folder in the media library.
type MediaFile struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	ParentPath   string    `json:"parentPath"`
	Type         FileType  `json:"type"`
	Size         int64     `json:"size"`
	ModTime      time.Time `json:"modTime"`
	MimeType     string    `json:"mimeType,omitempty"`
	ThumbnailURL string    `json:"thumbnailUrl,omitempty"`
	ItemCount    int       `json:"itemCount,omitempty"`
	FileHash     string    `json:"-"`
	IsFavorite   bool      `json:"isFavorite,omitempty"`
	Tags         []string  `json:"tags,omitempty"`
	// Hidden and HiddenInherited are set only when hidden items are requested.
	// Inherited means a parent folder is what hides the item.
	Hidden          bool `json:"hidden,omitempty"`
	HiddenInherited bool `json:"hiddenInherited,omitempty"`
}

// Tag represents a label that can be applied to media files.
type Tag struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color,omitempty"`
	ItemCount int       `json:"itemCount"`
	CreatedAt time.Time `json:"createdAt"`
}

// RelatedTagSuggestion represents a tag frequently used alongside other tags.
type RelatedTagSuggestion struct {
	Name         string `json:"name"`
	ItemCount    int    `json:"itemCount"`
	RelatedCount int    `json:"relatedCount"`
}

// Favorite represents a user's favorite media file or folder.
type Favorite struct {
	ID        int64     `json:"id"`
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Type      FileType  `json:"type"`
	CreatedAt time.Time `json:"createdAt"`
}

// DirectoryListing represents the contents of a directory.
type DirectoryListing struct {
	Path       string      `json:"path"`
	Name       string      `json:"name"`
	Parent     string      `json:"parent,omitempty"`
	Breadcrumb []PathPart  `json:"breadcrumb"`
	Items      []MediaFile `json:"items"`
	Favorites  []MediaFile `json:"favorites,omitempty"`
	TotalItems int         `json:"totalItems"`
	Page       int         `json:"page"`
	PageSize   int         `json:"pageSize"`
	TotalPages int         `json:"totalPages"`
}

// PathPart represents a single component of a breadcrumb path.
type PathPart struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// MediaFilesPage represents a paginated slice of media files returned by GetMediaInDirectoryPaged.
// When Limit is 0 the query was unbounded and Total == len(Items).
type MediaFilesPage struct {
	Items  []MediaFile `json:"items"`
	Total  int         `json:"total"`
	Offset int         `json:"offset"`
	Limit  int         `json:"limit"`
}

// SummaryGroup is a labeled bucket of consecutive items within a sorted
// directory listing. Used by the gallery scrubber to show axis labels (letters
// for name sort, years for date sort) without loading every item on the client.
type SummaryGroup struct {
	Label  string `json:"label"`
	Offset int    `json:"offset"`
	Count  int    `json:"count"`
}

// DirectorySummary contains the label groups for a directory listing in a
// given sort order. Returned by GET /api/files/summary.
type DirectorySummary struct {
	Sort   string         `json:"sort"`
	Order  string         `json:"order"`
	Total  int            `json:"total"`
	Groups []SummaryGroup `json:"groups"`
}

// Collection represents a user-defined ordered collection of media files.
type Collection struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	FolderPath *string   `json:"folderPath,omitempty"`
	CoverPath  string    `json:"coverPath,omitempty"`
	ItemCount  int       `json:"itemCount"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// SearchResult represents the results of a search query.
type SearchResult struct {
	Items      []MediaFile `json:"items"`
	Query      string      `json:"query"`
	TotalItems int         `json:"totalItems"`
	Page       int         `json:"page"`
	PageSize   int         `json:"pageSize"`
	TotalPages int         `json:"totalPages"`
}

// SearchSuggestion represents an autocomplete suggestion for search.
type SearchSuggestion struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Highlight string `json:"highlight"`
	ItemCount int    `json:"itemCount,omitempty"`
}

// IndexStats contains statistics about the indexed media library.
type IndexStats struct {
	TotalFiles          int       `json:"totalFiles"`
	TotalFolders        int       `json:"totalFolders"`
	TotalImages         int       `json:"totalImages"`
	TotalVideos         int       `json:"totalVideos"`
	TotalPlaylists      int       `json:"totalPlaylists"`
	TotalFavorites      int       `json:"totalFavorites"`
	TotalTags           int       `json:"totalTags"`
	ThumbnailCacheBytes int64     `json:"thumbnailCacheBytes"`
	ThumbnailCacheFiles int       `json:"thumbnailCacheFiles"`
	TranscodeCacheBytes int64     `json:"transcodeCacheBytes"`
	TranscodeCacheFiles int       `json:"transcodeCacheFiles"`
	LastIndexed         time.Time `json:"lastIndexed"`
	IndexDuration       string    `json:"indexDuration"`
}

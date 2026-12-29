package database

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"media-viewer/internal/logging"
)

// thumbnailURL builds the /api/thumbnail/ URL for a media file path.
// Each path segment is percent-encoded so that characters like '#', '?', and
// spaces are safe as URL path components. Directory separators are preserved.
func thumbnailURL(path string) string {
	segments := strings.Split(path, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return "/api/thumbnail/" + strings.Join(segments, "/")
}

// SortField specifies which field to sort by.
type SortField string

// SortOrder specifies the direction of sorting.
type SortOrder string

const (
	// SortByName sorts results by filename.
	SortByName SortField = "name"
	// SortByDate sorts results by modification time.
	SortByDate SortField = "date"
	// SortBySize sorts results by file size.
	SortBySize SortField = "size"
	// SortByType sorts results by file type.
	SortByType SortField = "type"
	// SortAsc sorts in ascending order.
	SortAsc SortOrder = "asc"
	// SortAscUpper is the uppercase for SortAsc; sorts in ascending order.
	SortAscUpper = "ASC"
	// SortDesc sorts in descending order.
	SortDesc SortOrder = "desc"
	// SortDescUpper us the uppercase for SortDesc; sorts in descending order.
	SortDescUpper = "DESC"
	// NameCollation is the SQL collation for case-insensitive name sorting.
	NameCollation = "name COLLATE NOCASE"
	// TagSuggestionType is the type identifier for tag suggestions.
	TagSuggestionType = "tag"
	// TagExcludeSuggestionType is the type identifier for tag exclusion suggestions.
	TagExcludeSuggestionType = "tag-exclude"
	// FilterTypeClause is the SQL filter clause for file type matching.
	FilterTypeClause = " AND f.type = ?"
	// TagPrefix is the prefix used for tag search queries.
	TagPrefix = "tag:"
	// TagExcludePrefix is the prefix used for excluded tag search queries.
	TagExcludePrefix = "-tag:"
	// sortFieldModTime is the canonical DB field name for modification-time sorting.
	sortFieldModTime = "mod_time"
	// sortColumnNameCI is the qualified SQL expression for case-insensitive name sorting.
	sortColumnNameCI = "f.name COLLATE NOCASE"
	// sortColumnModTime is the qualified SQL expression for modification-time sorting.
	sortColumnModTime = "f.mod_time"
	// sortColumnSize is the qualified SQL expression for size sorting.
	sortColumnSize = "f.size"
	// sortColumnType is the qualified SQL expression for type sorting.
	sortColumnType = "f.type"
	// rootDirName is the display name used for the root media directory.
	rootDirName = "Media"
	// NameCollationStr is used for case-insensitive name field queries.
	NameCollationStr = "f.name COLLATE NOCASE"
)

// ListOptions specifies options for listing directory contents.
type ListOptions struct {
	Path       string
	SortField  SortField
	SortOrder  SortOrder
	FilterType string
	Page       int
	PageSize   int
	// Offset, when > 0, is used directly as the SQL OFFSET instead of the
	// page-derived value ((Page-1)*PageSize).  Allows the frontend to fetch
	// an arbitrary window of items in a single request (e.g. for catch-up
	// after a scrubber jump) rather than fetching many small pages.
	Offset int
}

// SearchOptions specifies options for searching the media library.
type SearchOptions struct {
	Query      string
	FilterType string
	Page       int
	PageSize   int
	SortField  SortField
	SortOrder  SortOrder
}

// TagFilter represents an included or excluded tag in a search query
type TagFilter struct {
	Name     string
	Excluded bool
}

// summaryRow is the minimal data fetched for building scrubber label groups.
type summaryRow struct {
	name    string
	typ     string
	modTime int64
}

// GetDirectorySummary returns label groups for the gallery scrubber so the
// client can display axis labels (letters for name sort, years for date sort)
// across the full dataset without fetching every item.
func (d *Database) GetDirectorySummary(ctx context.Context, path string, sort SortField, order SortOrder) (*DirectorySummary, error) {
	done := d.observeQuery("directory_summary")

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	orderDir := SortAscUpper
	if order == SortDesc {
		orderDir = SortDescUpper
	}

	// ORDER BY must match fetchDirectoryItems: folders first, then by sort field.
	var sortExpr string
	switch sort {
	case SortByName:
		sortExpr = sortColumnNameCI
	case SortByDate:
		sortExpr = sortColumnModTime
	case SortBySize:
		sortExpr = sortColumnSize
	case SortByType:
		sortExpr = sortColumnType
	}

	//nolint:gosec // sortExpr and orderDir are derived from validated constants, not user input
	q := fmt.Sprintf(`
		SELECT f.name, f.type, f.mod_time
		FROM files f
		WHERE f.parent_path = ? AND %s
		ORDER BY CASE WHEN f.type = 'folder' THEN 0 ELSE 1 END ASC, %s %s
	`, visibleClause("f.path"), sortExpr, orderDir)

	rows, err := d.reader.QueryContext(ctx, q, path, showHidden(ctx))
	if err != nil {
		done(err)
		return nil, fmt.Errorf("summary query failed: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			logging.Error("summary query: error closing rows: %v", cerr)
		}
	}()

	var all []summaryRow
	for rows.Next() {
		var r summaryRow
		if err := rows.Scan(&r.name, &r.typ, &r.modTime); err != nil {
			done(err)
			return nil, err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		done(err)
		return nil, err
	}

	groups := buildSummaryGroups(all, sort)

	done(nil)
	return &DirectorySummary{
		Sort:   string(sort),
		Order:  string(order),
		Total:  len(all),
		Groups: groups,
	}, nil
}

// buildSummaryGroups groups items into labeled buckets for the scrubber.
func buildSummaryGroups(rows []summaryRow, sort SortField) []SummaryGroup {
	if len(rows) == 0 {
		return nil
	}
	switch sort {
	case SortByName:
		return groupRowsByFirstLetter(rows)
	case SortByDate:
		return groupRowsByYear(rows)
	case SortBySize, SortByType:
		// No label groups for size/type sort — scrubber shows position only.
	}
	return nil
}

// groupRowsByFirstLetter groups rows by the first letter of the name (A–Z, else "#").
func groupRowsByFirstLetter(rows []summaryRow) []SummaryGroup {
	var groups []SummaryGroup
	lastLabel := ""
	lastStart := 0
	lastCount := 0
	for i, r := range rows {
		letter := firstLetterLabel(r.name)
		if letter != lastLabel {
			if lastLabel != "" {
				groups = append(groups, SummaryGroup{Label: lastLabel, Offset: lastStart, Count: lastCount})
			}
			lastLabel = letter
			lastStart = i
			lastCount = 1
		} else {
			lastCount++
		}
	}
	if lastLabel != "" {
		groups = append(groups, SummaryGroup{Label: lastLabel, Offset: lastStart, Count: lastCount})
	}
	return groups
}

// firstLetterLabel returns the uppercase first letter of name, or "#" for non-alpha.
func firstLetterLabel(name string) string {
	runes := []rune(name)
	if len(runes) == 0 {
		return "#"
	}
	ch := strings.ToUpper(string(runes[0]))
	if ch >= "A" && ch <= "Z" {
		return ch
	}
	return "#"
}

// groupRowsByYear groups rows by the calendar year of their modification time.
func groupRowsByYear(rows []summaryRow) []SummaryGroup {
	var groups []SummaryGroup
	lastYear := 0
	lastStart := 0
	lastCount := 0
	for i, r := range rows {
		y := time.Unix(r.modTime, 0).Year()
		if y != lastYear {
			if lastYear != 0 {
				groups = append(groups, SummaryGroup{Label: strconv.Itoa(lastYear), Offset: lastStart, Count: lastCount})
			}
			lastYear = y
			lastStart = i
			lastCount = 1
		} else {
			lastCount++
		}
	}
	if lastYear != 0 {
		groups = append(groups, SummaryGroup{Label: strconv.Itoa(lastYear), Offset: lastStart, Count: lastCount})
	}
	return groups
}

// ListDirectory returns a paginated directory listing.
func (d *Database) ListDirectory(ctx context.Context, opts ListOptions) (*DirectoryListing, error) {
	done := d.observeQuery("list_directory")

	logging.Debug("ListDirectory called: path=%q", opts.Path)

	opts = normalizeListOptions(opts)

	// Use passed context with timeout
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	items, err := d.fetchDirectoryItems(ctx, opts)
	if err != nil {
		done(err)
		return nil, err
	}

	totalItems, err := d.countDirectoryItems(ctx, opts)
	if err != nil {
		done(err)
		return nil, err
	}

	logging.Debug("ListDirectory: count=%d", totalItems)

	if err := d.markHidden(ctx, items); err != nil {
		done(err)
		return nil, err
	}

	listing := d.buildDirectoryListing(ctx, opts, items, totalItems)

	logging.Debug("ListDirectory completed")

	done(nil)
	return listing, nil
}

// normalizeListOptions applies defaults and normalizes the options.
func normalizeListOptions(opts ListOptions) ListOptions {
	if opts.Path == "." {
		opts.Path = ""
	}
	if opts.Page < 1 {
		opts.Page = 1
	}
	if opts.PageSize < 1 {
		opts.PageSize = 100
	}
	// Allow large page sizes for bulk operations (e.g., ListFilePaths)
	// but cap at a reasonable maximum to prevent memory issues
	if opts.PageSize > 100000 {
		opts.PageSize = 100000
	}
	return opts
}

// countDirectoryItems uses prepared statements for the count query.
func (d *Database) countDirectoryItems(ctx context.Context, opts ListOptions) (int, error) {
	logging.Debug("ListDirectory: getting count...")

	var totalItems int
	var err error

	if opts.FilterType != "" {
		err = d.stmts.countDirItemsFilter.QueryRowContext(ctx, opts.Path, showHidden(ctx), opts.FilterType).Scan(&totalItems)
	} else {
		err = d.stmts.countDirItems.QueryRowContext(ctx, opts.Path, showHidden(ctx)).Scan(&totalItems)
	}

	if err != nil {
		logging.Error("ListDirectory count query failed: %v", err)
		return 0, fmt.Errorf("count query failed: %w", err)
	}

	return totalItems, nil
}

// fetchDirectoryItems retrieves the items for the current page.
//
// The ORDER BY uses CASE WHEN f.type = 'folder' THEN 0 ELSE 1 END to keep
// folders at the top, while images and videos are interleaved according to
// the user-selected sort field.  Expression indexes idx_files_folder_first_name,
// idx_files_folder_first_date, and idx_files_folder_first_size allow SQLite to
// satisfy the ORDER BY without a post-scan sort step for the common sort columns.
//
// The query is a pre-compiled prepared statement chosen from the stmts.listDir
// matrix (2 filter states × 4 sort columns × 2 directions), so no query string
// is built or parsed at request time.
func (d *Database) fetchDirectoryItems(ctx context.Context, opts ListOptions) ([]MediaFile, error) {
	logging.Debug("ListDirectory: executing select query...")

	offset := (opts.Page - 1) * opts.PageSize
	if opts.Offset > 0 {
		offset = opts.Offset
	}

	// Map opts.SortField to the sortIdx dimension of stmts.listDir.
	//   0 = name COLLATE NOCASE (default)
	//   1 = mod_time
	//   2 = size
	//   3 = type
	sortIdx := 0
	switch getSortColumn(opts.SortField) {
	case sortFieldModTime:
		sortIdx = 1
	case string(SortBySize):
		sortIdx = 2
	case string(SortByType):
		sortIdx = 3
	}

	filterIdx := 0
	if opts.FilterType != "" {
		filterIdx = 1
	}

	dirIdx := 0
	if opts.SortOrder == SortDesc {
		dirIdx = 1
	}

	stmt := d.stmts.listDir[filterIdx][sortIdx][dirIdx]

	// Parameter binding order matches buildListDirQuery positions:
	//   1. folder_count   showHidden
	//   2. outer WHERE    parent_path = ?
	//   3. outer WHERE    showHidden
	//   4. (filtered only) AND clause filterType
	//   5. LIMIT ?
	//   6. OFFSET ?
	args := []interface{}{showHidden(ctx), opts.Path, showHidden(ctx)}
	if opts.FilterType != "" {
		args = append(args, opts.FilterType)
	}
	args = append(args, opts.PageSize, offset)

	rows, err := stmt.QueryContext(ctx, args...)
	if err != nil {
		logging.Error("ListDirectory select query failed: %v", err)
		return nil, fmt.Errorf("select query failed: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	return d.scanDirectoryItems(rows)
}

// searchOrderByExpr returns an ORDER BY expression for the combined UNION
// query in searchWithTagFilters, whose outer SELECT uses unqualified column
// names (the union result aliases are plain "name", "size", "mod_time").
func searchOrderByExpr(field SortField, order SortOrder) string {
	dir := SortAscUpper
	if order == SortDesc {
		dir = SortDescUpper
	}
	switch field {
	case SortByDate:
		return "mod_time " + dir
	case SortBySize:
		return "size " + dir
	case SortByName:
		return "name COLLATE NOCASE " + dir
	case SortByType:
		return "type " + dir
	default:
		return "name COLLATE NOCASE " + dir
	}
}

// searchJoinedOrderByExpr returns an ORDER BY expression for searchByTagFilters,
// which JOINs the files table as "f" and also JOINs the tags table (which has
// its own "name" column). Using the "f." qualifier avoids the ambiguous-column
// error that SQLite raises when both f.name and t_inc_N.name are in scope.
func searchJoinedOrderByExpr(field SortField, order SortOrder) string {
	dir := SortAscUpper
	if order == SortDesc {
		dir = SortDescUpper
	}
	switch field {
	case SortByDate:
		return "f.mod_time " + dir
	case SortBySize:
		return "f.size " + dir
	case SortByName:
		return "f.name COLLATE NOCASE " + dir
	case SortByType:
		return "f.type " + dir
	default:
		return "f.name COLLATE NOCASE " + dir
	}
}

// getSortColumn returns the SQL column for sorting.
func getSortColumn(field SortField) string {
	switch field {
	case SortByName:
		return NameCollation
	case SortByDate:
		return sortFieldModTime
	case SortBySize:
		return string(SortBySize)
	case SortByType:
		return string(SortByType)
	default:
		return NameCollation
	}
}

// scanDirectoryItems scans rows into MediaFile structs with all data from optimized query.
func (d *Database) scanDirectoryItems(rows *sql.Rows) ([]MediaFile, error) {
	logging.Debug("ListDirectory: scanning rows...")

	items := make([]MediaFile, 0, 128)
	for rows.Next() {
		var file MediaFile
		var modTime int64
		var mimeType sql.NullString
		var isFavorite int
		var tagsString sql.NullString
		var folderCount int

		if err := rows.Scan(
			&file.ID, &file.Name, &file.Path, &file.ParentPath,
			&file.Type, &file.Size, &modTime, &mimeType,
			&isFavorite, &tagsString, &folderCount,
		); err != nil {
			return nil, err
		}

		file.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			file.MimeType = mimeType.String
		}

		if file.Type == FileTypeImage || file.Type == FileTypeVideo || file.Type == FileTypeFolder {
			file.ThumbnailURL = thumbnailURL(file.Path)
		}

		file.IsFavorite = isFavorite == 1

		if tagsString.Valid && tagsString.String != "" {
			file.Tags = strings.Split(tagsString.String, ",")
		}

		if file.Type == FileTypeFolder {
			file.ItemCount = folderCount
		}

		items = append(items, file)
	}

	if err := rows.Err(); err != nil {
		logging.Error("ListDirectory rows error: %v", err)
		return nil, fmt.Errorf("rows error: %w", err)
	}

	return items, nil
}

// buildDirectoryListing constructs the final DirectoryListing response.
func (d *Database) buildDirectoryListing(ctx context.Context, opts ListOptions, items []MediaFile, totalItems int) *DirectoryListing {
	logging.Debug("ListDirectory: building response...")

	totalPages := int(math.Ceil(float64(totalItems) / float64(opts.PageSize)))
	if totalPages < 1 {
		totalPages = 1
	}

	breadcrumb := buildBreadcrumb(opts.Path)

	var parent string
	if opts.Path != "" {
		parent = filepath.Dir(opts.Path)
		if parent == "." {
			parent = ""
		}
	}

	dirName := filepath.Base(opts.Path)
	if opts.Path == "" {
		dirName = rootDirName
	}

	listing := &DirectoryListing{
		Path:       opts.Path,
		Name:       dirName,
		Parent:     parent,
		Breadcrumb: breadcrumb,
		Items:      items,
		TotalItems: totalItems,
		Page:       opts.Page,
		PageSize:   opts.PageSize,
		TotalPages: totalPages,
	}

	if opts.Page == 1 {
		favorites, err := d.getFavorites(ctx)
		if err == nil && len(favorites) > 0 {
			listing.Favorites = favorites
		}
	}

	return listing
}

// buildBreadcrumb constructs breadcrumb navigation from a file path.
func buildBreadcrumb(path string) []PathPart {
	breadcrumb := []PathPart{
		{Name: rootDirName, Path: ""},
	}

	if path == "" {
		return breadcrumb
	}

	parts := strings.Split(path, string(filepath.Separator))
	currentPath := ""

	for _, part := range parts {
		if part == "" {
			continue
		}
		if currentPath == "" {
			currentPath = part
		} else {
			currentPath = filepath.Join(currentPath, part)
		}
		breadcrumb = append(breadcrumb, PathPart{
			Name: part,
			Path: currentPath,
		})
	}

	return breadcrumb
}

// Search searches for media files matching the given query.
func (d *Database) Search(ctx context.Context, opts SearchOptions) (*SearchResult, error) {
	done := d.observeQuery("search")

	if opts.Query == "" {
		done(nil)
		return &SearchResult{
			Items:      []MediaFile{},
			Query:      "",
			TotalItems: 0,
			Page:       1,
			PageSize:   opts.PageSize,
			TotalPages: 0,
		}, nil
	}

	if opts.Page < 1 {
		opts.Page = 1
	}
	if opts.PageSize < 1 {
		opts.PageSize = 50
	}
	if opts.PageSize > 200 {
		opts.PageSize = 200
	}

	textQuery, tagFilters := parseTagFilters(opts.Query)

	var includedTags, excludedTags []string
	for _, tf := range tagFilters {
		if tf.Excluded {
			excludedTags = append(excludedTags, tf.Name)
		} else {
			includedTags = append(includedTags, tf.Name)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	var result *SearchResult
	var err error

	switch {
	case textQuery == "" && len(tagFilters) > 0:
		result, err = d.searchByTagFilters(ctx, opts, includedTags, excludedTags)
	case textQuery == "" && len(tagFilters) == 0:
		result = &SearchResult{Items: []MediaFile{}, Query: opts.Query}
	default:
		result, err = d.searchWithTagFilters(ctx, opts, textQuery, includedTags, excludedTags)
	}

	if err == nil {
		err = d.markHidden(ctx, result.Items)
	}

	done(err)
	return result, err
}

// searchByTagFilters handles searches with only tag filters (no text)
func (d *Database) searchByTagFilters(ctx context.Context, opts SearchOptions, includedTags, excludedTags []string) (*SearchResult, error) {
	var conditions []string
	var args []interface{}

	// Build inclusion JOINs for the base file query
	var inclusionJoins string
	for i, tag := range includedTags {
		alias := fmt.Sprintf("ft_inc_%d", i)
		tagAlias := fmt.Sprintf("t_inc_%d", i)
		inclusionJoins += fmt.Sprintf(`
			INNER JOIN file_tags %s ON f.path = %s.file_path
			INNER JOIN tags %s ON %s.tag_id = %s.id AND %s.name = ? COLLATE NOCASE
		`, alias, alias, tagAlias, alias, tagAlias, tagAlias)
		args = append(args, tag)
	}

	for _, tag := range excludedTags {
		conditions = append(conditions, `
			NOT EXISTS (
				SELECT 1 FROM file_tags ft_exc
				INNER JOIN tags t_exc ON ft_exc.tag_id = t_exc.id
				WHERE ft_exc.file_path = f.path AND t_exc.name = ? COLLATE NOCASE
			)
		`)
		args = append(args, tag)
	}

	if opts.FilterType != "" {
		conditions = append(conditions, "f.type = ?")
		args = append(args, opts.FilterType)
	}

	conditions = append(conditions, visibleClause("f.path"))
	args = append(args, showHidden(ctx))

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	// Count query
	countQuery := fmt.Sprintf("SELECT COUNT(DISTINCT f.path) FROM files f %s %s",
		inclusionJoins, whereClause)

	var totalItems int
	err := d.reader.QueryRowContext(ctx, countQuery, args...).Scan(&totalItems)
	if err != nil {
		return nil, fmt.Errorf("count query failed: %w", err)
	}

	totalPages := (totalItems + opts.PageSize - 1) / opts.PageSize
	if totalPages < 1 {
		totalPages = 1
	}
	offset := (opts.Page - 1) * opts.PageSize

	// Select query using scalar subqueries instead of LEFT JOIN + GROUP BY
	selectQuery := fmt.Sprintf(`
		SELECT DISTINCT f.id, f.name, f.path, f.parent_path, f.type, f.size, f.mod_time, f.mime_type,
		       EXISTS(SELECT 1 FROM favorites WHERE path = f.path) AS is_favorite,
		       (SELECT GROUP_CONCAT(t_all.name, ',')
		        FROM file_tags ft_all
		        JOIN tags t_all ON ft_all.tag_id = t_all.id
		        WHERE ft_all.file_path = f.path) AS tags
		FROM files f
		%s
		%s
		ORDER BY %s LIMIT ? OFFSET ?
	`, inclusionJoins, whereClause, searchJoinedOrderByExpr(opts.SortField, opts.SortOrder))

	selectArgs := make([]interface{}, len(args), len(args)+2)
	copy(selectArgs, args)
	selectArgs = append(selectArgs, opts.PageSize, offset)

	rows, err := d.reader.QueryContext(ctx, selectQuery, selectArgs...)
	if err != nil {
		return nil, fmt.Errorf("select query failed: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	items := make([]MediaFile, 0, opts.PageSize)
	for rows.Next() {
		var file MediaFile
		var modTime int64
		var mimeType sql.NullString
		var isFavorite int
		var tagsString sql.NullString

		if err := rows.Scan(
			&file.ID, &file.Name, &file.Path, &file.ParentPath,
			&file.Type, &file.Size, &modTime, &mimeType,
			&isFavorite, &tagsString,
		); err != nil {
			logging.Warn("error scanning search result row: %v", err)
			continue
		}

		file.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			file.MimeType = mimeType.String
		}

		if file.Type == FileTypeImage || file.Type == FileTypeVideo || file.Type == FileTypeFolder {
			file.ThumbnailURL = thumbnailURL(file.Path)
		}

		file.IsFavorite = isFavorite == 1

		if tagsString.Valid && tagsString.String != "" {
			file.Tags = strings.Split(tagsString.String, ",")
		}

		items = append(items, file)
	}

	return &SearchResult{
		Items:      items,
		Query:      opts.Query,
		TotalItems: totalItems,
		Page:       opts.Page,
		PageSize:   opts.PageSize,
		TotalPages: totalPages,
	}, nil
}

// searchWithTagFilters handles combined text + tag filter searches
func (d *Database) searchWithTagFilters(ctx context.Context, opts SearchOptions, textQuery string, includedTags, excludedTags []string) (*SearchResult, error) {
	searchTerm := prepareSearchTerm(textQuery)
	tagPattern := "%" + textQuery + "%"

	exclusionConditions := make([]string, 0, len(excludedTags))
	exclusionArgs := make([]interface{}, 0, len(excludedTags))

	for _, tag := range excludedTags {
		exclusionConditions = append(exclusionConditions, `
			NOT EXISTS (
				SELECT 1 FROM file_tags ft_exc
				INNER JOIN tags t_exc ON ft_exc.tag_id = t_exc.id
				WHERE ft_exc.file_path = f.path AND t_exc.name = ? COLLATE NOCASE
			)
		`)
		exclusionArgs = append(exclusionArgs, tag)
	}

	// Hidden items are one more exclusion, applied to every query below.
	exclusionConditions = append(exclusionConditions, visibleClause("f.path"))
	exclusionArgs = append(exclusionArgs, showHidden(ctx))

	exclusionClause := ""
	if len(exclusionConditions) > 0 {
		exclusionClause = " AND " + strings.Join(exclusionConditions, " AND ")
	}

	var inclusionJoins string
	inclusionArgs := make([]interface{}, 0, len(includedTags))
	for i, tag := range includedTags {
		alias := fmt.Sprintf("ft_req_%d", i)
		tagAlias := fmt.Sprintf("t_req_%d", i)
		inclusionJoins += fmt.Sprintf(`
			INNER JOIN file_tags %s ON f.path = %s.file_path
			INNER JOIN tags %s ON %s.tag_id = %s.id AND %s.name = ? COLLATE NOCASE
		`, alias, alias, tagAlias, alias, tagAlias, tagAlias)
		inclusionArgs = append(inclusionArgs, tag)
	}

	filterClause := ""
	var filterArgs []interface{}
	if opts.FilterType != "" {
		filterClause = FilterTypeClause
		filterArgs = append(filterArgs, opts.FilterType)
	}

	// FTS query using scalar subqueries
	ftsQuery := fmt.Sprintf(`
		SELECT f.id, f.name, f.path, f.parent_path, f.type, f.size, f.mod_time, f.mime_type,
		       EXISTS(SELECT 1 FROM favorites WHERE path = f.path) AS is_favorite,
		       (SELECT GROUP_CONCAT(t_all.name, ',')
		        FROM file_tags ft_all
		        JOIN tags t_all ON ft_all.tag_id = t_all.id
		        WHERE ft_all.file_path = f.path) AS tags
		FROM files f
		INNER JOIN files_fts fts ON f.id = fts.rowid
		%s
		WHERE files_fts MATCH ?
		%s
		%s
	`, inclusionJoins, filterClause, exclusionClause)

	// Tag name query using scalar subqueries
	tagQuery := fmt.Sprintf(`
		SELECT f.id, f.name, f.path, f.parent_path, f.type, f.size, f.mod_time, f.mime_type,
		       EXISTS(SELECT 1 FROM favorites WHERE path = f.path) AS is_favorite,
		       (SELECT GROUP_CONCAT(t_all.name, ',')
		        FROM file_tags ft_all
		        JOIN tags t_all ON ft_all.tag_id = t_all.id
		        WHERE ft_all.file_path = f.path) AS tags
		FROM files f
		INNER JOIN file_tags ft ON f.path = ft.file_path
		INNER JOIN tags t ON ft.tag_id = t.id
		%s
		WHERE t.name LIKE ?
		%s
		%s
	`, inclusionJoins, filterClause, exclusionClause)

	ftsArgs := make([]interface{}, 0, len(inclusionArgs)+1+len(filterArgs)+len(exclusionArgs))
	ftsArgs = append(ftsArgs, inclusionArgs...)
	ftsArgs = append(ftsArgs, searchTerm)
	ftsArgs = append(ftsArgs, filterArgs...)
	ftsArgs = append(ftsArgs, exclusionArgs...)

	tagArgs := make([]interface{}, 0, len(inclusionArgs)+1+len(filterArgs)+len(exclusionArgs))
	tagArgs = append(tagArgs, inclusionArgs...)
	tagArgs = append(tagArgs, tagPattern)
	tagArgs = append(tagArgs, filterArgs...)
	tagArgs = append(tagArgs, exclusionArgs...)

	combinedQuery := fmt.Sprintf(`
		SELECT id, name, path, parent_path, type, size, mod_time, mime_type, is_favorite, tags
		FROM (
			%s
			UNION
			%s
		) combined
		ORDER BY %s
	`, ftsQuery, tagQuery, searchOrderByExpr(opts.SortField, opts.SortOrder))

	// Count query
	ftsCountQuery := fmt.Sprintf(`
		SELECT DISTINCT f.path
		FROM files f
		INNER JOIN files_fts fts ON f.id = fts.rowid
		%s
		WHERE files_fts MATCH ?
		%s
		%s
	`, inclusionJoins, filterClause, exclusionClause)

	tagCountQuery := fmt.Sprintf(`
		SELECT DISTINCT f.path
		FROM files f
		INNER JOIN file_tags ft ON f.path = ft.file_path
		INNER JOIN tags t ON ft.tag_id = t.id
		%s
		WHERE t.name LIKE ?
		%s
		%s
	`, inclusionJoins, filterClause, exclusionClause)

	countQuery := fmt.Sprintf(`
		SELECT COUNT(*) FROM (
			SELECT path FROM (%s UNION %s)
		)
	`, ftsCountQuery, tagCountQuery)

	countArgs := make([]interface{}, 0, len(ftsArgs)+len(tagArgs))
	countArgs = append(countArgs, ftsArgs...)
	countArgs = append(countArgs, tagArgs...)

	var totalItems int
	err := d.reader.QueryRowContext(ctx, countQuery, countArgs...).Scan(&totalItems)
	if err != nil {
		logging.Warn("Combined search count failed, trying tag-only: %v", err)
		return d.searchByTagFilters(ctx, opts, includedTags, excludedTags)
	}

	totalPages := (totalItems + opts.PageSize - 1) / opts.PageSize
	if totalPages < 1 {
		totalPages = 1
	}
	offset := (opts.Page - 1) * opts.PageSize

	paginatedQuery := combinedQuery + " LIMIT ? OFFSET ?" //nolint:gosec // G202 false positive - LIMIT and OFFSET use parameterized placeholders

	selectArgs := make([]interface{}, 0, len(ftsArgs)+len(tagArgs)+2)
	selectArgs = append(selectArgs, ftsArgs...)
	selectArgs = append(selectArgs, tagArgs...)
	selectArgs = append(selectArgs, opts.PageSize, offset)

	rows, err := d.reader.QueryContext(ctx, paginatedQuery, selectArgs...)
	if err != nil {
		logging.Warn("Combined search select failed: %v", err)
		return d.searchByTagFilters(ctx, opts, includedTags, excludedTags)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	items := make([]MediaFile, 0, opts.PageSize)
	for rows.Next() {
		var file MediaFile
		var modTime int64
		var mimeType sql.NullString
		var isFavorite int
		var tagsString sql.NullString

		if err := rows.Scan(
			&file.ID, &file.Name, &file.Path, &file.ParentPath,
			&file.Type, &file.Size, &modTime, &mimeType,
			&isFavorite, &tagsString,
		); err != nil {
			logging.Warn("error scanning search result row: %v", err)
			continue
		}

		file.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			file.MimeType = mimeType.String
		}

		if file.Type == FileTypeImage || file.Type == FileTypeVideo || file.Type == FileTypeFolder {
			file.ThumbnailURL = thumbnailURL(file.Path)
		}

		file.IsFavorite = isFavorite == 1

		if tagsString.Valid && tagsString.String != "" {
			file.Tags = strings.Split(tagsString.String, ",")
		}

		items = append(items, file)
	}

	return &SearchResult{
		Items:      items,
		Query:      opts.Query,
		TotalItems: totalItems,
		Page:       opts.Page,
		PageSize:   opts.PageSize,
		TotalPages: totalPages,
	}, nil
}

// SearchSuggestions returns quick search suggestions for autocomplete.
func (d *Database) SearchSuggestions(ctx context.Context, query string, limit int) ([]SearchSuggestion, error) {
	done := d.observeQuery("search_suggestions")

	if query == "" {
		done(nil)
		return []SearchSuggestion{}, nil
	}

	limit = normalizeLimit(limit)

	ctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()

	queryLower := strings.ToLower(query)

	if suggestions, handled := d.handleTagQuery(ctx, query, queryLower, limit); handled {
		done(nil)
		return suggestions, nil
	}

	if len(query) < 2 {
		done(nil)
		return []SearchSuggestion{}, nil
	}

	suggestions := d.performRegularSearch(ctx, query, limit)
	done(nil)
	return suggestions, nil
}

// normalizeLimit ensures the limit is within acceptable bounds
func normalizeLimit(limit int) int {
	if limit <= 0 {
		return 10
	}
	if limit > 20 {
		return 20
	}
	return limit
}

// handleTagQuery processes tag-related queries and returns suggestions if applicable
func (d *Database) handleTagQuery(ctx context.Context, query, queryLower string, limit int) ([]SearchSuggestion, bool) {
	if strings.HasPrefix(query, "-") {
		return d.handleExclusionQuery(ctx, query, limit), true
	}

	if strings.HasPrefix(queryLower, "not "+TagPrefix) {
		tagQuery := query[8:]
		suggestions, _ := d.getTagSuggestionsForExclusion(ctx, tagQuery, limit, true)
		return suggestions, true
	}

	if strings.HasPrefix(queryLower, "not ") {
		remainder := strings.ToLower(query[4:])
		if strings.HasPrefix(TagPrefix, remainder) || strings.HasPrefix(remainder, "tag") {
			suggestions, _ := d.getTagSuggestionsForExclusion(ctx, "", limit, true)
			return suggestions, true
		}
	}

	if strings.HasPrefix(queryLower, TagPrefix) {
		tagQuery := query[4:]
		suggestions, _ := d.getTagSuggestions(ctx, tagQuery, limit)
		return suggestions, true
	}

	return nil, false
}

// handleExclusionQuery processes exclusion queries starting with "-"
func (d *Database) handleExclusionQuery(ctx context.Context, query string, limit int) []SearchSuggestion {
	remainder := query[1:]
	remainderLower := strings.ToLower(remainder)

	if strings.HasPrefix(remainderLower, TagPrefix) {
		tagQuery := remainder[4:]
		suggestions, _ := d.getTagSuggestionsForExclusion(ctx, tagQuery, limit, true)
		return suggestions
	}

	if strings.HasPrefix(TagPrefix, remainderLower) || strings.HasPrefix(remainderLower, "tag") {
		suggestions, _ := d.getTagSuggestionsForExclusion(ctx, "", limit, true)
		return suggestions
	}

	suggestions, _ := d.getTagSuggestionsForExclusion(ctx, remainder, limit, true)
	return suggestions
}

// performRegularSearch conducts a standard search combining tags and files
func (d *Database) performRegularSearch(ctx context.Context, query string, limit int) []SearchSuggestion {
	var suggestions []SearchSuggestion

	tagSuggestions, _ := d.getTagSuggestions(ctx, query, limit/2)
	suggestions = append(suggestions, tagSuggestions...)

	remainingLimit := limit - len(suggestions)
	if remainingLimit <= 0 {
		return suggestions
	}

	fileSuggestions := d.searchFileSuggestions(ctx, query, remainingLimit)
	suggestions = append(suggestions, fileSuggestions...)

	return suggestions
}

// searchFileSuggestions searches for file suggestions using FTS
func (d *Database) searchFileSuggestions(ctx context.Context, query string, limit int) []SearchSuggestion {
	searchTerm := prepareSearchTerm(query)

	//nolint:gosec // G202 - constant clause text; values are bound parameters
	sqlQuery := `
	SELECT f.name, f.path, f.type, bm25(files_fts) as rank
	FROM files f
	INNER JOIN files_fts fts ON f.id = fts.rowid
	WHERE files_fts MATCH ? AND ` + visibleClause("f.path") + `
	ORDER BY rank
	LIMIT ?
`

	rows, err := d.reader.QueryContext(ctx, sqlQuery, searchTerm, showHidden(ctx), limit)
	if err != nil {
		return []SearchSuggestion{}
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	var suggestions []SearchSuggestion
	for rows.Next() {
		var s SearchSuggestion
		var rank float64

		if err := rows.Scan(&s.Name, &s.Path, &s.Type, &rank); err != nil {
			continue
		}

		s.Highlight = highlightMatch(s.Name, query)
		suggestions = append(suggestions, s)
	}

	return suggestions
}

// getTagSuggestionsForExclusion returns tag suggestions for exclusion queries
func (d *Database) getTagSuggestionsForExclusion(ctx context.Context, query string, limit int, isExclusion bool) ([]SearchSuggestion, error) {
	var rows *sql.Rows
	var err error

	if query == "" {
		rows, err = d.reader.QueryContext(ctx, `
		SELECT t.name, COUNT(ft.id) as item_count
		FROM tags t
		LEFT JOIN file_tags ft ON t.id = ft.tag_id
		GROUP BY t.id
		ORDER BY item_count DESC, t.name COLLATE NOCASE
		LIMIT ?
	`, limit)
	} else {
		searchPattern := "%" + query + "%"
		rows, err = d.reader.QueryContext(ctx, `
		SELECT t.name, COUNT(ft.id) as item_count
		FROM tags t
		LEFT JOIN file_tags ft ON t.id = ft.tag_id
		WHERE t.name LIKE ?
		GROUP BY t.id
		ORDER BY item_count DESC, t.name COLLATE NOCASE
		LIMIT ?
	`, searchPattern, limit)
	}

	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	var suggestions []SearchSuggestion
	for rows.Next() {
		var name string
		var count int

		if err := rows.Scan(&name, &count); err != nil {
			continue
		}

		prefix := TagPrefix
		suggestionType := TagSuggestionType
		if isExclusion {
			prefix = TagExcludePrefix
			suggestionType = TagExcludeSuggestionType
		}

		highlight := name
		if query != "" {
			highlight = highlightMatch(name, query)
		}

		suggestions = append(suggestions, SearchSuggestion{
			Path:      prefix + name,
			Name:      name,
			Type:      suggestionType,
			Highlight: highlight,
			ItemCount: count,
		})
	}

	return suggestions, nil
}

// getTagSuggestions returns tags matching the query as search suggestions.
func (d *Database) getTagSuggestions(ctx context.Context, query string, limit int) ([]SearchSuggestion, error) {
	var rows *sql.Rows
	var err error

	if query == "" {
		rows, err = d.reader.QueryContext(ctx, `
		SELECT t.name, COUNT(ft.id) as item_count
		FROM tags t
		LEFT JOIN file_tags ft ON t.id = ft.tag_id
		GROUP BY t.id
		ORDER BY item_count DESC, t.name COLLATE NOCASE
		LIMIT ?
	`, limit)
	} else {
		rows, err = d.reader.QueryContext(ctx, `
		SELECT t.name, COUNT(ft.id) as item_count
		FROM tags t
		LEFT JOIN file_tags ft ON t.id = ft.tag_id
		WHERE t.name LIKE ?
		GROUP BY t.id
		ORDER BY item_count DESC, t.name COLLATE NOCASE
		LIMIT ?
	`, "%"+query+"%", limit)
	}

	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	var suggestions []SearchSuggestion
	for rows.Next() {
		var name string
		var count int

		if err := rows.Scan(&name, &count); err != nil {
			continue
		}

		highlight := name
		if query != "" {
			highlight = highlightMatch(name, query)
		}

		suggestions = append(suggestions, SearchSuggestion{
			Path:      TagPrefix + name,
			Name:      name,
			Type:      TagSuggestionType,
			Highlight: highlight,
			ItemCount: count,
		})
	}

	return suggestions, nil
}

// prepareSearchTerm prepares a search term for FTS5 trigram search.
func prepareSearchTerm(query string) string {
	query = strings.TrimSpace(query)
	query = strings.ReplaceAll(query, `"`, `""`)
	return `"` + query + `"`
}

// highlightMatch wraps matching text in <mark> tags.
func highlightMatch(text, query string) string {
	if query == "" {
		return text
	}

	lowerText := strings.ToLower(text)
	lowerQuery := strings.ToLower(query)

	idx := strings.Index(lowerText, lowerQuery)
	if idx == -1 {
		return text
	}

	return text[:idx] + "<mark>" + text[idx:idx+len(query)] + "</mark>" + text[idx+len(query):]
}

// GetAllPlaylists returns all playlist files.
func (d *Database) GetAllPlaylists(ctx context.Context) ([]MediaFile, error) {
	done := d.observeQuery("get_all_playlists")

	ctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()

	//nolint:gosec // G202 - constant clause text; values are bound parameters
	query := `
		SELECT id, name, path, parent_path, type, size, mod_time, mime_type
		FROM files WHERE type = 'playlist' AND ` + visibleClause("files.path") + `
		ORDER BY name COLLATE NOCASE
	`

	rows, err := d.reader.QueryContext(ctx, query, showHidden(ctx))
	if err != nil {
		done(err)
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	playlists := make([]MediaFile, 0, 32)
	for rows.Next() {
		var file MediaFile
		var modTime int64
		var mimeType sql.NullString

		if err := rows.Scan(
			&file.ID, &file.Name, &file.Path, &file.ParentPath,
			&file.Type, &file.Size, &modTime, &mimeType,
		); err != nil {
			done(err)
			return nil, err
		}

		file.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			file.MimeType = mimeType.String
		}

		playlists = append(playlists, file)
	}

	if err := d.markHidden(ctx, playlists); err != nil {
		done(err)
		return nil, err
	}

	done(nil)
	return playlists, nil
}

// GetMediaInDirectory returns all media files in a directory (for lightbox).
func (d *Database) GetMediaInDirectory(ctx context.Context, parentPath string, sortField SortField, sortOrder SortOrder) ([]MediaFile, error) {
	done := d.observeQuery("get_media_in_directory")

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if sortField == "" {
		sortField = SortByName
	}
	if sortOrder == "" {
		sortOrder = SortAsc
	}

	sortColumn := getSortColumn(sortField)
	sortDir := SortAscUpper
	if sortOrder == SortDesc {
		sortDir = SortDescUpper
	}

	if sortColumn == NameCollation {
		sortColumn = NameCollationStr
	} else {
		sortColumn = "f." + sortColumn
	}

	// Validate against allowlists
	allowedColumns := map[string]bool{
		NameCollationStr:  true,
		sortColumnModTime: true,
		sortColumnSize:    true,
		sortColumnType:    true,
	}
	allowedSortDirs := map[string]bool{
		SortAscUpper:  true,
		SortDescUpper: true,
	}
	if !allowedColumns[sortColumn] {
		sortColumn = NameCollationStr
	}
	if !allowedSortDirs[sortDir] {
		sortDir = SortAscUpper
	}

	secondarySort := ""
	if sortField != SortByName && sortField != "" {
		secondarySort = ", " + NameCollationStr + " ASC"
	}

	query := fmt.Sprintf(`
		SELECT
			f.id, f.name, f.path, f.parent_path, f.type, f.size, f.mod_time, f.mime_type,
			EXISTS(SELECT 1 FROM favorites WHERE path = f.path) AS is_favorite,
			(SELECT GROUP_CONCAT(t.name, ',')
			 FROM file_tags ft
			 JOIN tags t ON ft.tag_id = t.id
			 WHERE ft.file_path = f.path) AS tags
		FROM files f
		WHERE f.parent_path = ? AND f.type IN ('image', 'video') AND %s
		ORDER BY %s %s%s
	`, visibleClause("f.path"), sortColumn, sortDir, secondarySort) //nolint:gosec // G202 - sortColumn and sortDir validated against static allowlists

	rows, err := d.reader.QueryContext(ctx, query, parentPath, showHidden(ctx))
	if err != nil {
		done(err)
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	files := make([]MediaFile, 0, 128)

	for rows.Next() {
		var file MediaFile
		var modTime int64
		var mimeType sql.NullString
		var isFavorite int
		var tagsString sql.NullString

		if err := rows.Scan(
			&file.ID, &file.Name, &file.Path, &file.ParentPath,
			&file.Type, &file.Size, &modTime, &mimeType,
			&isFavorite, &tagsString,
		); err != nil {
			done(err)
			return nil, err
		}

		file.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			file.MimeType = mimeType.String
		}
		file.ThumbnailURL = thumbnailURL(file.Path)
		file.IsFavorite = isFavorite == 1

		if tagsString.Valid && tagsString.String != "" {
			file.Tags = strings.Split(tagsString.String, ",")
		}

		files = append(files, file)
	}

	if err := d.markHidden(ctx, files); err != nil {
		done(err)
		return nil, err
	}

	done(nil)
	return files, nil
}

// GetMediaInDirectoryPaged returns media files in a directory with optional pagination and the
// total count of matching files.  When limit <= 0 all files are returned (identical to
// GetMediaInDirectory) and Total == len(Items).  When limit > 0 only the window
// [offset, offset+limit) is returned; Total reflects the full unpaged count.
func (d *Database) GetMediaInDirectoryPaged(ctx context.Context, parentPath string, sortField SortField, sortOrder SortOrder, offset, limit int) ([]MediaFile, int, error) {
	done := d.observeQuery("get_media_in_directory_paged")

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if sortField == "" {
		sortField = SortByName
	}
	if sortOrder == "" {
		sortOrder = SortAsc
	}

	sortColumn := getSortColumn(sortField)
	sortDir := SortAscUpper
	if sortOrder == SortDesc {
		sortDir = SortDescUpper
	}

	if sortColumn == NameCollation {
		sortColumn = NameCollationStr
	} else {
		sortColumn = "f." + sortColumn
	}

	allowedColumns := map[string]bool{
		NameCollationStr:  true,
		sortColumnModTime: true,
		sortColumnSize:    true,
		sortColumnType:    true,
	}
	allowedSortDirs := map[string]bool{SortAscUpper: true, SortDescUpper: true}
	if !allowedColumns[sortColumn] {
		sortColumn = NameCollationStr
	}
	if !allowedSortDirs[sortDir] {
		sortDir = SortAscUpper
	}

	secondarySort := ""
	if sortField != SortByName && sortField != "" {
		secondarySort = ", " + NameCollationStr + " ASC"
	}

	// Count total matching files first (needed for the pagination envelope).
	var total int
	countQuery := `SELECT COUNT(*) FROM files WHERE parent_path = ? AND type IN ('image', 'video') AND ` +
		visibleClause("files.path")
	if err := d.reader.QueryRowContext(ctx, countQuery, parentPath, showHidden(ctx)).Scan(&total); err != nil {
		done(err)
		return nil, 0, fmt.Errorf("get_media_in_directory_paged count: %w", err)
	}

	// Build the data query, appending LIMIT/OFFSET only when pagination is requested.
	var dataQuery string
	if limit > 0 {
		dataQuery = fmt.Sprintf(`
			SELECT
				f.id, f.name, f.path, f.parent_path, f.type, f.size, f.mod_time, f.mime_type,
				EXISTS(SELECT 1 FROM favorites WHERE path = f.path) AS is_favorite,
				(SELECT GROUP_CONCAT(t.name, ',')
				 FROM file_tags ft
				 JOIN tags t ON ft.tag_id = t.id
				 WHERE ft.file_path = f.path) AS tags
			FROM files f
			WHERE f.parent_path = ? AND f.type IN ('image', 'video') AND %s
			ORDER BY %s %s%s
			LIMIT ? OFFSET ?
		`, visibleClause("f.path"), sortColumn, sortDir, secondarySort) //nolint:gosec // sortColumn/sortDir validated above
	} else {
		dataQuery = fmt.Sprintf(`
			SELECT
				f.id, f.name, f.path, f.parent_path, f.type, f.size, f.mod_time, f.mime_type,
				EXISTS(SELECT 1 FROM favorites WHERE path = f.path) AS is_favorite,
				(SELECT GROUP_CONCAT(t.name, ',')
				 FROM file_tags ft
				 JOIN tags t ON ft.tag_id = t.id
				 WHERE ft.file_path = f.path) AS tags
			FROM files f
			WHERE f.parent_path = ? AND f.type IN ('image', 'video') AND %s
			ORDER BY %s %s%s
		`, visibleClause("f.path"), sortColumn, sortDir, secondarySort) //nolint:gosec // sortColumn/sortDir validated above
	}

	var rows *sql.Rows
	var err error
	if limit > 0 {
		rows, err = d.reader.QueryContext(ctx, dataQuery, parentPath, showHidden(ctx), limit, offset)
	} else {
		rows, err = d.reader.QueryContext(ctx, dataQuery, parentPath, showHidden(ctx))
	}
	if err != nil {
		done(err)
		return nil, 0, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	capacity := total
	if limit > 0 && limit < capacity {
		capacity = limit
	}
	if capacity < 0 {
		capacity = 0
	}
	files := make([]MediaFile, 0, capacity)

	for rows.Next() {
		var file MediaFile
		var modTime int64
		var mimeType sql.NullString
		var isFavorite int
		var tagsString sql.NullString

		if err := rows.Scan(
			&file.ID, &file.Name, &file.Path, &file.ParentPath,
			&file.Type, &file.Size, &modTime, &mimeType,
			&isFavorite, &tagsString,
		); err != nil {
			done(err)
			return nil, 0, err
		}

		file.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			file.MimeType = mimeType.String
		}
		file.ThumbnailURL = thumbnailURL(file.Path)
		file.IsFavorite = isFavorite == 1

		if tagsString.Valid && tagsString.String != "" {
			file.Tags = strings.Split(tagsString.String, ",")
		}

		files = append(files, file)
	}

	if err := d.markHidden(ctx, files); err != nil {
		done(err)
		return nil, 0, err
	}

	done(nil)
	return files, total, nil
}

// GetMediaFilesInFolder returns media files directly within a folder (for folder thumbnails).
func (d *Database) GetMediaFilesInFolder(ctx context.Context, folderPath string, limit int) ([]MediaFile, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()

	if limit <= 0 {
		limit = 10
	}

	//nolint:gosec // G202 - constant clause text; values are bound parameters
	query := `
		SELECT id, name, path, parent_path, type, size, mod_time, mime_type
		FROM files
		WHERE parent_path = ? AND type IN (?, ?) AND ` + thumbnailSourceClause() + `
		ORDER BY name COLLATE NOCASE
		LIMIT ?
	`

	rows, err := d.reader.QueryContext(ctx, query, folderPath, FileTypeImage, FileTypeVideo,
		folderPath, folderPath, folderPath, limit)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	files := make([]MediaFile, 0, limit)
	for rows.Next() {
		var f MediaFile
		var modTime int64
		var mimeType sql.NullString

		if err := rows.Scan(&f.ID, &f.Name, &f.Path, &f.ParentPath, &f.Type, &f.Size, &modTime, &mimeType); err != nil {
			return nil, err
		}

		f.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			f.MimeType = mimeType.String
		}

		files = append(files, f)
	}

	return files, rows.Err()
}

// CalculateStats uses a prepared statement for the stats query.
func (d *Database) CalculateStats() (IndexStats, error) {
	done := d.observeQuery("calculate_stats")

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	var stats IndexStats

	err := d.stmts.calcStats.QueryRowContext(ctx).Scan(
		&stats.TotalFiles,
		&stats.TotalFolders,
		&stats.TotalImages,
		&stats.TotalVideos,
		&stats.TotalPlaylists,
		&stats.TotalFavorites,
		&stats.TotalTags,
	)
	done(err)

	if err != nil {
		return stats, err
	}

	return stats, nil
}

// GetSubfolders returns all immediate subfolders of a given path.
func (d *Database) GetSubfolders(ctx context.Context, parentPath string) ([]MediaFile, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()

	//nolint:gosec // G202 - constant clause text; values are bound parameters
	query := `
		SELECT id, name, path, parent_path, type, size, mod_time, mime_type
		FROM files
		WHERE parent_path = ? AND type = ? AND ` + thumbnailSourceClause() + `
		ORDER BY name COLLATE NOCASE
	`

	rows, err := d.reader.QueryContext(ctx, query, parentPath, FileTypeFolder,
		parentPath, parentPath, parentPath)
	if err != nil {
		return nil, fmt.Errorf("failed to query subfolders: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	folders := make([]MediaFile, 0, 64)
	for rows.Next() {
		var f MediaFile
		var modTime int64
		var mimeType sql.NullString

		err := rows.Scan(
			&f.ID,
			&f.Name,
			&f.Path,
			&f.ParentPath,
			&f.Type,
			&f.Size,
			&modTime,
			&mimeType,
		)
		if err != nil {
			logging.Warn("error scanning subfolder row: %v", err)
			continue
		}

		f.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			f.MimeType = mimeType.String
		}

		folders = append(folders, f)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating subfolder rows: %w", err)
	}

	return folders, nil
}

// GetMediaFilesForThumbnailsPaged returns a page of media files (images, videos, folders)
// for thumbnail generation, ordered by path. A stable ORDER BY path ASC is used rather
// than depth-first ordering: it is index-friendly (no computed expression), and any folder
// thumbnail that depends on not-yet-generated child content self-corrects on the next
// periodic run — an acceptable trade-off for the rare initial case on a fresh installation.
func (d *Database) GetMediaFilesForThumbnailsPaged(ctx context.Context, offset, limit int) ([]MediaFile, error) {
	done := d.observeQuery("get_media_files_for_thumbnails_paged")

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	query := `
		SELECT id, name, path, parent_path, type, size, mod_time, mime_type
		FROM files
		WHERE type IN (?, ?, ?)
		ORDER BY path ASC
		LIMIT ? OFFSET ?
	`

	rows, err := d.reader.QueryContext(ctx, query, FileTypeFolder, FileTypeImage, FileTypeVideo, limit, offset)
	if err != nil {
		done(err)
		return nil, fmt.Errorf("failed to query media files: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	files := make([]MediaFile, 0, limit)
	for rows.Next() {
		var f MediaFile
		var modTime int64
		var mimeType sql.NullString

		err := rows.Scan(
			&f.ID,
			&f.Name,
			&f.Path,
			&f.ParentPath,
			&f.Type,
			&f.Size,
			&modTime,
			&mimeType,
		)
		if err != nil {
			logging.Warn("error scanning media file row: %v", err)
			continue
		}

		f.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			f.MimeType = mimeType.String
		}

		files = append(files, f)
	}

	if err := rows.Err(); err != nil {
		done(err)
		return nil, fmt.Errorf("error iterating media file rows: %w", err)
	}

	done(nil)
	return files, nil
}

// GetMediaFilesForAutoTaggingPaged returns a page of image and video files
// eligible for EXIF auto-tagging, ordered by path.
func (d *Database) GetMediaFilesForAutoTaggingPaged(ctx context.Context, offset, limit int) ([]MediaFile, error) {
	done := d.observeQuery("get_media_files_for_autotagging_paged")

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	query := `
		SELECT id, name, path, parent_path, type, size, mod_time, mime_type
		FROM files
		WHERE type IN (?, ?)
		ORDER BY path ASC
		LIMIT ? OFFSET ?
	`

	rows, err := d.reader.QueryContext(ctx, query, FileTypeImage, FileTypeVideo, limit, offset)
	if err != nil {
		done(err)
		return nil, fmt.Errorf("failed to query EXIF auto-tagging files: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	files := make([]MediaFile, 0, limit)
	for rows.Next() {
		var f MediaFile
		var modTime int64
		var mimeType sql.NullString

		err := rows.Scan(
			&f.ID,
			&f.Name,
			&f.Path,
			&f.ParentPath,
			&f.Type,
			&f.Size,
			&modTime,
			&mimeType,
		)
		if err != nil {
			logging.Warn("error scanning EXIF auto-tagging file row: %v", err)
			continue
		}

		f.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			f.MimeType = mimeType.String
		}

		files = append(files, f)
	}

	if err := rows.Err(); err != nil {
		done(err)
		return nil, fmt.Errorf("error iterating EXIF auto-tagging file rows: %w", err)
	}

	done(nil)
	return files, nil
}

// CountMediaFilesForThumbnails returns the total number of media files (images, videos,
// folders) eligible for thumbnail generation. This matches the population returned by
// GetMediaFilesForThumbnailsPaged so that progress reporting shows an accurate denominator.
func (d *Database) CountMediaFilesForThumbnails(ctx context.Context) (int, error) {
	done := d.observeQuery("count_media_files_for_thumbnails")

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	query := `SELECT COUNT(*) FROM files WHERE type IN (?, ?, ?)`

	var count int
	err := d.reader.QueryRowContext(ctx, query, FileTypeFolder, FileTypeImage, FileTypeVideo).Scan(&count)
	if err != nil {
		done(err)
		return 0, fmt.Errorf("failed to count media files for thumbnails: %w", err)
	}

	done(nil)
	return count, nil
}

// CountMediaFilesForAutoTagging returns the total number of image and video
// files eligible for EXIF auto-tagging.
func (d *Database) CountMediaFilesForAutoTagging(ctx context.Context) (int, error) {
	done := d.observeQuery("count_media_files_for_autotagging")

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	query := `SELECT COUNT(*) FROM files WHERE type IN (?, ?)`

	var count int
	err := d.reader.QueryRowContext(ctx, query, FileTypeImage, FileTypeVideo).Scan(&count)
	if err != nil {
		done(err)
		return 0, fmt.Errorf("failed to count EXIF auto-tagging files: %w", err)
	}

	done(nil)
	return count, nil
}

// GetFilesUpdatedSince returns media files updated after the given timestamp.
func (d *Database) GetFilesUpdatedSince(ctx context.Context, since time.Time) ([]MediaFile, error) {
	done := d.observeQuery("get_files_updated_since")

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	adjustedSince := since.Add(-10 * time.Second)
	sinceTimestamp := adjustedSince.Unix()

	logging.Debug("GetFilesUpdatedSince: since=%v, adjusted=%v, timestamp=%d",
		since.Format(time.RFC3339), adjustedSince.Format(time.RFC3339), sinceTimestamp)

	query := `
		SELECT id, name, path, parent_path, type, size, mod_time, mime_type, content_updated_at
		FROM files
		WHERE type IN (?, ?, ?) AND COALESCE(content_updated_at, updated_at) > ?
		ORDER BY path
	`

	rows, err := d.reader.QueryContext(ctx, query, FileTypeImage, FileTypeVideo, FileTypeFolder, sinceTimestamp)
	if err != nil {
		done(err)
		return nil, fmt.Errorf("failed to query updated files: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			logging.Error("error closing rows: %v", closeErr)
		}
	}()

	files := make([]MediaFile, 0, 256)
	for rows.Next() {
		var file MediaFile
		var modTime int64
		var contentUpdatedAt int64
		var mimeType sql.NullString

		err = rows.Scan(&file.ID, &file.Name, &file.Path, &file.ParentPath, &file.Type, &file.Size, &modTime, &mimeType, &contentUpdatedAt)
		if err != nil {
			done(err)
			return nil, fmt.Errorf("scan file: %w", err)
		}

		file.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			file.MimeType = mimeType.String
		}

		files = append(files, file)
	}

	if err = rows.Err(); err != nil {
		done(err)
		return nil, fmt.Errorf("iterate files: %w", err)
	}

	logging.Debug("GetFilesUpdatedSince: found %d files updated since %v",
		len(files), since.Format(time.RFC3339))
	done(nil)
	return files, nil
}

// GetFoldersWithUpdatedContents returns folders that contain files updated after the given timestamp.
func (d *Database) GetFoldersWithUpdatedContents(ctx context.Context, since time.Time) ([]MediaFile, error) {
	done := d.observeQuery("get_folders_with_updated_contents")

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	adjustedSince := since.Add(-10 * time.Second)
	sinceTimestamp := adjustedSince.Unix()

	logging.Debug("GetFoldersWithUpdatedContents: since=%v, adjusted=%v, timestamp=%d",
		since.Format(time.RFC3339), adjustedSince.Format(time.RFC3339), sinceTimestamp)

	query := `
	WITH RECURSIVE
	updated_parents AS (
		SELECT DISTINCT parent_path as path
		FROM files
		WHERE COALESCE(content_updated_at, updated_at) > ? AND parent_path != ''

		UNION

		SELECT
			CASE
				WHEN INSTR(path, '/') > 0
				THEN SUBSTR(path, 1, LENGTH(path) - LENGTH(SUBSTR(path, INSTR(path, '/') + 1)) - 1)
				ELSE ''
			END as path
		FROM updated_parents
		WHERE path != '' AND INSTR(path, '/') > 0
	)
	SELECT DISTINCT f.id, f.name, f.path, f.parent_path, f.type, f.size, f.mod_time, f.mime_type
	FROM files f
	INNER JOIN updated_parents up ON f.path = up.path
	WHERE f.type = ?
	ORDER BY LENGTH(f.path) DESC, f.path
`

	rows, err := d.reader.QueryContext(ctx, query, sinceTimestamp, FileTypeFolder)
	if err != nil {
		done(err)
		return nil, fmt.Errorf("failed to query folders with updated contents: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			logging.Error("error closing rows: %v", closeErr)
		}
	}()

	folders, err := d.scanMediaFiles(rows)
	if err != nil {
		done(err)
		return nil, err
	}

	logging.Debug("GetFoldersWithUpdatedContents: found %d folders with updated contents since %v",
		len(folders), since.Format(time.RFC3339))
	done(nil)
	return folders, nil
}

// GetAllIndexedPaths returns all file paths currently in the index.
func (d *Database) GetAllIndexedPaths(ctx context.Context) (map[string]struct{}, error) {
	done := d.observeQuery("get_all_indexed_paths")

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	rows, err := d.reader.QueryContext(ctx,
		"SELECT path FROM files WHERE type != ?",
		FileTypePlaylist,
	)
	if err != nil {
		done(err)
		return nil, fmt.Errorf("failed to query indexed paths: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			logging.Error("error closing rows: %v", closeErr)
		}
	}()

	paths := make(map[string]struct{}, 50000)
	var path string
	for rows.Next() {
		if err := rows.Scan(&path); err != nil {
			logging.Warn("error scanning path: %v", err)
			continue
		}
		paths[path] = struct{}{}
	}

	if err := rows.Err(); err != nil {
		done(err)
		return nil, fmt.Errorf("error iterating paths: %w", err)
	}

	logging.Debug("GetAllIndexedPaths: loaded %d paths", len(paths))
	done(nil)
	return paths, nil
}

// SniffedType is one indexed file's stored classification, keyed by the file
// identity it was derived from.  The indexer uses it to decide whether a content
// sniff — which has to open the file — can be skipped on the next run.
type SniffedType struct {
	Size     int64
	ModTime  time.Time
	Type     FileType
	MimeType string
}

// GetSniffCache returns the stored classification of every indexed image and
// video, keyed by path.  Folders and playlists are excluded: they are never
// content-sniffed, so carrying them would only grow the map.
func (d *Database) GetSniffCache(ctx context.Context) (map[string]SniffedType, error) {
	done := d.observeQuery("get_sniff_cache")

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	rows, err := d.reader.QueryContext(ctx,
		"SELECT path, size, mod_time, type, COALESCE(mime_type, '') FROM files WHERE type IN (?, ?)",
		FileTypeImage, FileTypeVideo,
	)
	if err != nil {
		done(err)
		return nil, fmt.Errorf("failed to query sniff cache: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			logging.Error("error closing rows: %v", closeErr)
		}
	}()

	cache := make(map[string]SniffedType, 50000)
	for rows.Next() {
		var (
			path    string
			entry   SniffedType
			modTime int64
		)
		if err := rows.Scan(&path, &entry.Size, &modTime, &entry.Type, &entry.MimeType); err != nil {
			logging.Warn("error scanning sniff cache row: %v", err)
			continue
		}
		entry.ModTime = time.Unix(modTime, 0)
		cache[path] = entry
	}

	if err := rows.Err(); err != nil {
		done(err)
		return nil, fmt.Errorf("error iterating sniff cache: %w", err)
	}

	logging.Debug("GetSniffCache: loaded %d entries", len(cache))
	done(nil)
	return cache, nil
}

// scanMediaFiles is a helper to scan rows into MediaFile slices.
func (d *Database) scanMediaFiles(rows *sql.Rows) ([]MediaFile, error) {
	files := make([]MediaFile, 0, 128)
	for rows.Next() {
		var f MediaFile
		var modTime int64
		var mimeType sql.NullString

		err := rows.Scan(
			&f.ID,
			&f.Name,
			&f.Path,
			&f.ParentPath,
			&f.Type,
			&f.Size,
			&modTime,
			&mimeType,
		)
		if err != nil {
			logging.Warn("error scanning media file row: %v", err)
			continue
		}

		f.ModTime = time.Unix(modTime, 0)
		if mimeType.Valid {
			f.MimeType = mimeType.String
		}

		files = append(files, f)
	}

	return files, rows.Err()
}

// parseTagFilters extracts tag:name and -tag:name patterns from a query
func parseTagFilters(query string) (string, []TagFilter) {
	var filters []TagFilter
	result := strings.Builder{}
	i := 0

	for i < len(query) {
		i = skipWhitespace(query, i)
		if i >= len(query) {
			break
		}

		tagFilter, newPos, found := tryParseTagPattern(query, i)
		if found {
			if tagFilter.Name != "" {
				filters = append(filters, tagFilter)
			}
			i = newPos
			continue
		}

		i = addWordToResult(&result, query, i)
	}

	return strings.TrimSpace(result.String()), filters
}

// skipWhitespace advances the position past any whitespace characters
func skipWhitespace(s string, pos int) int {
	for pos < len(s) && s[pos] == ' ' {
		pos++
	}
	return pos
}

// tryParseTagPattern attempts to parse a tag pattern at the given position
func tryParseTagPattern(s string, pos int) (TagFilter, int, bool) {
	if pos+8 <= len(s) && strings.ToLower(s[pos:pos+8]) == "not tag:" {
		tagName := extractTagName(s, pos+8)
		return TagFilter{Name: tagName, Excluded: true}, findTagEnd(s, pos+8), true
	}

	if pos+5 <= len(s) && strings.ToLower(s[pos:pos+5]) == "-tag:" {
		tagName := extractTagName(s, pos+5)
		return TagFilter{Name: tagName, Excluded: true}, findTagEnd(s, pos+5), true
	}

	if pos+4 <= len(s) && strings.ToLower(s[pos:pos+4]) == TagPrefix {
		tagName := extractTagName(s, pos+4)
		return TagFilter{Name: tagName, Excluded: false}, findTagEnd(s, pos+4), true
	}

	return TagFilter{}, pos, false
}

// extractTagName extracts and trims the tag name from the given position to the end
func extractTagName(s string, start int) string {
	end := findTagEnd(s, start)
	return strings.TrimSpace(s[start:end])
}

// addWordToResult adds the next word from the query to the result builder
func addWordToResult(result *strings.Builder, s string, pos int) int {
	wordEnd := pos
	for wordEnd < len(s) && s[wordEnd] != ' ' {
		wordEnd++
	}
	if result.Len() > 0 {
		result.WriteByte(' ')
	}
	result.WriteString(s[pos:wordEnd])
	return wordEnd
}

// findTagEnd finds where a tag name ends
func findTagEnd(s string, start int) int {
	end := start
	for end < len(s) {
		remaining := s[end:]

		if remaining != "" && remaining[0] == ' ' {
			afterSpace := strings.TrimLeft(remaining, " ")
			afterSpaceLower := strings.ToLower(afterSpace)

			if strings.HasPrefix(afterSpaceLower, TagPrefix) ||
				strings.HasPrefix(afterSpaceLower, "-tag:") ||
				strings.HasPrefix(afterSpaceLower, "not tag:") {
				return end
			}
		}

		end++
	}
	return end
}

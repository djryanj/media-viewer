package database

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"media-viewer/internal/logging"
)

// Hiding declutters browsing: a hidden file or folder, and everything inside a
// hidden folder, is left out of listings, search and tag results. It is not an
// access control. Favorites and collections still show hidden items.
//
// Rows are keyed by path, so hidden state survives reindexing.

type showHiddenKey struct{}

// WithHidden returns a context whose browsing queries include hidden items,
// marked as such.
func WithHidden(ctx context.Context) context.Context {
	return context.WithValue(ctx, showHiddenKey{}, true)
}

func showHidden(ctx context.Context) bool {
	show, _ := ctx.Value(showHiddenKey{}).(bool)
	return show
}

// underHidden is true when the path in column is a hidden_items row h, or is
// inside one.
func underHidden(column string) string {
	return fmt.Sprintf(
		"(%[1]s = h.path OR substr(%[1]s, 1, length(h.path) + 1) = h.path || '/')", column)
}

// visibleClause is an SQL condition that drops hidden paths. It takes one
// parameter: showHidden(ctx), which turns it off.
func visibleClause(column string) string {
	return "(? OR NOT EXISTS (SELECT 1 FROM hidden_items h WHERE " + underHidden(column) + "))"
}

// thumbnailSourceClause drops paths hidden by a row inside the folder being
// thumbnailed, so a hidden folder keeps its own thumbnail. It takes the folder
// path three times.
func thumbnailSourceClause() string {
	return "NOT EXISTS (SELECT 1 FROM hidden_items h WHERE " + underHidden("files.path") +
		" AND (? = '' OR substr(h.path, 1, length(?) + 1) = ? || '/'))"
}

// normalizeHiddenPaths trims slashes and drops the root and repeats.
func normalizeHiddenPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.Trim(p, "/")
		if p == "" || p == "." || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// HideItems hides the given files and folders.
func (d *Database) HideItems(ctx context.Context, paths []string) error {
	return d.updateHidden(ctx, "hide_items",
		"INSERT INTO hidden_items (path, created_at) VALUES (?, ?) ON CONFLICT(path) DO NOTHING",
		paths, time.Now().Unix())
}

// UnhideItems removes the given files and folders from the hidden list.
func (d *Database) UnhideItems(ctx context.Context, paths []string) error {
	return d.updateHidden(ctx, "unhide_items", "DELETE FROM hidden_items WHERE path = ?", paths)
}

func (d *Database) updateHidden(ctx context.Context, operation, query string, paths []string, extra ...any) (err error) {
	done := d.observeQuery(operation)
	defer func() { done(err) }()

	ctx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()

	tx, err := d.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	for _, p := range normalizeHiddenPaths(paths) {
		if _, err = tx.ExecContext(ctx, query, append([]any{p}, extra...)...); err != nil {
			return fmt.Errorf("%s %q: %w", operation, p, err)
		}
	}
	return tx.Commit()
}

// hiddenPaths returns the paths hidden directly.
func (d *Database) hiddenPaths(ctx context.Context) (map[string]bool, error) {
	rows, err := d.reader.QueryContext(ctx, "SELECT path FROM hidden_items")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logging.Error("error closing rows: %v", err)
		}
	}()

	hidden := make(map[string]bool)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		hidden[p] = true
	}
	return hidden, rows.Err()
}

// markHidden flags the hidden items when the context includes them. Without
// them there is nothing to flag.
func (d *Database) markHidden(ctx context.Context, items []MediaFile) error {
	if !showHidden(ctx) || len(items) == 0 {
		return nil
	}
	hidden, err := d.hiddenPaths(ctx)
	if err != nil {
		return fmt.Errorf("load hidden paths: %w", err)
	}
	if len(hidden) == 0 {
		return nil
	}
	for i := range items {
		item := &items[i]
		item.Hidden = hidden[item.Path]
		for dir := path.Dir(item.Path); dir != "." && dir != "/"; dir = path.Dir(dir) {
			if hidden[dir] {
				item.Hidden, item.HiddenInherited = true, true
				break
			}
		}
	}
	return nil
}

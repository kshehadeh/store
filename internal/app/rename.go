package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kshehadeh/store/internal/tags"
)

// Rename changes the title of a discoverable item without changing its
// content, tags, or other fields.
func (a *App) Rename(ctx context.Context, id, title string) error {
	return a.rename(ctx, id, "", title)
}

// renameFrom renames an item only if its title is still from, so a reviewed
// batch rename never overwrites a change made elsewhere.
func (a *App) renameFrom(ctx context.Context, id, from, title string) error {
	if from == "" {
		return errors.New("current item name is required")
	}
	return a.rename(ctx, id, from, title)
}

func (a *App) rename(ctx context.Context, id, from, title string) error {
	title = strings.TrimSpace(title)
	if id == "" {
		return errors.New("item ID is required")
	}
	if title == "" {
		return errors.New("item name cannot be empty")
	}
	if strings.ContainsAny(title, "\r\n") {
		return errors.New("item name cannot contain line breaks")
	}

	item, err := a.Provider.GetItem(ctx, id)
	if err != nil {
		return err
	}
	if !tags.Discoverable(item.Tags) {
		return fmt.Errorf("item %s has no store/ tag and cannot be renamed with store", id)
	}
	if from != "" && item.Title != from {
		return fmt.Errorf("item was renamed to %q since the suggestion was made", item.Title)
	}
	if item.Title == title {
		return nil
	}
	return a.Provider.RenameItem(ctx, id, title)
}

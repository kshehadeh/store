package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/kshehadeh/store/internal/provider"
	"github.com/kshehadeh/store/internal/tags"
)

func replacementKind(item provider.Item) string {
	if !tags.Has(item.Tags, tags.Managed) {
		return ""
	}
	if item.Kind == provider.KindNote {
		return tags.TypeText
	}
	if item.Kind == provider.KindDocument {
		kind := typeLabel(item)
		if slices.Contains(addKinds, kind) {
			return kind
		}
	}
	return ""
}

func (m *explorerModel) openReplace() {
	item, ok := m.selectedItem()
	if !ok {
		return
	}
	kind := replacementKind(item)
	if kind == "" {
		m.status = "Only store-managed files, folders, and text can be replaced."
		return
	}
	m.add = addFlow{kindIndex: slices.Index(addKinds, kind), replacing: &item}
	m.status = ""
	m.filter.Blur()
	m.openAddSource()
}

func (m explorerModel) replaceKeepOptions() KeepOptions {
	item := m.add.replacing
	o := KeepOptions{Name: item.Title, replaceID: item.ID}
	if m.add.kind() == tags.TypeText {
		text := m.add.textValue()
		o.Text, o.TextContent = true, &text
	} else {
		o.Path = m.add.path
	}
	return o
}

// keepTarget rechecks ownership and type at save time. Replacing by ID must
// never create a new item or overwrite a different item with the same name.
func (a *App) keepTarget(ctx context.Context, o KeepOptions, name, kind string) (*provider.Item, error) {
	if o.replaceID == "" {
		return a.findForKeep(ctx, name, kind)
	}
	detail, err := a.Provider.GetItem(ctx, o.replaceID)
	if err != nil {
		return nil, err
	}
	if detail.ID != o.replaceID || detail.Title != name || replacementKind(detail.Item) != kind {
		return nil, fmt.Errorf("selected item changed or is no longer a managed %s; cancel and select it again", kind)
	}
	return &detail.Item, nil
}

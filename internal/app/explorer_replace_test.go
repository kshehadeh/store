package app

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/kshehadeh/store/internal/provider"
	"github.com/kshehadeh/store/internal/tags"
)

var ctrlU = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}

type replaceProvider struct {
	sessionProvider
	updatedID string
	updateErr error
	getErr    error
	extra     []provider.Item
	calls     int
}

func (p *replaceProvider) GetItem(ctx context.Context, id string) (provider.Detail, error) {
	return p.detail, p.getErr
}

func (p *replaceProvider) ListItems(context.Context) ([]provider.Item, error) {
	return append([]provider.Item{p.detail.Item}, p.extra...), p.listErr
}

func (p *replaceProvider) UpdateDocument(_ context.Context, id string, doc provider.Document) error {
	p.calls++
	if p.updateErr != nil {
		return p.updateErr
	}
	data, err := io.ReadAll(doc.Content)
	p.updatedID, p.data = id, data
	p.detail.Title, p.detail.Tags, p.detail.FileName = doc.Title, doc.Tags, doc.FileName
	if doc.Description != nil {
		p.detail.Description = *doc.Description
	}
	return err
}

func (p *replaceProvider) UpdateNote(_ context.Context, id string, note provider.Note) error {
	p.calls++
	if p.updateErr != nil {
		return p.updateErr
	}
	p.updatedID, p.data = id, []byte(note.Text)
	p.detail.Title, p.detail.Tags = note.Title, note.Tags
	if note.Description != nil {
		p.detail.Description = *note.Description
	}
	return nil
}

func replacementItem(kind string, native provider.Kind) provider.Item {
	return provider.Item{ID: "selected", Title: "Example", Kind: native, Tags: []string{
		tags.Managed, "store/meta/type/" + kind, "store/meta/host/old",
		"store/meta/source/old/path", "store/team/api", "personal",
	}}
}

func TestReplaceFlowAndSession(t *testing.T) {
	for _, tc := range []struct {
		kind   string
		native provider.Kind
	}{
		{tags.TypeFile, provider.KindDocument},
		{tags.TypeFolder, provider.KindDocument},
		{tags.TypeText, provider.KindNote},
		{tags.TypeText, provider.KindDocument},
	} {
		t.Run(tc.kind+"/"+string(tc.native), func(t *testing.T) {
			dir := addTree(t)
			item := replacementItem(tc.kind, tc.native)
			p := &replaceProvider{sessionProvider: sessionProvider{
				detail: provider.Detail{Item: item, Description: "Keep this description"},
				data:   []byte("original"),
			}, extra: []provider.Item{{ID: "duplicate", Title: item.Title}}}
			s, messages := newTestSession(t, &p.sessionProvider)
			s.app.Provider, s.app.Hostname = p, "new-host"
			s.Update(ctrlU)
			if s.busy || s.browser.add.replacing.ID != item.ID || s.browser.add.step == addChooseType {
				t.Fatal("replacement did not open the correct source prompt")
			}
			text := "  new\tvalue\nsecond\n"
			switch tc.kind {
			case tags.TypeFile:
				s.Update(tea.PasteMsg{Content: "notes"})
			case tags.TypeFolder:
				s.Update(tea.PasteMsg{Content: "conf"})
			case tags.TypeText:
				s.Update(key(tea.KeyEnter))
				if s.browser.add.textErr == "" {
					t.Fatal("empty replacement accepted")
				}
				s.Update(tea.PasteMsg{Content: text})
				if strings.Contains(s.View().Content, "new\tvalue") {
					t.Fatal("text replacement exposed input")
				}
			}
			s.Update(key(tea.KeyEnter))
			if s.browser.add.step != addConfirmReplace || p.calls != 0 {
				t.Fatal("replacement skipped confirmation")
			}
			// Escape goes back without losing input; confirmation rejects other answers.
			s.Update(key(tea.KeyEscape))
			s.Update(key(tea.KeyEnter))
			s.Update(key(tea.KeyEnter))
			if s.busy || s.browser.add.err == "" || p.calls != 0 {
				t.Fatal("empty confirmation wrote content")
			}
			for _, size := range [][2]int{{120, 40}, {80, 24}, {60, 18}, {40, 12}} {
				s.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				modal := s.browser.addModalView()
				if lipgloss.Width(modal) > size[0] || lipgloss.Height(modal) > size[1] {
					t.Fatalf("replacement confirmation overflows %v", size)
				}
			}
			s.Update(tea.PasteMsg{Content: "yes"})
			runSessionAction(t, s, messages, key(tea.KeyEnter), nil, false)
			if p.updatedID != item.ID || p.calls != 1 || s.busy || s.browser.add.step != addInactive {
				t.Fatal("replacement did not update only the selected item and close")
			}
			if p.detail.Title != item.Title || p.detail.Description != "Keep this description" ||
				!tags.Has(p.detail.Tags, "personal") || !tags.Has(p.detail.Tags, "store/team/api") ||
				!tags.Has(p.detail.Tags, "store/meta/host/new-host") || tags.Has(p.detail.Tags, "store/meta/host/old") {
				t.Fatalf("replacement metadata = %+v", p.detail)
			}
			selected, _ := s.browser.selectedItem()
			if selected.ID != item.ID || !strings.Contains(s.browser.status, "Replaced content") {
				t.Fatal("replacement lost selection or status")
			}
			switch tc.kind {
			case tags.TypeText:
				if string(p.data) != text || sourceOf(p.detail.Tags) != "" {
					t.Fatal("replacement changed text or retained file source")
				}
			case tags.TypeFile:
				if string(p.data) != "notes.txt" || p.detail.FileName != "notes.txt" || sourceOf(p.detail.Tags) != dir {
					t.Fatal("replacement file does not match selected source")
				}
			case tags.TypeFolder:
				z, err := zip.NewReader(bytes.NewReader(p.data), int64(len(p.data)))
				if err != nil || len(z.File) != 1 || z.File[0].Name != "app.yml" {
					t.Fatalf("replacement folder ZIP: %v", err)
				}
				f, err := z.File[0].Open()
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(f)
				f.Close()
				if err != nil || string(data) != "conf/app.yml" || p.detail.FileName != "conf.zip" {
					t.Fatal("replacement folder contents are wrong")
				}
			}
		})
	}
}

func TestReplaceRefusesUnsafeTargetsAndChangedSources(t *testing.T) {
	dir := addTree(t)
	for _, mutate := range []func(*replaceProvider){
		func(p *replaceProvider) { p.getErr = errors.New("deleted") },
		func(p *replaceProvider) { p.detail.Title = "Renamed" },
		func(p *replaceProvider) { p.detail.ID = "different" },
		func(p *replaceProvider) { p.detail.Tags = []string{"store/team/api"} },
		func(p *replaceProvider) { p.detail.Kind = provider.KindFields },
		func(p *replaceProvider) { p.detail.Tags = []string{tags.Managed, "store/meta/type/folder"} },
	} {
		item := replacementItem(tags.TypeFile, provider.KindDocument)
		p := &replaceProvider{sessionProvider: sessionProvider{detail: provider.Detail{Item: item}}}
		mutate(p)
		a := &App{Provider: p}
		_, err := a.keep(context.Background(), KeepOptions{Name: item.Title, replaceID: item.ID, Path: filepath.Join(dir, "notes.txt")})
		if err == nil || p.calls != 0 {
			t.Fatal("unsafe target was updated")
		}
	}
	// The file may become a folder after selection. Do not silently change type.
	item := replacementItem(tags.TypeFile, provider.KindDocument)
	p := &replaceProvider{sessionProvider: sessionProvider{detail: provider.Detail{Item: item}}}
	_, err := (&App{Provider: p}).keep(context.Background(), KeepOptions{Name: item.Title, replaceID: item.ID, Path: filepath.Join(dir, "conf")})
	if err == nil || p.calls != 0 {
		t.Fatal("changed source type was accepted")
	}
}

func TestReplaceCancelAndUnavailableItems(t *testing.T) {
	for _, item := range []provider.Item{
		{ID: "a", Kind: provider.KindDocument, Tags: []string{"store/team/api"}},
		{ID: "a", Kind: provider.KindFields, Tags: []string{tags.Managed}},
	} {
		m := send(t, newExplorerModel("vault", []provider.Item{item}, "", "", ""), ctrlU)
		if m.add.step != addInactive || m.done || m.status == "" {
			t.Fatal("unmanaged item offered replacement")
		}
	}
	m := send(t, newExplorerModel("vault", nil, "", "", ""), ctrlU)
	if m.done || m.add.step != addInactive {
		t.Fatal("empty selection offered replacement")
	}
	item := replacementItem(tags.TypeText, provider.KindNote)
	m = send(t, newExplorerModel("vault", []provider.Item{item}, "", "", ""), ctrlU,
		tea.PasteMsg{Content: "draft"}, key(tea.KeyEnter), key(tea.KeyEscape))
	if m.add.textValue() != "draft" {
		t.Fatal("back lost draft")
	}
	m = send(t, m, key(tea.KeyEscape))
	if m.add.step != addInactive || m.add.replacing != nil || !m.filter.Focused() {
		t.Fatal("cancel retained replacement")
	}
}

func TestReplaceFailureRetryAndRefreshFailure(t *testing.T) {
	item := replacementItem(tags.TypeText, provider.KindNote)
	p := &replaceProvider{sessionProvider: sessionProvider{detail: provider.Detail{Item: item}}, updateErr: errors.New("offline")}
	s, messages := newTestSession(t, &p.sessionProvider)
	s.app.Provider = p
	s.Update(ctrlU)
	s.Update(tea.PasteMsg{Content: "draft"})
	s.Update(key(tea.KeyEnter))
	s.Update(tea.PasteMsg{Content: "yes"})
	runSessionAction(t, s, messages, key(tea.KeyEnter), nil, false)
	if s.browser.add.textValue() != "draft" || s.browser.add.err != "offline" || s.browser.add.confirm.value() != "" || s.busy {
		t.Fatal("failed replacement cannot be safely retried")
	}
	p.updateErr, p.listErr = nil, errors.New("refresh offline")
	s.Update(tea.PasteMsg{Content: "yes"})
	runSessionAction(t, s, messages, key(tea.KeyEnter), nil, false)
	if string(p.data) != "draft" || p.calls != 2 || s.browser.add.step != addInactive ||
		s.result == nil || !strings.Contains(s.result.GetContent(), "Could not refresh") {
		t.Fatal("refresh failure retained a successful replacement for retry")
	}
	if !slices.Contains(p.detail.Tags, "personal") {
		t.Fatal("retry lost user tags")
	}
}

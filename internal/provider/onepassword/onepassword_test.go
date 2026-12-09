package onepassword

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kshehadeh/store/internal/provider"
)

type call struct {
	args  []string
	stdin string
}

type recorder struct {
	calls []call
	out   map[string]string
}

func (r *recorder) Run(_ context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	c := call{args: args}
	if stdin != nil {
		b, _ := io.ReadAll(stdin)
		c.stdin = string(b)
	}
	r.calls = append(r.calls, c)
	return []byte(r.out[strings.Join(args[:2], " ")]), nil
}

func TestCreateSendsPayloadOnStdin(t *testing.T) {
	r := &recorder{out: map[string]string{"document create": `{"uuid":"abc"}`}}
	a, err := New(r, map[string]string{"vault_id": "V1", "account": "ACCT"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.CreateDocument(context.Background(), provider.Document{
		Title: "root-env", FileName: ".env", Tags: []string{"store/a", "store/b"}, Content: strings.NewReader("SECRET=1"),
	})
	if err != nil || id != "abc" {
		t.Fatalf("CreateDocument = %q, %v", id, err)
	}
	c := r.calls[0]
	want := []string{"document", "create", "-", "--vault", "V1", "--title", "root-env", "--file-name", ".env", "--tags", "store/a,store/b", "--format", "json", "--account", "ACCT"}
	if !slices.Equal(c.args, want) {
		t.Errorf("args = %q", c.args)
	}
	if c.stdin != "SECRET=1" {
		t.Errorf("stdin = %q", c.stdin)
	}
}

func TestCreateSetsDescriptionAsCustomTextField(t *testing.T) {
	r := &recorder{out: map[string]string{"document create": `{"uuid":"abc"}`}}
	a, err := New(r, map[string]string{"vault_id": "V1"})
	if err != nil {
		t.Fatal(err)
	}
	description := "Local API settings"
	id, err := a.CreateDocument(context.Background(), provider.Document{
		Title: "root-env", FileName: ".env", Description: &description, Content: strings.NewReader("SECRET=1"),
	})
	if err != nil || id != "abc" {
		t.Fatalf("CreateDocument = %q, %v", id, err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("got %d op calls; want create plus description edit", len(r.calls))
	}
	want := []string{"item", "edit", "abc", "Description[text]=Local API settings", "--vault", "V1"}
	if !slices.Equal(r.calls[1].args, want) {
		t.Errorf("description args = %q; want %q", r.calls[1].args, want)
	}
}

func TestUpdateDocumentSetsDescriptionWhenProvided(t *testing.T) {
	r := &recorder{}
	a, err := New(r, map[string]string{"vault_id": "V1"})
	if err != nil {
		t.Fatal(err)
	}
	description := "Updated description"
	err = a.UpdateDocument(context.Background(), "abc", provider.Document{
		Title: "root-env", FileName: ".env", Tags: []string{"store/managed"},
		Description: &description, Content: strings.NewReader("SECRET=2"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("got %d op calls; want document edit plus description edit", len(r.calls))
	}
	want := []string{"item", "edit", "abc", "Description[text]=Updated description", "--vault", "V1"}
	if !slices.Equal(r.calls[1].args, want) {
		t.Errorf("description args = %q; want %q", r.calls[1].args, want)
	}
}

func TestItemLink(t *testing.T) {
	const link = "https://start.1password.com/open/i?a=ACCT&h=my.1password.com&i=abc&v=V1"
	r := &recorder{out: map[string]string{"item get": link + "\n"}}
	a, err := New(r, map[string]string{"vault_id": "V1", "account": "ACCT"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.ItemLink(context.Background(), "abc")
	if err != nil || got != link {
		t.Fatalf("ItemLink = %q, %v", got, err)
	}
	want := []string{"item", "get", "abc", "--vault", "V1", "--share-link", "--format", "human-readable", "--account", "ACCT"}
	if len(r.calls) != 1 || !slices.Equal(r.calls[0].args, want) {
		t.Fatalf("op calls = %v; want %q", r.calls, want)
	}
	for _, output := range []string{"", `{"fields":[]}`, "file:///tmp/open/i", "https://share.1password.com/s/example"} {
		r.out["item get"] = output
		if got, err := a.ItemLink(context.Background(), "abc"); err == nil || got != "" {
			t.Errorf("ItemLink with output %q = %q, %v; want an error", output, got, err)
		}
	}
}

func TestListMapsCategories(t *testing.T) {
	r := &recorder{out: map[string]string{"item list": `[
		{"id":"1","title":"a","category":"DOCUMENT","tags":["store/x"],"created_at":"2025-01-02T03:04:05Z","updated_at":"2026-01-02T03:04:05.123Z"},
		{"id":"2","title":"b","category":"SECURE_NOTE"},
		{"id":"3","title":"c","category":"API_CREDENTIAL"}]`}}
	a, _ := New(r, map[string]string{"vault_id": "V1"})
	items, err := a.ListItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if items[0].Kind != provider.KindDocument || items[0].Updated.IsZero() || items[1].Kind != provider.KindNote || items[2].Category != "API Credential" {
		t.Errorf("items = %+v", items)
	}
	if items[0].Created.Format(time.RFC3339) != "2025-01-02T03:04:05Z" || !items[1].Created.IsZero() {
		t.Errorf("unexpected creation dates: %v, %v", items[0].Created, items[1].Created)
	}
	if slices.Contains(r.calls[0].args, "--account") {
		t.Error("--account passed without an account")
	}
}

func TestRenameItem(t *testing.T) {
	r := &recorder{}
	a, err := New(r, map[string]string{"vault_id": "V1", "account": "ACCT"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.RenameItem(context.Background(), "item-id", "new title"); err != nil {
		t.Fatal(err)
	}
	want := []string{"item", "edit", "item-id", "--vault", "V1", "--title", "new title", "--account", "ACCT"}
	if !slices.Equal(r.calls[0].args, want) {
		t.Fatalf("RenameItem args = %q; want %q", r.calls[0].args, want)
	}
}

func TestGetItemReadsDescriptionField(t *testing.T) {
	r := &recorder{out: map[string]string{"item get": `{
		"id":"abc","title":"settings","category":"DOCUMENT",
		"tags":["store/meta/managed/v1"],
		"fields":[{"id":"field1","type":"STRING","label":"Description","value":"Local settings"}]
	}`}}
	a, err := New(r, map[string]string{"vault_id": "V1"})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := a.GetItem(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Description != "Local settings" {
		t.Fatalf("Description = %q; want Local settings", detail.Description)
	}
	if slices.Contains(r.calls[0].args, "--reveal") {
		t.Fatal("GetItem revealed concealed fields")
	}
}

func TestUpdateItemMetadata(t *testing.T) {
	r := &recorder{}
	a, err := New(r, map[string]string{"vault_id": "V1", "account": "ACCT"})
	if err != nil {
		t.Fatal(err)
	}
	description := "Updated settings"
	itemTags := []string{"store/meta/managed/v1", "store/environment/dev"}
	if err := a.UpdateItemMetadata(context.Background(), "abc", &description, itemTags); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"item", "edit", "abc", "Description[text]=Updated settings",
		"--vault", "V1", "--tags", "store/meta/managed/v1,store/environment/dev", "--account", "ACCT",
	}
	if !slices.Equal(r.calls[0].args, want) {
		t.Fatalf("UpdateItemMetadata args = %q; want %q", r.calls[0].args, want)
	}
}

func TestUpdateItemMetadataCanPreserveDescription(t *testing.T) {
	r := &recorder{}
	a, _ := New(r, map[string]string{"vault_id": "V1"})
	if err := a.UpdateItemMetadata(context.Background(), "abc", nil, []string{"store/meta/managed/v1"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"item", "edit", "abc", "--vault", "V1", "--tags", "store/meta/managed/v1"}
	if !slices.Equal(r.calls[0].args, want) {
		t.Fatalf("UpdateItemMetadata args = %q; want %q", r.calls[0].args, want)
	}
}

func TestCreateNoteSendsTemplateOnStdin(t *testing.T) {
	r := &recorder{out: map[string]string{"item create": `{"id":"n1"}`}}
	a, err := New(r, map[string]string{"vault_id": "V1", "account": "ACCT"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.CreateNote(context.Background(), provider.Note{
		Title: "token", Tags: []string{"store/a", "store/b"}, Text: "s3cr3t-token",
	})
	if err != nil || id != "n1" {
		t.Fatalf("CreateNote = %q, %v", id, err)
	}
	c := r.calls[0]
	want := []string{"item", "create", "-", "--format", "json", "--account", "ACCT"}
	if !slices.Equal(c.args, want) {
		t.Errorf("args = %q", c.args)
	}
	if strings.Contains(strings.Join(c.args, " "), "s3cr3t-token") {
		t.Error("note text appeared in op arguments")
	}
	var tmpl struct {
		Title    string `json:"title"`
		Category string `json:"category"`
		Vault    struct {
			ID string `json:"id"`
		} `json:"vault"`
		Tags   []string `json:"tags"`
		Fields []struct {
			ID      string `json:"id"`
			Purpose string `json:"purpose"`
			Value   string `json:"value"`
		} `json:"fields"`
	}
	if err := json.Unmarshal([]byte(c.stdin), &tmpl); err != nil {
		t.Fatalf("stdin is not a JSON template: %v", err)
	}
	if tmpl.Title != "token" || tmpl.Category != "SECURE_NOTE" || tmpl.Vault.ID != "V1" ||
		!slices.Equal(tmpl.Tags, []string{"store/a", "store/b"}) ||
		len(tmpl.Fields) != 1 || tmpl.Fields[0].Purpose != "NOTES" || tmpl.Fields[0].Value != "s3cr3t-token" {
		t.Errorf("template = %+v", tmpl)
	}
}

func TestUpdateNotePipesItemBack(t *testing.T) {
	r := &recorder{out: map[string]string{"item get": `{
		"id":"n1","title":"old title","category":"SECURE_NOTE","tags":["store/old"],
		"fields":[
			{"id":"notesPlain","type":"STRING","purpose":"NOTES","label":"notesPlain","value":"old text"},
			{"id":"description","type":"STRING","label":"Description","value":"keep me"}
		]` + "}"}}
	a, err := New(r, map[string]string{"vault_id": "V1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateNote(context.Background(), "n1", provider.Note{
		Title: "new title", Tags: []string{"store/new"}, Text: "new text",
	}); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("got %d op calls; want item get plus item edit", len(r.calls))
	}
	get, edit := r.calls[0], r.calls[1]
	if !slices.Contains(get.args, "--reveal") {
		t.Errorf("get without --reveal: %q", get.args)
	}
	want := []string{"item", "edit", "n1", "--vault", "V1"}
	if !slices.Equal(edit.args, want) {
		t.Errorf("edit args = %q; want %q", edit.args, want)
	}
	if strings.Contains(strings.Join(edit.args, " "), "new text") {
		t.Error("note text appeared in op arguments")
	}
	var tmpl map[string]any
	if err := json.Unmarshal([]byte(edit.stdin), &tmpl); err != nil {
		t.Fatalf("edit stdin is not a JSON template: %v", err)
	}
	if tmpl["title"] != "new title" {
		t.Errorf("title = %v", tmpl["title"])
	}
	tags, _ := tmpl["tags"].([]any)
	if len(tags) != 1 || tags[0] != "store/new" {
		t.Errorf("tags = %v", tmpl["tags"])
	}
	fields, _ := tmpl["fields"].([]any)
	values := map[string]string{}
	for _, f := range fields {
		fm, _ := f.(map[string]any)
		id, _ := fm["id"].(string)
		values[id], _ = fm["value"].(string)
	}
	if values["notesPlain"] != "new text" || values["description"] != "keep me" {
		t.Errorf("fields = %v", values)
	}
}

func TestUpdateNoteSetsDescriptionWhenProvided(t *testing.T) {
	r := &recorder{out: map[string]string{"item get": `{"id":"n1","title":"t","category":"SECURE_NOTE"}`}}
	a, err := New(r, map[string]string{"vault_id": "V1"})
	if err != nil {
		t.Fatal(err)
	}
	description := "Updated description"
	if err := a.UpdateNote(context.Background(), "n1", provider.Note{
		Title: "t", Description: &description, Text: "text",
	}); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 3 {
		t.Fatalf("got %d op calls; want get, edit, and description edit", len(r.calls))
	}
	want := []string{"item", "edit", "n1", "Description[text]=Updated description", "--vault", "V1"}
	if !slices.Equal(r.calls[2].args, want) {
		t.Errorf("description args = %q; want %q", r.calls[2].args, want)
	}
	// A note whose notes field is missing gains one.
	var tmpl map[string]any
	if err := json.Unmarshal([]byte(r.calls[1].stdin), &tmpl); err != nil {
		t.Fatal(err)
	}
	fields, _ := tmpl["fields"].([]any)
	if len(fields) != 1 {
		t.Fatalf("fields = %v", tmpl["fields"])
	}
	fm, _ := fields[0].(map[string]any)
	if fm["purpose"] != "NOTES" || fm["value"] != "text" {
		t.Errorf("appended notes field = %v", fm)
	}
}

func TestCleanMessage(t *testing.T) {
	got := cleanMessage("[ERROR] 2026/01/02 03:04:05 account is not signed in\n")
	if got != "account is not signed in" {
		t.Errorf("cleanMessage = %q", got)
	}
}

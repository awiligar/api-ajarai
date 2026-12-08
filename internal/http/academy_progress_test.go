package http

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestValidateAcademyArticleAllowsExtensibleAndEmptyBlocks(t *testing.T) {
	tests := []struct {
		name   string
		blocks []map[string]any
	}{
		{
			name: "unknown block with custom properties",
			blocks: []map[string]any{
				{"type": "future_block", "custom": map[string]any{"enabled": true}},
			},
		},
		{name: "empty block array"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			blocks := test.blocks
			if blocks == nil {
				blocks = []map[string]any{}
			}
			encodedBlocks, err := json.Marshal(blocks)
			if err != nil {
				t.Fatalf("encode blocks: %v", err)
			}
			recorder := httptest.NewRecorder()
			params, ok := validateArticleRequest(recorder, "academy", articleRequest{
				Type:  "academy_article",
				Slug:  "lesson-one",
				Title: map[string]string{"id-ID": "Pelajaran", "en-US": "Lesson"},
				Summary: map[string]string{
					"id-ID": "Ringkasan",
					"en-US": "Summary",
				},
				Blocks: encodedBlocks,
			})
			if !ok {
				t.Fatalf("validateArticleRequest rejected request: %s", recorder.Body.String())
			}
			if params.SchemaVersion != "1.0" {
				t.Errorf("schema version = %q, want 1.0", params.SchemaVersion)
			}
			if !params.ShowProgress || !params.AllowInteraction {
				t.Errorf("expected progress and interaction defaults to be true")
			}
			if string(params.Blocks) == "null" {
				t.Fatal("blocks must be stored as an array, not null")
			}
			var stored []map[string]any
			if err := json.Unmarshal(params.Blocks, &stored); err != nil {
				t.Fatalf("decode blocks: %v", err)
			}
			if len(stored) != len(blocks) {
				t.Errorf("stored block count = %d, want %d", len(stored), len(blocks))
			}
			if len(stored) > 0 && stored[0]["type"] != "future_block" {
				t.Errorf("stored unknown block type = %v, want future_block", stored[0]["type"])
			}
		})
	}
}

func TestValidateAcademyArticlePreservesFlatMetadata(t *testing.T) {
	showProgress := false
	allowInteraction := false
	recorder := httptest.NewRecorder()
	params, ok := validateArticleRequest(recorder, "academy", articleRequest{
		Type:             "academy_article",
		SchemaVersion:    "1.1",
		Slug:             "lesson-one",
		Title:            map[string]string{"id-ID": "Pelajaran", "en-US": "Lesson"},
		Summary:          map[string]string{"id-ID": "Ringkasan", "en-US": "Summary"},
		Description:      map[string]string{"id-ID": "Deskripsi", "en-US": "Description"},
		Blocks:           json.RawMessage(`[]`),
		EstimatedMinutes: 12,
		Tags:             []string{"ai", "learning"},
		Difficulty:       "beginner",
		ShowProgress:     &showProgress,
		AllowInteraction: &allowInteraction,
		Theme:            "dark",
		Access:           "plus",
	})
	if !ok {
		t.Fatalf("validateArticleRequest rejected request: %s", recorder.Body.String())
	}

	if params.SchemaVersion != "1.1" ||
		params.EstimatedMinutes != 12 ||
		params.Difficulty != "beginner" ||
		params.ShowProgress ||
		params.AllowInteraction ||
		params.Theme != "dark" ||
		params.Access != "plus" {
		t.Fatalf("flat metadata was not preserved: %+v", params)
	}
	if got, want := string(params.Description), `{"en-US":"Description","id-ID":"Deskripsi"}`; got != want {
		t.Errorf("description JSON = %s, want %s", got, want)
	}
	if len(params.Tags) != 2 || params.Tags[0] != "ai" || params.Tags[1] != "learning" {
		t.Errorf("tags = %v, want [ai learning]", params.Tags)
	}
}

func TestValidateAcademyProgressStateRequiresObject(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{name: "extensible object", raw: `{"future_answer":{"value":1}}`, want: true},
		{name: "empty object", raw: `{}`, want: true},
		{name: "array", raw: `[]`},
		{name: "null", raw: `null`},
		{name: "invalid json", raw: `{`},
		{name: "missing", raw: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, ok := validateAcademyProgressState(json.RawMessage(test.raw))
			if ok != test.want {
				t.Errorf("valid state = %t, want %t", ok, test.want)
			}
		})
	}
}

package service

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
	"time"
)

//go:generate node ../../console/scripts/demo-gallery.mjs
//go:embed demo_gallery.json
var galleryJSON []byte

func (s *DemoService) galleryExamples(workspace string) ([]*domain.Template, error) {
	var samples []struct {
		ID, Language, Category, Title string
		Tree                          json.RawMessage
		Data                          domain.MapOfAny
	}
	if err := json.Unmarshal(galleryJSON, &samples); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var result []*domain.Template
	byID := map[string]*domain.Template{}
	for _, sample := range samples {
		tree, err := notifuse_mjml.UnmarshalEmailBlock(sample.Tree)
		if err != nil {
			return nil, err
		}
		data := sample.Data
		data["contact"] = domain.MapOfAny{"first_name": "Sam", "email": "sam@example.org"}
		data["notification_center_url"] = "https://example.org/preferences"
		data["unsubscribe_url"] = "https://example.org/unsubscribe"
		email := &domain.EmailTemplate{Subject: sample.Title, VisualEditorTree: tree, CompiledPreview: s.compileTemplateToHTML(workspace, sample.ID, tree, data)}
		if sample.Language == "en" {
			t := &domain.Template{ID: sample.ID, Name: sample.Title, Category: sample.Category, Version: 1, Channel: "email", CreatedAt: now, UpdatedAt: now, TestData: data, Email: email, Translations: map[string]domain.TemplateTranslation{}}
			result = append(result, t)
			byID[t.ID] = t
		} else if t := byID[sample.ID]; t != nil {
			t.Translations[sample.Language] = domain.TemplateTranslation{Email: email}
		} else {
			return nil, fmt.Errorf("missing base gallery model %s", sample.ID)
		}
	}
	return result, nil
}

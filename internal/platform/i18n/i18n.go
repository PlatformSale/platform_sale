package i18n

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"go.yaml.in/yaml/v3"
	"golang.org/x/text/language"
)

const (
	DefaultLanguage = "en"
	fallbackText    = "Something went wrong"
)

//go:embed locales
var localeFiles embed.FS

var defaultTag = language.English

type Bundle struct {
	bundle *goi18n.Bundle
}

type Localizer struct {
	localizer *goi18n.Localizer
	lang      language.Tag
}

func New() (*Bundle, error) {
	return NewFromFS(localeFiles, "locales")
}

func NewFromFS(fsys fs.FS, dir string) (*Bundle, error) {
	if fsys == nil {
		return nil, errors.New("locale filesystem is required")
	}

	bundle := goi18n.NewBundle(defaultTag)
	bundle.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)
	bundle.RegisterUnmarshalFunc("yml", yaml.Unmarshal)

	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read locale directory: %w", err)
	}

	messageFiles := make(map[language.Tag]map[string]string)
	hasDefault := false
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		switch path.Ext(entry.Name()) {
		case ".yaml", ".yml":
		default:
			continue
		}

		file := path.Join(dir, entry.Name())
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, fmt.Errorf("read locale file %s: %w", file, err)
		}

		messageFile, err := bundle.ParseMessageFileBytes(data, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("parse locale file %s: %w", file, err)
		}

		if messageFiles[messageFile.Tag] == nil {
			messageFiles[messageFile.Tag] = make(map[string]string, len(messageFile.Messages))
		}
		for _, message := range messageFile.Messages {
			if previousFile, ok := messageFiles[messageFile.Tag][message.ID]; ok {
				return nil, fmt.Errorf("duplicate message id %q in %s and %s", message.ID, previousFile, file)
			}
			messageFiles[messageFile.Tag][message.ID] = file
		}

		if messageFile.Tag == defaultTag {
			hasDefault = true
		}
	}

	if !hasDefault {
		return nil, fmt.Errorf("no locale files found for default language %s", DefaultLanguage)
	}

	return &Bundle{bundle: bundle}, nil
}

func (b *Bundle) DefaultLocalizer() *Localizer {
	return &Localizer{
		localizer: goi18n.NewLocalizer(b.bundle, defaultTag.String()),
		lang:      defaultTag,
	}
}

func (l *Localizer) Language() string {
	return l.lang.String()
}

func (l *Localizer) T(messageID string, templateData ...any) string {
	var data any
	if len(templateData) > 0 {
		data = templateData[0]
	}

	text, err := l.localizer.Localize(&goi18n.LocalizeConfig{
		MessageID:    messageID,
		TemplateData: data,
	})
	if err != nil {
		slog.Warn("localize message",
			"message_id", messageID,
			"language", l.lang.String(),
			"error", err,
		)
	}
	if text == "" {
		return fallbackText
	}

	return text
}

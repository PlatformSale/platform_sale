package i18n_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PlatformSale/platform_sale/internal/platform/i18n"
)

func TestNewFromFSLoadsNamespacedYAMLFiles(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"locales/common.en.yaml": &fstest.MapFile{Data: []byte(`
greeting: Hello
english_only: English only
`)},
		"locales/join.en.yaml": &fstest.MapFile{Data: []byte(`
join:
  welcome:
    title: Welcome
`)},
		"locales/join.ru.yaml": &fstest.MapFile{Data: []byte(`
join:
  welcome:
    title: Добро пожаловать
`)},
	}

	bundle, err := i18n.NewFromFS(fsys, "locales")
	require.NoError(t, err)

	localizer := bundle.DefaultLocalizer()
	assert.Equal(t, "en", localizer.Language())
	assert.Equal(t, "Hello", localizer.T("greeting"))
	assert.Equal(t, "English only", localizer.T("english_only"))
	assert.Equal(t, "Welcome", localizer.T("join.welcome.title"))
}

func TestLocalizerMissingMessageUsesFallback(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"locales/common.en.yaml": &fstest.MapFile{Data: []byte("greeting: Hello\n")},
	}

	bundle, err := i18n.NewFromFS(fsys, "locales")
	require.NoError(t, err)

	localizer := bundle.DefaultLocalizer()
	assert.Equal(t, "Something went wrong", localizer.T("unknown_key"))
}

func TestNewFromFSRejectsDuplicateMessageIDs(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"locales/common.en.yaml": &fstest.MapFile{Data: []byte(`
join:
  welcome:
    title: First title
`)},
		"locales/join.en.yaml": &fstest.MapFile{Data: []byte(`
join:
  welcome:
    title: Second title
`)},
	}

	_, err := i18n.NewFromFS(fsys, "locales")
	require.ErrorContains(t, err, `duplicate message id "join.welcome.title"`)
}

func TestNewFromFSRequiresDefaultLocale(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"locales/join.ru.yaml": &fstest.MapFile{Data: []byte(`
join:
  welcome:
    title: Добро пожаловать
`)},
	}

	_, err := i18n.NewFromFS(fsys, "locales")
	require.ErrorContains(t, err, "no locale files found for default language en")
}

func TestNewFromFSRejectsInvalidYAML(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"locales/common.en.yaml": &fstest.MapFile{Data: []byte("join:\n  title: [unterminated\n")},
	}

	_, err := i18n.NewFromFS(fsys, "locales")
	require.Error(t, err)
}

func TestNewLoadsEmbeddedEnglishMessages(t *testing.T) {
	t.Parallel()

	bundle, err := i18n.New()
	require.NoError(t, err)

	localizer := bundle.DefaultLocalizer()
	assert.Equal(t, "en", localizer.Language())
	assert.Equal(t, "Register your company", localizer.T("join.welcome.title"))
	assert.Equal(t, "Main business", localizer.T("business_line.default.main"))
	assert.Equal(t, "Something went wrong", localizer.T("error.something_went_wrong"))
}

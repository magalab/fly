package i18n

import "testing"

func TestAllKeysHaveChineseAndEnglishTranslations(t *testing.T) {
	zh := messages[LangZH]
	en := messages[LangEN]

	for k, v := range zh {
		if v == "" {
			t.Errorf("empty zh value for key %q", k)
		}
		if ev, ok := en[k]; !ok || ev == "" {
			t.Errorf("missing or empty en translation for key %q", k)
		}
	}
	for k := range en {
		if _, ok := zh[k]; !ok {
			t.Errorf("orphan en key %q not present in zh", k)
		}
	}
}

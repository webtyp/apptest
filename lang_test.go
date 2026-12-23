package apptest

import (
	"os"
	"path/filepath"
	"testing"

	"webtyp.com/lang"
)

func TestLoadSiteTranslations(t *testing.T) {
	dir := t.TempDir()
	dict := `{"default":"es","languages":["es"],"keys":{"Log out":["Cerrar sesión"]}}`
	if err := os.WriteFile(filepath.Join(dir, "lang.12345678.json"), []byte(dict), 0o600); err != nil {
		t.Fatal(err)
	}
	loadSiteTranslations(t, dir)
	if got := lang.Translate("Log out").String(); got != "Cerrar sesión" {
		t.Fatalf("lang.Translate(Log out) = %q, want %q", got, "Cerrar sesión")
	}
}

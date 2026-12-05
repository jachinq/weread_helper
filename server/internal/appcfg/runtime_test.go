package appcfg

import (
	"path/filepath"
	"testing"

	"github.com/jachin/weread-helper/internal/config"
	"github.com/jachin/weread-helper/internal/store"
)

func TestLoadRuntimeBumpsLegacySkillVersionOnce(t *testing.T) {
	st := openSettingsDB(t)
	if err := st.SetSetting("skill_version", legacySkillVersion); err != nil {
		t.Fatal(err)
	}

	rt, err := LoadRuntime(st, nil, config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if rt.SkillVersion != DefaultSkillVersion {
		t.Fatalf("runtime %s", rt.SkillVersion)
	}
	stored, err := st.GetSetting("skill_version")
	if err != nil || stored != DefaultSkillVersion {
		t.Fatalf("stored %q err %v", stored, err)
	}

	if err := st.SetSetting("skill_version", legacySkillVersion); err != nil {
		t.Fatal(err)
	}
	rt, err = LoadRuntime(st, nil, config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if rt.SkillVersion != legacySkillVersion {
		t.Fatalf("pinned version was overwritten: %s", rt.SkillVersion)
	}
}

func TestLoadRuntimeKeepsNewerSkillVersion(t *testing.T) {
	st := openSettingsDB(t)
	if err := st.SetSetting("skill_version", "1.0.5"); err != nil {
		t.Fatal(err)
	}
	rt, err := LoadRuntime(st, nil, config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if rt.SkillVersion != "1.0.5" {
		t.Fatalf("runtime %s", rt.SkillVersion)
	}
}

func openSettingsDB(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "weread.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

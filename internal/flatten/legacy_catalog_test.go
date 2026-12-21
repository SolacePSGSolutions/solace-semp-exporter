package flatten

import (
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// TestCompileLegacyWholeCatalog compiles every legacy target of the catalog on every platform it applies to, alone
// and every form's targets together, as a show= line runs them.
func TestCompileLegacyWholeCatalog(t *testing.T) {
	t.Parallel()

	cat := loadCatalog(t)
	targets, plans := 0, 0
	for _, cmd := range cat.Commands {
		byForm := map[string][]*catalog.LegacyTarget{}
		for _, tg := range cmd.Legacy {
			targets++
			byForm[tg.Form] = append(byForm[tg.Form], tg)
			for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
				if !tg.Platform.Includes(p) || cmd.Reply(p) == nil {
					continue
				}
				if _, err := Compile(cmd, p, WithLegacy([]*catalog.LegacyTarget{tg})); err != nil {
					t.Errorf("%s on %s: %v", tg.Name, p, err)
				}
				plans++
			}
		}
		for form, ts := range byForm {
			for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
				var sel []*catalog.LegacyTarget
				for _, tg := range ts {
					if tg.Platform.Includes(p) {
						sel = append(sel, tg)
					}
				}
				if len(sel) == 0 || cmd.Reply(p) == nil {
					continue
				}
				if _, err := Compile(cmd, p, WithLegacy(sel)); err != nil {
					t.Errorf("form %s on %s: %v", form, p, err)
				}
			}
		}
	}
	if targets != 49 || plans < 49 {
		t.Errorf("%d targets, %d plans; want 49 targets", targets, plans)
	}
}

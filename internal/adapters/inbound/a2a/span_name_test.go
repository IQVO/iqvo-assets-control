package a2a

import "testing"

func TestAClientChosenSkillIDNeverReachesTheSpan(t *testing.T) {
	if got := spanSkill(skillSearchCatalog); got != skillSearchCatalog {
		t.Errorf("known skill = %q", got)
	}
	if got := spanSkill("evil\nskill-123"); got != "unknown" {
		t.Errorf("unknown skill = %q", got)
	}
}

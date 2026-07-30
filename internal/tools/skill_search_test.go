package tools

import (
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/skills"
)

func TestRecommendSkillRequiresClearLead(t *testing.T) {
	results := []skills.SkillSearchResult{
		{Name: "top", Score: 2.7},
		{Name: "next", Score: 1.5},
	}
	got := recommendSkill(results)
	if got == nil || got.Name != "top" {
		t.Fatalf("recommendSkill() = %#v, want top result", got)
	}
}

func TestRecommendSkillSkipsWeakOrAmbiguousResults(t *testing.T) {
	cases := [][]skills.SkillSearchResult{
		{{Name: "weak", Score: 0.9}},
		{{Name: "top", Score: 2.0}, {Name: "close", Score: 1.8}},
	}
	for _, tc := range cases {
		if got := recommendSkill(tc); got != nil {
			t.Fatalf("recommendSkill(%v) = %#v, want nil", tc, got)
		}
	}
}

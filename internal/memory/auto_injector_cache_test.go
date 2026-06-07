package memory

import "testing"

func TestBuildAutoInjectCacheKey_DistinguishesQueries(t *testing.T) {
	params := InjectParams{AgentID: "a1", UserID: "u1"}
	k1 := buildAutoInjectCacheKey(params, "query one", 5, 200, 0.3)
	k2 := buildAutoInjectCacheKey(params, "query two", 5, 200, 0.3)
	if k1 == k2 {
		t.Fatal("different queries should produce different cache keys")
	}
}

func TestBuildAutoInjectCacheKey_DistinguishesBudgets(t *testing.T) {
	params := InjectParams{AgentID: "a1", UserID: "u1"}
	k1 := buildAutoInjectCacheKey(params, "query", 5, 200, 0.3)
	k2 := buildAutoInjectCacheKey(params, "query", 5, 120, 0.3)
	if k1 == k2 {
		t.Fatal("different token budgets should produce different cache keys")
	}
}

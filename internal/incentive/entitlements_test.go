package incentive

import (
	"strings"
	"testing"
)

func mustPut(t *testing.T, r *Register, e Entitlement) Entitlement {
	t.Helper()
	out, err := r.PutEntitlement(e)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Mislead 5: the wrong regime on a boundary day, or a gap or overlap unseen.
func TestRegimeBoundariesAreInclusive(t *testing.T) {
	r := New()
	mustPut(t, r, Entitlement{Project: "Garment line 1", Agency: "PEZA", Kind: ITH, From: "2022-01-01", To: "2025-12-31"})
	mustPut(t, r, Entitlement{Project: "Garment line 1", Agency: "PEZA", Kind: SCIT, From: "2026-01-01", To: "2035-12-31"})
	p := r.Projects(Day(2025, 12, 31))[0]
	if p.Current == nil || p.Current.Kind != ITH || p.DaysLeft != 0 || p.State != "ending-soon" {
		t.Fatalf("%+v", p)
	}
	if !strings.Contains(p.Summary, "Then SCIT from 2026-01-01") || len(p.Problems) != 0 {
		t.Fatalf("%+v", p)
	}
	p = r.Projects(Day(2026, 1, 1))[0]
	if p.Current.Kind != SCIT || p.State != "in-period" {
		t.Fatalf("%+v", p)
	}
	if p = r.Projects(Day(2036, 1, 1))[0]; p.State != "ended" || p.Current != nil {
		t.Fatalf("%+v", p)
	}
	if p = r.Projects(Day(2021, 6, 1))[0]; p.State != "not-started" {
		t.Fatalf("%+v", p)
	}
}

func TestOverlapGapAndSpellingVariantsAreFlagged(t *testing.T) {
	r := New()
	mustPut(t, r, Entitlement{Project: "Project A", Agency: "BOI", Kind: ITH, From: "2022-01-01", To: "2025-12-31"})
	mustPut(t, r, Entitlement{Project: "project-a", Agency: "BOI", Kind: EDR, From: "2025-06-01", To: "2030-12-31"})
	mustPut(t, r, Entitlement{Project: "PROJECT  A", Agency: "BOI", Kind: SCIT, From: "2032-01-01", To: "2035-12-31"})
	ps := r.Projects(Day(2031, 6, 1))
	if len(ps) != 1 {
		t.Fatalf("variants became %d projects", len(ps))
	}
	all := strings.Join(ps[0].Problems, " | ")
	for _, want := range []string{"overlaps", "Nothing is recorded from 2031-01-01 to 2031-12-31", "typed more than one way"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %s", want, all)
		}
	}
	if ps[0].State != "between" {
		t.Fatalf("%+v", ps[0])
	}
}

func TestEntitlementValidation(t *testing.T) {
	r := New()
	bad := []Entitlement{
		{Project: "", Agency: "PEZA", Kind: ITH, From: "2022-01-01", To: "2025-12-31"},
		{Project: "X", Agency: "DTI", Kind: ITH, From: "2022-01-01", To: "2025-12-31"},
		{Project: "X", Agency: "PEZA", Kind: "GIT", From: "2022-01-01", To: "2025-12-31"},
		{Project: "X", Agency: "PEZA", Kind: ITH, From: "2025-12-31", To: "2022-01-01"},
		{Project: "X", Agency: "PEZA", Kind: ITH, From: "2022-02-30", To: "2025-12-31"},
		{Project: "X", Agency: "PEZA", Kind: Other, From: "2022-01-01", To: "2025-12-31"},
	}
	for _, e := range bad {
		if _, err := r.PutEntitlement(e); err == nil {
			t.Errorf("accepted %+v", e)
		}
	}
	e := mustPut(t, r, Entitlement{Project: "X", Agency: "PEZA", Kind: ITH, From: "2022-01-01", To: "2025-12-31"})
	e.To = "2026-12-31"
	mustPut(t, r, e)
	if len(r.Entitlements) != 1 || r.Entitlements[0].To != "2026-12-31" {
		t.Fatal("edit did not replace")
	}
	if err := r.DeleteEntitlement(e.ID); err != nil || len(r.Entitlements) != 0 {
		t.Fatal(err)
	}
}

func TestEDRProjectIsRemindedOfTheSummaryReport(t *testing.T) {
	r := New()
	mustPut(t, r, Entitlement{Project: "Y", Agency: "BOI", Kind: EDR, From: "2026-01-01", To: "2035-12-31"})
	if p := r.Projects(Day(2026, 12, 1))[0]; !strings.Contains(p.Summary, "RMC 105-2026") {
		t.Fatal(p.Summary)
	}
}

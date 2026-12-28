package incentive

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var feb2026 = Day(2026, time.February, 1)

func fillYear(t *testing.T, r *Register, year int, export, domestic Centavos) {
	t.Helper()
	for m := 1; m <= 12; m++ {
		if _, err := r.AddSales(fmt.Sprintf("%d-%02d", year, m), export, domestic, "", false, feb2026, "t"); err != nil {
			t.Fatal(err)
		}
	}
}

// Mislead 1: a share just under the threshold rounded up to it.
func TestShareExactlyAtThresholdMeets(t *testing.T) {
	r := New()
	fillYear(t, r, 2025, 7_000_000, 3_000_000) // PHP 70,000 export, 30,000 domestic each month
	s := r.ShareOf(2025, feb2026)
	if s.Status != ShareMet || s.ShareFloor != 7000 || !s.Final {
		t.Fatalf("%+v", s)
	}
	if s.DomesticHeadroom != 0 || s.ExportShortfall != 0 {
		t.Fatalf("headroom %d shortfall %d", s.DomesticHeadroom, s.ExportShortfall)
	}
}

func TestShareJustBelowThresholdIsBelowAndShownFloored(t *testing.T) {
	r := New()
	r.AddSales("2025-01", 6_999_600, 3_000_400, "", false, feb2026, "t") // 69.996%
	for m := 2; m <= 12; m++ {
		r.AddSales(fmt.Sprintf("2025-%02d", m), 0, 0, "", false, feb2026, "t")
	}
	s := r.ShareOf(2025, feb2026)
	if s.Status != ShareBelow || s.ShareFloor != 6999 || s.AtOrAbove {
		t.Fatalf("%+v", s)
	}
	if !strings.Contains(s.Verdict, "69.99%") || strings.Contains(s.Verdict, "70.00% export") {
		t.Fatal(s.Verdict)
	}
	// by hand: ceil(7000 x 3,000,400 / 3000) = 7,000,934; minus 6,999,600 = 1,334 centavos
	if s.ExportShortfall != 1334 {
		t.Fatalf("shortfall %d", s.ExportShortfall)
	}
}

func TestHeadroomAndShortfallByHand(t *testing.T) {
	r := New()
	// PHP 7,000,000 export and 2,000,000 domestic in January only: domestic may
	// reach 7,000,000 x 30/70 = 3,000,000, so PHP 1,000,000 headroom.
	r.AddSales("2026-01", 700_000_000, 200_000_000, "", false, feb2026, "t")
	s := r.ShareOf(2026, feb2026)
	if s.DomesticHeadroom != 100_000_000 || s.ExportShortfall != 0 {
		t.Fatalf("%+v", s)
	}
	// PHP 6,000,000 export and 4,000,000 domestic: export must reach
	// ceil(4,000,000 x 70/30) = 9,333,333.34, so 3,333,333.34 more.
	r2 := New()
	r2.AddSales("2026-01", 600_000_000, 400_000_000, "", false, feb2026, "t")
	s2 := r2.ShareOf(2026, feb2026)
	if s2.ExportShortfall != 333_333_334 || s2.DomesticHeadroom != 0 {
		t.Fatalf("%+v", s2)
	}
}

// Mislead 2: an incomplete or unfinished year presented as the year's result.
func TestPartialYearIsNeverFinal(t *testing.T) {
	r := New()
	for m := 1; m <= 11; m++ {
		r.AddSales(fmt.Sprintf("2025-%02d", m), 9_000_000, 1_000_000, "", false, feb2026, "t")
	}
	s := r.ShareOf(2025, feb2026)
	if s.Final || s.Status != ShareYTDAbove || len(s.Missing) != 1 || s.Missing[0] != "2025-12" {
		t.Fatalf("%+v", s)
	}
	if b := r.BenefitsOn(Day(2026, 3, 1), feb2026); b.Status != BenefitUnknown {
		t.Fatalf("benefits from a partial year: %+v", b)
	}
	// twelve months on file while the year is still running (an older file
	// could hold a December typed in December): not final either
	dec := Day(2026, time.December, 20)
	r2 := New()
	for m := 1; m <= 11; m++ {
		if _, err := r2.AddSales(fmt.Sprintf("2026-%02d", m), 1, 0, "", false, dec, "t"); err != nil {
			t.Fatal(err)
		}
	}
	r2.Sales = append(r2.Sales, SalesEntry{Seq: 99, Month: "2026-12", Export: 1})
	if s := r2.ShareOf(2026, dec); s.Final || s.Status != ShareYTDAbove {
		t.Fatalf("%+v", s)
	}
}

func TestNoFiguresIsNotZeroOrFull(t *testing.T) {
	r := New()
	s := r.ShareOf(2025, feb2026)
	if s.Status != ShareNoFigures || s.AtOrAbove || s.Final {
		t.Fatalf("%+v", s)
	}
	if b := r.BenefitsOn(Day(2026, 3, 1), feb2026); b.Status != BenefitUnknown || b.Certificate != nil {
		t.Fatalf("%+v", b)
	}
}

func TestYearBeforeRuleIsNotJudged(t *testing.T) {
	r := New()
	fillYear(t, r, 2023, 1, 9)
	if s := r.ShareOf(2023, feb2026); s.Status != ShareBeforeRule || s.Final {
		t.Fatalf("%+v", s)
	}
}

// Mislead 3: the consequence applied to the wrong year.
func TestShortfallAffectsTheFollowingYearOnly(t *testing.T) {
	r := New()
	fillYear(t, r, 2025, 6_000_000, 4_000_000) // 60%
	fillYear(t, r, 2024, 9_000_000, 1_000_000) // 90%
	if b := r.BenefitsOn(Day(2026, 6, 30), feb2026); b.Status != BenefitLost || b.Year != 2026 || b.Basis.Year != 2025 {
		t.Fatalf("%+v", b)
	}
	if b := r.BenefitsOn(Day(2025, 6, 30), feb2026); b.Status != BenefitKept {
		t.Fatalf("2025 judged from 2024 (90%%): %+v", b)
	}
	if s := r.ShareOf(2025, feb2026); s.AffectsYear != 2026 || !strings.Contains(s.Verdict, "in 2026") {
		t.Fatalf("%+v", s)
	}
}

func TestCertificateCoversDateInclusive(t *testing.T) {
	r := New()
	if _, err := r.PutCertificate(Certificate{Number: "EMB-1", ValidFrom: "2026-01-01", ValidTo: "2026-12-31"}); err != nil {
		t.Fatal(err)
	}
	if r.BenefitsOn(Day(2026, 12, 31), feb2026).Certificate == nil {
		t.Fatal("last day not covered")
	}
	if r.BenefitsOn(Day(2027, 1, 1), feb2026).Certificate != nil {
		t.Fatal("day after covered")
	}
	if _, err := r.PutCertificate(Certificate{Number: "emb 1", ValidFrom: "2027-01-01", ValidTo: "2027-12-31"}); err == nil {
		t.Fatal("look-alike certificate number accepted")
	}
}

// Mislead 7: a late correction giving different totals from one in order.
func TestCorrectionReplayOrderDoesNotMatter(t *testing.T) {
	r := New()
	r.AddSales("2025-03", 100, 0, "", false, feb2026, "t")
	if _, err := r.AddSales("2025-03", 50, 50, "", false, feb2026, "t"); err == nil {
		t.Fatal("correction without a reason accepted")
	}
	if _, err := r.AddSales("2025-03", 50, 50, "typo", false, feb2026, "t"); err != nil {
		t.Fatal(err)
	}
	inOrder := r.ShareOf(2025, feb2026)
	r.Sales[0], r.Sales[1] = r.Sales[1], r.Sales[0] // the file lists the correction first
	if again := r.ShareOf(2025, feb2026); again.Export != inOrder.Export || again.Export != 50 {
		t.Fatalf("%d vs %d", again.Export, inOrder.Export)
	}
	if r.Sales[0].Supersedes != r.Sales[1].Seq {
		t.Fatal("correction does not reference the entry it replaces")
	}
	if _, err := r.AddSales("2025-03", 0, 0, "entered in error", true, feb2026, "t"); err != nil {
		t.Fatal(err)
	}
	if s := r.ShareOf(2025, feb2026); s.Months != 0 || len(r.Sales) != 3 {
		t.Fatalf("withdrawal: %+v, %d entries", s, len(r.Sales))
	}
}

func TestFutureMonthRefused(t *testing.T) {
	r := New()
	if _, err := r.AddSales("2026-03", 1, 1, "", false, feb2026, "t"); err == nil {
		t.Fatal("a month that has not started was accepted")
	}
	if _, err := r.AddSales("2026-13", 1, 1, "", false, feb2026, "t"); err == nil {
		t.Fatal("month 13 accepted")
	}
}

// Review: December typed on 29 December counted as the whole month once the
// year closed, and the year then read as final on a part-month figure.
func TestMonthNotYetOverIsRefused(t *testing.T) {
	r := New()
	dec29 := Day(2026, time.December, 29)
	if _, err := r.AddSales("2026-12", 1, 0, "", false, dec29, "t"); err == nil || !strings.Contains(err.Error(), "not over yet") {
		t.Fatalf("the running month was accepted: %v", err)
	}
	if _, err := r.AddSales("2026-11", 1, 0, "", false, dec29, "t"); err != nil {
		t.Fatalf("a month that has ended was refused: %v", err)
	}
	if _, err := r.AddSales("2026-12", 1, 0, "", false, Day(2027, time.January, 1), "t"); err != nil {
		t.Fatalf("December refused on 1 January: %v", err)
	}
}

// Review: a data file with this tool's tag but damaged contents opened, then
// every page crashed (threshold 0 divides by zero, a short month string cut
// out of range) or read clean (a negative sale, an unreadable filing date
// judged as filed on time).
func TestDamagedContentsAreRefused(t *testing.T) {
	cases := map[string]func(r *Register){
		"threshold 0":     func(r *Register) { r.Params[KeyExportShare] = ParamValue{Value: 0} },
		"threshold 100%":  func(r *Register) { r.Params[KeyExportShare] = ParamValue{Value: 10000} },
		"month cut short": func(r *Register) { r.Sales = append(r.Sales, SalesEntry{Seq: 1, Month: "x"}) },
		"negative sale":   func(r *Register) { r.Sales = append(r.Sales, SalesEntry{Seq: 1, Month: "2025-05", Export: -1}) },
		"period bad date": func(r *Register) {
			r.Entitlements = append(r.Entitlements, Entitlement{ID: "e1", From: "2026-02-30", To: "2027-01-01"})
		},
		"certificate bad": func(r *Register) {
			r.Certificates = append(r.Certificates, Certificate{Number: "c", ValidFrom: "", ValidTo: ""})
		},
		"report bad freq":    func(r *Register) { r.Reports = append(r.Reports, Report{Name: "q", Frequency: "weekly"}) },
		"filing no date":     func(r *Register) { r.Filings = append(r.Filings, Filing{Seq: 1, DueOn: "2026-04-30", FiledOn: "soon"}) },
		"filing no due date": func(r *Register) { r.Filings = append(r.Filings, Filing{Seq: 1, DueOn: "", FiledOn: "2026-04-30"}) },
	}
	for name, damage := range cases {
		r := New()
		damage(r)
		if err := r.Check(); err == nil {
			t.Errorf("%s: damaged file accepted", name)
		}
	}
	ok := New()
	fillYear(t, ok, 2025, 1, 1)
	ok.Filings = append(ok.Filings, Filing{Seq: 50, DueOn: "2026-04-30", Withdrawn: true})
	if err := ok.Check(); err != nil {
		t.Fatalf("a sound file refused: %v", err)
	}
}

func TestLargestAmountsDoNotOverflow(t *testing.T) {
	r := New()
	fillYear(t, r, 2025, MaxAmount, MaxAmount)
	if s := r.ShareOf(2025, feb2026); s.ShareFloor != 5000 || s.Status != ShareBelow {
		t.Fatalf("%+v", s)
	}
}

func TestThresholdChangeIsLoggedAndUnconfirmed(t *testing.T) {
	r := New()
	if err := r.SetParam(KeyExportShare, 7000, true, "t"); err != nil {
		t.Fatal(err)
	}
	if len(r.ParamLog) != 0 {
		t.Fatal("confirming without a change was logged as a change")
	}
	if err := r.SetParam(KeyExportShare, 6000, false, "t"); err != nil {
		t.Fatal(err)
	}
	if len(r.ParamLog) != 1 || r.ParamLog[0].From != 7000 || r.Params[KeyExportShare].Confirmed {
		t.Fatalf("%+v", r.ParamLog)
	}
	if err := r.SetParam(KeyExportShare, 10000, false, "t"); err == nil {
		t.Fatal("100% accepted (it would divide by zero)")
	}
	if err := r.SetParam("nope", 1, false, "t"); err == nil {
		t.Fatal("unknown key accepted")
	}
}

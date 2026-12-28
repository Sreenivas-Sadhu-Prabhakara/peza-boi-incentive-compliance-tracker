package incentive

import (
	"strings"
	"testing"
	"time"
)

func quarterly(t *testing.T, r *Register) Report {
	t.Helper()
	rep, _, err := r.PutReport(Report{Name: "Quarterly report", Agency: "PEZA", IPA: true, Frequency: Quarterly,
		FirstPeriodStart: "2026-01-01", DueKind: DueDaysAfter, DueDays: 30, Basis: "our registration agreement",
		Items: []Item{{Text: "Sales figures"}, {Text: "Signed by officer"}}})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func find(occ []Occurrence, key string) *Occurrence {
	for i := range occ {
		if occ[i].PeriodKey == key {
			return &occ[i]
		}
	}
	return nil
}

// Mislead 4: a deadline computed wrongly.
func TestDueDatesByHand(t *testing.T) {
	r := New()
	quarterly(t, r)
	// Q1 2026 ends 31 March; 30 days later is 30 April.
	occ, _ := r.Occurrences(Day(2026, 4, 1))
	if o := find(occ, "2026-01-01"); o == nil || o.Due != "2026-04-30" || o.PeriodEnd != "2026-03-31" || o.Status != OccDueSoon || o.Days != 29 {
		t.Fatalf("%+v", o)
	}
	// Day 31 of the month after February is clamped: monthly, due day 31 of
	// the month after → February's period is due 31 March, January's 28 February.
	rep, _, err := r.PutReport(Report{Name: "Monthly", Agency: "BOI", Frequency: Monthly, FirstPeriodStart: "2026-01-01",
		DueKind: DueDayOfMonth, DueMonths: 1, DueDay: 31, Basis: "circular"})
	if err != nil {
		t.Fatal(err)
	}
	occ, _ = r.Occurrences(Day(2026, 3, 1))
	got := map[string]string{}
	for _, o := range occ {
		if o.ReportID == rep.ID {
			got[o.PeriodKey] = o.Due
		}
	}
	if got["2026-01-01"] != "2026-02-28" || got["2026-02-01"] != "2026-03-31" {
		t.Fatalf("%v", got)
	}
	// Annual, 15th of the 4th month after the year ends: 15 April.
	a, _, _ := r.PutReport(Report{Name: "Annual", Agency: "PEZA", Frequency: Annual, FirstPeriodStart: "2025-01-01",
		DueKind: DueDayOfMonth, DueMonths: 4, DueDay: 15, Basis: "x"})
	occ, _ = r.Occurrences(Day(2026, 4, 16))
	for _, o := range occ {
		if o.ReportID == a.ID && o.PeriodKey == "2025-01-01" && (o.Due != "2026-04-15" || o.Status != OccOverdue || o.Days != -1) {
			t.Fatalf("%+v", o)
		}
	}
}

func TestOverdueStaysUntilFiledAndLateIsCounted(t *testing.T) {
	r := New()
	rep := quarterly(t, r)
	asOf := Day(2026, 8, 15)
	occ, _ := r.Occurrences(asOf)
	if o := find(occ, "2026-01-01"); o.Status != OccOverdue {
		t.Fatalf("%+v", o)
	}
	if _, err := r.RecordFiling(rep.ID, "2026-01-01", "2026-05-05", "PEZA-123", "", false, asOf, "t"); err != nil {
		t.Fatal(err)
	}
	occ, _ = r.Occurrences(asOf)
	o := find(occ, "2026-01-01")
	if o.Status != OccLate || o.Days != 5 {
		t.Fatalf("%+v", o)
	}
	// Q2 due 30 July, not filed on 15 August: overdue. Two violations, in order.
	v := r.Violations(occ)
	if len(v) != 2 || v[0].Fine != 10_000_000 || v[1].Fine != 50_000_000 {
		t.Fatalf("%+v", v)
	}
	// a third missed IPA report → cancellation
	r.PutReport(Report{Name: "One-off", Agency: "PEZA", IPA: true, Frequency: Once, FixedDue: "2026-08-01", Basis: "letter"})
	occ, _ = r.Occurrences(asOf)
	v = r.Violations(occ)
	if len(v) != 3 || !strings.Contains(v[2].Consequence, "cancellation") {
		t.Fatalf("%+v", v)
	}
	// a BIR report missed is not an IPA violation
	r.PutReport(Report{Name: "BIR thing", Agency: "BIR", Frequency: Once, FixedDue: "2026-08-02", Basis: "RMC"})
	occ, _ = r.Occurrences(asOf)
	if len(r.Violations(occ)) != 3 {
		t.Fatal("BIR report counted under Sec. 308")
	}
}

func TestFilingValidationAndLookBack(t *testing.T) {
	r := New()
	rep := quarterly(t, r)
	today := Day(2026, 5, 1)
	for _, c := range []struct{ key, on string }{{"2026-01-01", "2026-05-02"}, {"2026-01-01", "2025-12-31"}, {"2026-02-01", "2026-04-01"}, {"2026-01-01", "bad"}} {
		if _, err := r.RecordFiling(rep.ID, c.key, c.on, "", "", false, today, "t"); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	r.RecordFiling(rep.ID, "2026-01-01", "2026-04-20", "", "", false, today, "t")
	if _, err := r.RecordFiling(rep.ID, "2026-01-01", "2026-04-21", "", "", false, today, "t"); err == nil {
		t.Fatal("correction without reason accepted")
	}
	// looking back to before it was filed, it is not filed
	occ, _ := r.Occurrences(Day(2026, 4, 10))
	if o := find(occ, "2026-01-01"); o.Filing != nil || o.Status != OccDueSoon {
		t.Fatalf("%+v", o)
	}
}

// Mislead 7 (filings): a correction recorded out of order.
func TestFilingCorrectionAndWithdrawalReplay(t *testing.T) {
	r := New()
	rep := quarterly(t, r)
	today := Day(2026, 6, 1)
	r.RecordFiling(rep.ID, "2026-01-01", "2026-05-10", "", "", false, today, "t")
	r.RecordFiling(rep.ID, "2026-01-01", "2026-04-28", "", "wrong date typed", false, today, "t")
	r.Filings[0], r.Filings[1] = r.Filings[1], r.Filings[0]
	occ, _ := r.Occurrences(today)
	o := find(occ, "2026-01-01")
	if o.Status != OccFiled || o.Filing.FiledOn != "2026-04-28" || len(o.History) != 2 || o.History[0].FiledOn != "2026-05-10" {
		t.Fatalf("%+v", o)
	}
	if _, err := r.RecordFiling(rep.ID, "2026-01-01", "", "", "", true, today, "t"); err == nil {
		t.Fatal("withdrawal without reason")
	}
	r.RecordFiling(rep.ID, "2026-01-01", "", "", "it was rejected", true, today, "t")
	occ, _ = r.Occurrences(today)
	if o := find(occ, "2026-01-01"); o.Status != OccOverdue {
		t.Fatalf("%+v", o)
	}
}

// Trap 15: changing a due rule afterwards must not quietly re-judge a filing.
func TestDueSnapshotSurvivesRuleChange(t *testing.T) {
	r := New()
	rep := quarterly(t, r)
	today := Day(2026, 6, 1)
	r.RecordFiling(rep.ID, "2026-01-01", "2026-05-05", "", "", false, today, "t") // 5 days late against 30 April
	rep.DueDays = 60
	_, notices, err := r.PutReport(rep)
	if err != nil || len(notices) != 1 || !strings.Contains(notices[0], "2026-04-30") {
		t.Fatalf("%v %v", notices, err)
	}
	occ, _ := r.Occurrences(today)
	if o := find(occ, "2026-01-01"); o.Status != OccLate || o.JudgedDue != "2026-04-30" || o.Due != "2026-05-30" {
		t.Fatalf("%+v", o)
	}
	rep.Frequency = Monthly
	if _, _, err := r.PutReport(rep); err == nil {
		t.Fatal("frequency change with filings accepted")
	}
	if err := r.DeleteReport(rep.ID); err == nil {
		t.Fatal("report with filings deleted (its missed periods would vanish)")
	}
}

func TestReportValidation(t *testing.T) {
	r := New()
	quarterly(t, r)
	bad := []Report{
		{Name: "quarterly-REPORT", Agency: "PEZA", Frequency: Monthly, FirstPeriodStart: "2026-01-01", DueKind: DueDaysAfter, Basis: "x"},
		{Name: "A", Agency: "PEZA", Frequency: Monthly, FirstPeriodStart: "2026-01-15", DueKind: DueDaysAfter, Basis: "x"},
		{Name: "B", Agency: "PEZA", Frequency: Monthly, FirstPeriodStart: "2026-01-01", DueKind: DueDaysAfter},
		{Name: "C", Agency: "PEZA", Frequency: "weekly", FirstPeriodStart: "2026-01-01", DueKind: DueDaysAfter, Basis: "x"},
		{Name: "D", Agency: "PEZA", Frequency: Monthly, FirstPeriodStart: "2026-01-01", DueKind: DueDayOfMonth, DueDay: 0, Basis: "x"},
		{Name: "E", Agency: "BIR", IPA: true, Frequency: Once, FixedDue: "2026-01-01", Basis: "x"},
		{Name: "F", Agency: "PEZA", Frequency: Monthly, FirstPeriodStart: "2026-01-01", DueKind: DueDaysAfter, Basis: "x", Items: []Item{{Text: "Sign"}, {Text: " sign "}}},
		{Name: "G", Agency: "PEZA", Frequency: Monthly, FirstPeriodStart: "1900-01-01", DueKind: DueDaysAfter, Basis: "x"},
	}
	for _, b := range bad {
		if _, _, err := r.PutReport(b); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
}

func TestOneTimeReportFarAheadIsListed(t *testing.T) {
	r := New()
	r.PutReport(Report{Name: "Expansion report", Agency: "BOI", Frequency: Once, FixedDue: "2027-06-30", Basis: "BOI letter"})
	occ, _ := r.Occurrences(Day(2026, 7, 1))
	if len(occ) != 1 || occ[0].Status != OccUpcoming {
		t.Fatalf("%+v", occ)
	}
}

func TestChecklistTicks(t *testing.T) {
	r := New()
	rep := quarterly(t, r)
	today := Day(2026, 4, 5)
	if err := r.SetTick(rep.ID, "2026-01-01", rep.Items[0].ID, true, today); err != nil {
		t.Fatal(err)
	}
	if err := r.SetTick(rep.ID, "2026-02-01", rep.Items[0].ID, true, today); err == nil {
		t.Fatal("tick on a non-period accepted")
	}
	if err := r.SetTick(rep.ID, "2026-01-01", "zzz", true, today); err == nil {
		t.Fatal("tick on unknown line accepted")
	}
	f, _ := r.RecordFiling(rep.ID, "2026-01-01", "2026-04-05", "", "", false, today, "t")
	if f.Ticked != 1 || f.Items != 2 {
		t.Fatalf("%+v", f)
	}
	occ, _ := r.Occurrences(today)
	if o := find(occ, "2026-01-01"); len(o.Ticked) != 1 || o.Items != 2 {
		t.Fatalf("%+v", o)
	}
	// removing a line from the checklist drops its tick from the count
	rep.Items = rep.Items[1:]
	r.PutReport(rep)
	occ, _ = r.Occurrences(today)
	if o := find(occ, "2026-01-01"); len(o.Ticked) != 0 || o.Items != 1 {
		t.Fatalf("%+v", o)
	}
}

// Mislead (falsely reassuring empty): no reports is not "nothing due".
func TestEmptyTrackerSaysSoAndIsDraft(t *testing.T) {
	r := New()
	s, err := r.Summarise(Day(2026, 5, 1), Day(2026, 5, 1))
	if err != nil {
		t.Fatal(err)
	}
	if !s.Draft || !strings.Contains(s.ReportNote, "not the same as having nothing to file") || s.ProjectNote == "" {
		t.Fatalf("%+v", s)
	}
	for _, d := range ParamDefs {
		if d.Statutory {
			r.SetParam(d.Key, d.Default, true, "t")
		}
	}
	quarterly(t, r)
	s, _ = r.Summarise(Day(2026, 2, 1), Day(2026, 2, 1))
	if s.Draft || !strings.Contains(s.ReportNote, "Reports you have not set up are not checked") {
		t.Fatalf("%+v", s)
	}
	_ = time.January
}

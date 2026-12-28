package incentive

import (
	"fmt"
	"sort"
	"time"
)

// The names, forms and due dates of PEZA and BOI periodic reports are not
// built in: they were not settled from a source, and they differ by
// registration. The operator sets up each report from their own registration
// terms or agency circular, and names where the deadline comes from.

// Frequency is how often a report falls due.
type Frequency string

const (
	Monthly    Frequency = "monthly"
	Quarterly  Frequency = "quarterly"
	Semiannual Frequency = "semiannual"
	Annual     Frequency = "annual"
	Once       Frequency = "once"
)

var frequencyMonths = map[Frequency]int{Monthly: 1, Quarterly: 3, Semiannual: 6, Annual: 12}

// Due rule kinds.
const (
	DueDaysAfter  = "days-after"   // N days after the period ends
	DueDayOfMonth = "day-of-month" // day D of the month M months after the period ends
)

// Item is one line of a report's checklist.
type Item struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Report is a periodic report the enterprise must file.
type Report struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Agency    string    `json:"agency"`
	IPA       bool      `json:"ipa"` // a filing or reportorial requirement of an IPA (counted under Sec. 308)
	Frequency Frequency `json:"frequency"`
	// FirstPeriodStart is the first day of the first period, always the 1st of a month.
	FirstPeriodStart string `json:"firstPeriodStart"`
	FixedDue         string `json:"fixedDue"` // for a one-time report
	DueKind          string `json:"dueKind"`
	DueDays          int    `json:"dueDays"`
	DueMonths        int    `json:"dueMonths"`
	DueDay           int    `json:"dueDay"`
	EndsOn           string `json:"endsOn"` // no period starts after this date; empty = still required
	Basis            string `json:"basis"`  // where the operator got the deadline
	Items            []Item `json:"items"`
}

// Filing is one entry in the append-only filing log. A correction or a
// withdrawal is a new entry that supersedes the one before it.
type Filing struct {
	Seq        int    `json:"seq"`
	ReportID   string `json:"reportId"`
	PeriodKey  string `json:"periodKey"`
	FiledOn    string `json:"filedOn"` // the date the operator says it was filed
	Reference  string `json:"reference"`
	DueOn      string `json:"dueOn"` // the due date in force when this entry was recorded
	Withdrawn  bool   `json:"withdrawn"`
	Supersedes int    `json:"supersedes"`
	Ticked     int    `json:"ticked"` // checklist lines ticked when it was recorded
	Items      int    `json:"items"`
	Note       string `json:"note"`
	RecordedAt string `json:"recordedAt"` // when it was typed in
}

type period struct {
	key        string
	start, end time.Time
	due        time.Time
}

// maxPeriods stops a mistyped start date from generating a century of rows.
const maxPeriods = 600

func (rep Report) periods(through time.Time) ([]period, error) {
	if rep.Frequency == Once {
		due, err := ParseDate(rep.FixedDue)
		if err != nil {
			return nil, fmt.Errorf("the due date: %w", err)
		}
		return []period{{key: "once", start: due, end: due, due: due}}, nil
	}
	n, ok := frequencyMonths[rep.Frequency]
	if !ok {
		return nil, fmt.Errorf("%q is not a frequency: use monthly, quarterly, semiannual, annual or once", rep.Frequency)
	}
	first, err := ParseDate(rep.FirstPeriodStart)
	if err != nil {
		return nil, fmt.Errorf("the first period start: %w", err)
	}
	if first.Day() != 1 {
		return nil, fmt.Errorf("the first period must start on the 1st of a month, not %s", rep.FirstPeriodStart)
	}
	stop := through
	if rep.EndsOn != "" {
		ends, err := ParseDate(rep.EndsOn)
		if err != nil {
			return nil, fmt.Errorf("the end date: %w", err)
		}
		if ends.Before(stop) {
			stop = ends
		}
	}
	var out []period
	for i := 0; ; i++ {
		start := firstOfMonthPlus(first, i*n)
		if start.After(stop) {
			break
		}
		if i >= maxPeriods {
			return nil, fmt.Errorf("more than %d periods from %s: check the first period start", maxPeriods, rep.FirstPeriodStart)
		}
		end := firstOfMonthPlus(start, n).AddDate(0, 0, -1)
		p := period{key: ISO(start), start: start, end: end}
		if rep.DueKind == DueDaysAfter {
			p.due = end.AddDate(0, 0, rep.DueDays)
		} else {
			p.due = dayInMonth(firstOfMonthPlus(end, rep.DueMonths), rep.DueDay)
		}
		out = append(out, p)
	}
	return out, nil
}

func (r *Register) report(id string) (*Report, int) {
	for i := range r.Reports {
		if r.Reports[i].ID == id {
			return &r.Reports[i], i
		}
	}
	return nil, -1
}

func (r *Register) filingsFor(reportID string) int {
	n := 0
	for _, f := range r.Filings {
		if f.ReportID == reportID {
			n++
		}
	}
	return n
}

// effectiveFiling returns the entry in force for one occurrence, nil if none
// or withdrawn. Highest Seq wins regardless of order in the slice.
func (r *Register) effectiveFiling(reportID, key string) *Filing {
	var best *Filing
	for i := range r.Filings {
		f := &r.Filings[i]
		if f.ReportID == reportID && f.PeriodKey == key && (best == nil || f.Seq > best.Seq) {
			best = f
		}
	}
	if best == nil || best.Withdrawn {
		return nil
	}
	return best
}

// PutReport adds or changes a report. It returns notices about filings whose
// judgement no longer matches the new due rule, so a change never goes by
// without a word.
func (r *Register) PutReport(in Report) (Report, []string, error) {
	var err error
	if in.Name, err = clean(in.Name, 200, "the report name"); err != nil {
		return in, nil, err
	}
	if norm(in.Name) == "" {
		return in, nil, fmt.Errorf("name the report")
	}
	if !validAgency(in.Agency) && in.Agency != "BIR" {
		return in, nil, fmt.Errorf("%q is not an agency: choose PEZA, BOI, Other IPA or BIR", in.Agency)
	}
	if in.IPA && in.Agency == "BIR" {
		return in, nil, fmt.Errorf("a BIR report is not an IPA filing requirement: untick the IPA box or choose the agency")
	}
	if in.Basis, err = clean(in.Basis, 300, "the source of the deadline"); err != nil {
		return in, nil, err
	}
	if in.Basis == "" {
		return in, nil, fmt.Errorf("say where this deadline comes from (your registration terms, an agency circular): the tool has no built-in report deadlines")
	}
	if in.Frequency != Once {
		in.FixedDue = ""
		switch in.DueKind {
		case DueDaysAfter:
			if in.DueDays < 0 || in.DueDays > 730 {
				return in, nil, fmt.Errorf("days after the period ends must be 0 to 730")
			}
			in.DueMonths, in.DueDay = 0, 0
		case DueDayOfMonth:
			if in.DueMonths < 0 || in.DueMonths > 24 || in.DueDay < 1 || in.DueDay > 31 {
				return in, nil, fmt.Errorf("the due day must be 1 to 31, and 0 to 24 months after the period ends")
			}
			in.DueDays = 0
		default:
			return in, nil, fmt.Errorf("choose how the due date is set")
		}
	} else {
		in.FirstPeriodStart, in.DueKind, in.DueDays, in.DueMonths, in.DueDay, in.EndsOn = "", "", 0, 0, 0, ""
	}
	if _, err := in.periods(Day(2000, 1, 1)); err != nil {
		return in, nil, err
	}
	seen := map[string]bool{}
	items := []Item{}
	for _, it := range in.Items {
		if it.Text, err = clean(it.Text, 300, "a checklist line"); err != nil {
			return in, nil, err
		}
		if it.Text == "" {
			continue
		}
		if it.ID != "" && seen["#"+it.ID] {
			return in, nil, fmt.Errorf("checklist line id %q is used twice", it.ID)
		}
		seen["#"+it.ID] = it.ID != ""
		if seen[norm(it.Text)] {
			return in, nil, fmt.Errorf("the checklist has %q twice", it.Text)
		}
		seen[norm(it.Text)] = true
		items = append(items, it)
	}
	in.Items = items
	for _, o := range r.Reports {
		if o.ID != in.ID && norm(o.Name) == norm(in.Name) && o.Agency == in.Agency {
			return in, nil, fmt.Errorf("%q for %s is already set up as %q", in.Name, in.Agency, o.Name)
		}
	}
	for i := range in.Items {
		if in.Items[i].ID == "" {
			in.Items[i].ID = r.newID("i")
		}
	}
	if in.ID == "" {
		in.ID = r.newID("r")
		r.Reports = append(r.Reports, in)
		return in, nil, nil
	}
	old, idx := r.report(in.ID)
	if old == nil {
		return in, nil, fmt.Errorf("no report %q", in.ID)
	}
	if r.filingsFor(in.ID) > 0 && (old.Frequency != in.Frequency || old.FirstPeriodStart != in.FirstPeriodStart || old.FixedDue != in.FixedDue) {
		return in, nil, fmt.Errorf("this report already has filings recorded against its periods, so its frequency, first period and one-time due date cannot change: set an end date on it and set up a new report")
	}
	r.Reports[idx] = in
	var notices []string
	ps, _ := in.periods(Today().AddDate(1, 0, 0))
	for _, p := range ps {
		if f := r.effectiveFiling(in.ID, p.key); f != nil && f.DueOn != ISO(p.due) {
			notices = append(notices, fmt.Sprintf("The %s filing for the period from %s was judged against a due date of %s; the rule now gives %s. It is still judged against %s unless you record a correction.", in.Name, p.key, f.DueOn, ISO(p.due), f.DueOn))
		}
	}
	return in, notices, nil
}

// DeleteReport removes a report set up by mistake. A report with filings
// cannot be deleted: its missed periods would vanish from the count. Set an
// end date instead.
func (r *Register) DeleteReport(id string) error {
	_, idx := r.report(id)
	if idx < 0 {
		return fmt.Errorf("no report %q", id)
	}
	if r.filingsFor(id) > 0 {
		return fmt.Errorf("this report has filings recorded: it cannot be deleted, set an end date on it instead")
	}
	r.Reports = append(r.Reports[:idx], r.Reports[idx+1:]...)
	for k := range r.Ticks {
		if len(k) > len(id) && k[:len(id)+1] == id+"|" {
			delete(r.Ticks, k)
		}
	}
	return nil
}

func (rep Report) find(key string, today time.Time) (period, bool) {
	ps, err := rep.periods(today.AddDate(2, 0, 0))
	if err != nil {
		return period{}, false
	}
	for _, p := range ps {
		if p.key == key {
			return p, true
		}
	}
	return period{}, false
}

// SetTick ticks or unticks one checklist line for one occurrence.
func (r *Register) SetTick(reportID, key, itemID string, on bool, today time.Time) error {
	rep, _ := r.report(reportID)
	if rep == nil {
		return fmt.Errorf("no report %q", reportID)
	}
	if _, ok := rep.find(key, today); !ok {
		return fmt.Errorf("%q is not a period of %s", key, rep.Name)
	}
	found := false
	for _, it := range rep.Items {
		found = found || it.ID == itemID
	}
	if !found {
		return fmt.Errorf("%q is not a line of the %s checklist", itemID, rep.Name)
	}
	k := reportID + "|" + key
	var next []string
	for _, x := range r.Ticks[k] {
		if x != itemID {
			next = append(next, x)
		}
	}
	if on {
		next = append(next, itemID)
	}
	if len(next) == 0 {
		delete(r.Ticks, k)
	} else {
		r.Ticks[k] = next
	}
	return nil
}

func (r *Register) ticked(rep Report, key string) []string {
	out := []string{}
	for _, it := range rep.Items {
		if contains(r.Ticks[rep.ID+"|"+key], it.ID) {
			out = append(out, it.ID)
		}
	}
	return out
}

// RecordFiling appends a filing, a correction of one, or (withdraw) a note
// that an earlier entry was wrong and the report is not filed. The filing date
// cannot be in the future or before the period starts.
func (r *Register) RecordFiling(reportID, key, filedOn, reference, note string, withdraw bool, today time.Time, now string) (Filing, error) {
	rep, _ := r.report(reportID)
	if rep == nil {
		return Filing{}, fmt.Errorf("no report %q", reportID)
	}
	p, ok := rep.find(key, today)
	if !ok {
		return Filing{}, fmt.Errorf("%q is not a period of %s", key, rep.Name)
	}
	var err error
	if reference, err = clean(reference, 200, "the reference"); err != nil {
		return Filing{}, err
	}
	if note, err = clean(note, 300, "the note"); err != nil {
		return Filing{}, err
	}
	cur := r.effectiveFiling(reportID, key)
	f := Filing{ReportID: reportID, PeriodKey: key, Reference: reference, Note: note, RecordedAt: now, DueOn: ISO(p.due),
		Items: len(rep.Items), Ticked: len(r.ticked(*rep, key))}
	if cur != nil {
		f.Supersedes = cur.Seq
	}
	if withdraw {
		if cur == nil {
			return Filing{}, fmt.Errorf("this period has no filing to withdraw")
		}
		if note == "" {
			return Filing{}, fmt.Errorf("say why the filing is being withdrawn")
		}
		f.Withdrawn = true
	} else {
		d, err := ParseDate(filedOn)
		if err != nil {
			return Filing{}, fmt.Errorf("the filing date: %w", err)
		}
		if d.After(today) {
			return Filing{}, fmt.Errorf("the filing date %s is after today (%s)", filedOn, ISO(today))
		}
		if rep.Frequency != Once && d.Before(p.start) {
			return Filing{}, fmt.Errorf("the filing date %s is before the period starts on %s", filedOn, ISO(p.start))
		}
		if cur != nil && note == "" {
			return Filing{}, fmt.Errorf("this period already has a filing: say why it is being corrected")
		}
		f.FiledOn = filedOn
	}
	f.Seq = r.nextSeq()
	r.Filings = append(r.Filings, f)
	return f, nil
}

// Occurrence statuses.
const (
	OccFiled    = "filed"
	OccLate     = "filed-late"
	OccOverdue  = "overdue"
	OccDueSoon  = "due-soon"
	OccUpcoming = "upcoming"
)

// Occurrence is one period of one report, judged on a date.
type Occurrence struct {
	ReportID    string   `json:"reportId"`
	Report      string   `json:"report"`
	Agency      string   `json:"agency"`
	IPA         bool     `json:"ipa"`
	PeriodKey   string   `json:"periodKey"`
	PeriodStart string   `json:"periodStart"`
	PeriodEnd   string   `json:"periodEnd"`
	Due         string   `json:"due"` // under the rule in force now
	JudgedDue   string   `json:"judgedDue"`
	Status      string   `json:"status"`
	Days        int      `json:"days"` // days to due (negative = overdue), or days late
	Filing      *Filing  `json:"filing"`
	History     []Filing `json:"history"`
	Ticked      []string `json:"ticked"`
	Items       int      `json:"items"`
}

// Occurrences lists every period of every report that has started by asOf,
// plus any whose due date falls within the reminder window, oldest due first.
// A filing recorded with a date after asOf does not count on asOf.
func (r *Register) Occurrences(asOf time.Time) ([]Occurrence, error) {
	remind := int(r.Param(KeyReminderDays))
	out := []Occurrence{}
	for _, rep := range r.Reports {
		ps, err := rep.periods(asOf.AddDate(0, 0, remind))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rep.Name, err)
		}
		for _, p := range ps {
			if rep.Frequency != Once && p.start.After(asOf) && DaysBetween(asOf, p.due) > remind {
				continue
			}
			o := Occurrence{ReportID: rep.ID, Report: rep.Name, Agency: rep.Agency, IPA: rep.IPA, PeriodKey: p.key,
				PeriodStart: ISO(p.start), PeriodEnd: ISO(p.end), Due: ISO(p.due), JudgedDue: ISO(p.due),
				Ticked: r.ticked(rep, p.key), Items: len(rep.Items), History: []Filing{}}
			if rep.Frequency == Once {
				o.PeriodStart, o.PeriodEnd = "", ""
			}
			for _, f := range r.Filings {
				if f.ReportID == rep.ID && f.PeriodKey == p.key {
					o.History = append(o.History, f)
				}
			}
			sort.Slice(o.History, func(i, j int) bool { return o.History[i].Seq < o.History[j].Seq })
			f := r.effectiveFiling(rep.ID, p.key)
			filedOn := time.Time{}
			if f != nil {
				filedOn, _ = ParseDate(f.FiledOn)
			}
			switch {
			case f != nil && !filedOn.After(asOf):
				o.Filing = f
				o.JudgedDue = f.DueOn
				judged, _ := ParseDate(f.DueOn)
				if filedOn.After(judged) {
					o.Status, o.Days = OccLate, DaysBetween(judged, filedOn)
				} else {
					o.Status = OccFiled
				}
			case p.due.Before(asOf):
				o.Status, o.Days = OccOverdue, DaysBetween(asOf, p.due)
			case DaysBetween(asOf, p.due) <= remind:
				o.Status, o.Days = OccDueSoon, DaysBetween(asOf, p.due)
			default:
				o.Status, o.Days = OccUpcoming, DaysBetween(asOf, p.due)
			}
			out = append(out, o)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].JudgedDue != out[j].JudgedDue {
			return out[i].JudgedDue < out[j].JudgedDue
		}
		return out[i].Report < out[j].Report
	})
	return out, nil
}

// Violation is a missed or late IPA report, ranked in due-date order.
type Violation struct {
	Rank        int      `json:"rank"`
	Occurrence  string   `json:"occurrence"`
	Status      string   `json:"status"`
	Consequence string   `json:"consequence"`
	Fine        Centavos `json:"fine"`
}

// Violations counts the IPA reports that are overdue or were filed late on
// asOf, in due-date order, and names the Sec. 308 consequence of each place in
// that order. It does not decide that the IPA treats any of them as a
// violation: that is for the IPA.
func (r *Register) Violations(occ []Occurrence) []Violation {
	out := []Violation{}
	cancel := int(r.Param(KeyCancelAt))
	for _, o := range occ {
		if !o.IPA || (o.Status != OccOverdue && o.Status != OccLate) {
			continue
		}
		v := Violation{Rank: len(out) + 1, Status: o.Status, Occurrence: fmt.Sprintf("%s, %s, due %s", o.Report, periodLabel(o), o.JudgedDue)}
		switch {
		case v.Rank >= cancel:
			v.Consequence = "cancellation of the registration by the IPA"
		case v.Rank == 1:
			v.Fine = Centavos(r.Param(KeyFineFirst))
			v.Consequence = "fine of " + v.Fine.String()
		default:
			v.Fine = Centavos(r.Param(KeyFineSecond))
			v.Consequence = "fine of " + v.Fine.String()
		}
		out = append(out, v)
	}
	return out
}

func periodLabel(o Occurrence) string {
	if o.PeriodStart == "" {
		return "one-time"
	}
	return o.PeriodStart + " to " + o.PeriodEnd
}

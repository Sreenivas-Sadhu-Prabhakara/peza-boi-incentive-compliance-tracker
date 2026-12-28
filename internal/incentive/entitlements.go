package incentive

import (
	"fmt"
	"sort"
	"time"
)

// Kind is an income-tax incentive regime. Only one applies to a registered
// project on any day; the tool flags two that overlap and a gap between them.
type Kind string

const (
	ITH   Kind = "ITH"   // income tax holiday
	SCIT  Kind = "SCIT"  // special corporate income tax
	EDR   Kind = "EDR"   // enhanced deductions regime
	Other Kind = "OTHER" // anything else on the certificate, e.g. a regime kept under a transition rule
)

// KindLabels describes each regime and where it comes from.
var KindLabels = map[Kind]string{
	ITH:   "Income tax holiday (ITH)",
	SCIT:  "Special corporate income tax (SCIT), on gross income earned",
	EDR:   "Enhanced Deductions Regime (EDR)",
	Other: "Other regime on your registration (describe it in the note)",
}

// Agencies are the investment promotion agencies a project can be registered with.
var Agencies = []string{"PEZA", "BOI", "Other IPA"}

func validAgency(a string) bool {
	for _, x := range Agencies {
		if x == a {
			return true
		}
	}
	return false
}

// Entitlement is one incentive period, typed from the enterprise's own
// certificate of entitlement or registration terms. The tool never works out
// how many years a project is entitled to: that depends on its tier, location
// and approving body (RA 12066, NIRC Sec. 296), and is on the certificate.
type Entitlement struct {
	ID        string `json:"id"`
	Project   string `json:"project"`
	Agency    string `json:"agency"`
	Kind      Kind   `json:"kind"`
	From      string `json:"from"`
	To        string `json:"to"`
	Reference string `json:"reference"`
	Note      string `json:"note"`
}

// Certificate is a DTI Export Marketing Bureau certificate the enterprise holds.
type Certificate struct {
	ID        string `json:"id"`
	Number    string `json:"number"`
	ValidFrom string `json:"validFrom"`
	ValidTo   string `json:"validTo"`
	Note      string `json:"note"`
}

func checkSpan(from, to, what string) (time.Time, time.Time, error) {
	f, err := ParseDate(from)
	if err != nil {
		return f, f, fmt.Errorf("%s start: %w", what, err)
	}
	t, err := ParseDate(to)
	if err != nil {
		return f, t, fmt.Errorf("%s end: %w", what, err)
	}
	if t.Before(f) {
		return f, t, fmt.Errorf("%s ends on %s, before it starts on %s", what, to, from)
	}
	return f, t, nil
}

// PutEntitlement adds (empty ID) or replaces an incentive period.
func (r *Register) PutEntitlement(e Entitlement) (Entitlement, error) {
	var err error
	if e.Project, err = clean(e.Project, 200, "the project name"); err != nil {
		return e, err
	}
	if norm(e.Project) == "" {
		return e, fmt.Errorf("name the registered project or activity")
	}
	if !validAgency(e.Agency) {
		return e, fmt.Errorf("%q is not an agency this tool knows: choose PEZA, BOI or Other IPA", e.Agency)
	}
	if _, ok := KindLabels[e.Kind]; !ok {
		return e, fmt.Errorf("%q is not an incentive this tool tracks", e.Kind)
	}
	if _, _, err := checkSpan(e.From, e.To, "the incentive period"); err != nil {
		return e, err
	}
	if e.Reference, err = clean(e.Reference, 200, "the reference"); err != nil {
		return e, err
	}
	if e.Note, err = clean(e.Note, 500, "the note"); err != nil {
		return e, err
	}
	if e.Kind == Other && e.Note == "" {
		return e, fmt.Errorf("describe the other regime in the note")
	}
	if e.ID == "" {
		e.ID = r.newID("e")
		r.Entitlements = append(r.Entitlements, e)
		return e, nil
	}
	for i := range r.Entitlements {
		if r.Entitlements[i].ID == e.ID {
			r.Entitlements[i] = e
			return e, nil
		}
	}
	return e, fmt.Errorf("no incentive period %q", e.ID)
}

// DeleteEntitlement removes an incentive period typed by mistake.
func (r *Register) DeleteEntitlement(id string) error {
	for i := range r.Entitlements {
		if r.Entitlements[i].ID == id {
			r.Entitlements = append(r.Entitlements[:i], r.Entitlements[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no incentive period %q", id)
}

// PutCertificate adds or replaces a DTI-EMB certificate.
func (r *Register) PutCertificate(c Certificate) (Certificate, error) {
	var err error
	if c.Number, err = clean(c.Number, 100, "the certificate number"); err != nil {
		return c, err
	}
	if c.Number == "" {
		return c, fmt.Errorf("enter the certificate number")
	}
	if _, _, err := checkSpan(c.ValidFrom, c.ValidTo, "the certificate"); err != nil {
		return c, err
	}
	if c.Note, err = clean(c.Note, 300, "the note"); err != nil {
		return c, err
	}
	for _, o := range r.Certificates {
		if o.ID != c.ID && norm(o.Number) == norm(c.Number) {
			return c, fmt.Errorf("certificate %q is already recorded as %q", c.Number, o.Number)
		}
	}
	if c.ID == "" {
		c.ID = r.newID("c")
		r.Certificates = append(r.Certificates, c)
		return c, nil
	}
	for i := range r.Certificates {
		if r.Certificates[i].ID == c.ID {
			r.Certificates[i] = c
			return c, nil
		}
	}
	return c, fmt.Errorf("no certificate %q", c.ID)
}

// DeleteCertificate removes a certificate typed by mistake.
func (r *Register) DeleteCertificate(id string) error {
	for i := range r.Certificates {
		if r.Certificates[i].ID == id {
			r.Certificates = append(r.Certificates[:i], r.Certificates[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no certificate %q", id)
}

func (r *Register) certificateOn(d time.Time) *Certificate {
	for _, c := range r.Certificates {
		f, t, err := checkSpan(c.ValidFrom, c.ValidTo, "certificate")
		if err == nil && !d.Before(f) && !d.After(t) {
			cc := c
			return &cc
		}
	}
	return nil
}

// ProjectStatus is where one registered project stands on a date.
type ProjectStatus struct {
	Project  string        `json:"project"`
	Variants []string      `json:"variants"` // other spellings folded into this project
	Agencies []string      `json:"agencies"`
	Periods  []Entitlement `json:"periods"`
	Current  *Entitlement  `json:"current"`
	DaysLeft int           `json:"daysLeft"` // days after asOf that the current period still runs
	Next     *Entitlement  `json:"next"`
	State    string        `json:"state"` // "in-period", "ending-soon", "between", "not-started", "ended"
	Problems []string      `json:"problems"`
	Summary  string        `json:"summary"`
}

// Projects groups the incentive periods by project and judges each on asOf.
// A period runs through the whole of its end date.
func (r *Register) Projects(asOf time.Time) []ProjectStatus {
	remind := int(r.Param(KeyReminderDays))
	groups := map[string]*ProjectStatus{}
	var order []string
	for _, e := range r.Entitlements {
		k := norm(e.Project)
		g, ok := groups[k]
		if !ok {
			g = &ProjectStatus{Project: e.Project, Variants: []string{}, Agencies: []string{}, Problems: []string{}}
			groups[k] = g
			order = append(order, k)
		}
		if e.Project != g.Project && !contains(g.Variants, e.Project) {
			g.Variants = append(g.Variants, e.Project)
		}
		if !contains(g.Agencies, e.Agency) {
			g.Agencies = append(g.Agencies, e.Agency)
		}
		g.Periods = append(g.Periods, e)
	}
	sort.Strings(order)
	out := []ProjectStatus{}
	for _, k := range order {
		g := groups[k]
		sort.SliceStable(g.Periods, func(i, j int) bool { return g.Periods[i].From < g.Periods[j].From })
		if len(g.Variants) > 0 {
			g.Problems = append(g.Problems, fmt.Sprintf("The project is typed more than one way (%q and %q): the tool treats them as one project. Use one spelling.", g.Project, g.Variants[0]))
		}
		if len(g.Agencies) > 1 {
			g.Problems = append(g.Problems, fmt.Sprintf("Periods for this project name are recorded under more than one agency (%v): check they are the same project.", g.Agencies))
		}
		for i := 1; i < len(g.Periods); i++ {
			a, b := g.Periods[i-1], g.Periods[i]
			aTo, _ := ParseDate(a.To)
			bFrom, _ := ParseDate(b.From)
			switch {
			case !bFrom.After(aTo):
				g.Problems = append(g.Problems, fmt.Sprintf("%s (%s to %s) overlaps %s (%s to %s): only one income-tax regime applies on a day. Check the dates on your certificate.", a.Kind, a.From, a.To, b.Kind, b.From, b.To))
			case DaysBetween(aTo, bFrom) > 1:
				g.Problems = append(g.Problems, fmt.Sprintf("Nothing is recorded from %s to %s, between %s and %s.", ISO(aTo.AddDate(0, 0, 1)), ISO(bFrom.AddDate(0, 0, -1)), a.Kind, b.Kind))
			}
		}
		for i := range g.Periods {
			p := g.Periods[i]
			f, _ := ParseDate(p.From)
			t, _ := ParseDate(p.To)
			if !asOf.Before(f) && !asOf.After(t) && g.Current == nil {
				g.Current = &g.Periods[i]
				g.DaysLeft = DaysBetween(asOf, t)
			}
			if f.After(asOf) && g.Next == nil {
				g.Next = &g.Periods[i]
			}
		}
		switch {
		case g.Current != nil && g.DaysLeft <= remind:
			g.State = "ending-soon"
			g.Summary = fmt.Sprintf("%s ends on %s, %d day(s) from %s.", KindLabels[g.Current.Kind], g.Current.To, g.DaysLeft, ISO(asOf))
		case g.Current != nil:
			g.State = "in-period"
			g.Summary = fmt.Sprintf("%s, %s to %s.", KindLabels[g.Current.Kind], g.Current.From, g.Current.To)
		case g.Next != nil && g.Next != &g.Periods[0]:
			g.State = "between"
			g.Summary = fmt.Sprintf("No incentive period is recorded for %s. The next one recorded starts on %s.", ISO(asOf), g.Next.From)
		case g.Next != nil:
			g.State = "not-started"
			g.Summary = fmt.Sprintf("The first incentive period recorded starts on %s.", g.Next.From)
		default:
			g.State = "ended"
			g.Summary = fmt.Sprintf("Every incentive period recorded for this project ended by %s. Unless your registration says otherwise, regular income tax applies after it.", g.Periods[len(g.Periods)-1].To)
		}
		if g.Next != nil && g.Current != nil {
			g.Summary += fmt.Sprintf(" Then %s from %s.", g.Next.Kind, g.Next.From)
		}
		if g.Current != nil && g.Current.Kind == EDR {
			g.Summary += " RMC 105-2026: a summary report is required for enterprises claiming enhanced deductions, first due for taxable years ending on or after 31 December 2026; add it under Reports with the due date from the RMC."
		}
		out = append(out, *g)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

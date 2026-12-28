package incentive

import (
	"fmt"
	"time"
)

// Summary is the overview for one date. Each part says plainly when it has
// nothing to go on, so an empty tracker never reads as "all clear".
type Summary struct {
	AsOf        string          `json:"asOf"`
	Draft       bool            `json:"draft"`
	Unconfirmed []string        `json:"unconfirmed"`
	Projects    []ProjectStatus `json:"projects"`
	ProjectNote string          `json:"projectNote"`
	ThisYear    YearShare       `json:"thisYear"`
	LastYear    YearShare       `json:"lastYear"`
	Benefits    Benefits        `json:"benefits"`
	Attention   []Occurrence    `json:"attention"` // overdue and due soon
	Occurrences []Occurrence    `json:"occurrences"`
	ReportNote  string          `json:"reportNote"`
	Violations  []Violation     `json:"violations"`
	Threshold   []ParamChange   `json:"thresholdChanges"`
}

// Summarise builds the overview for asOf; today bounds what can be final.
func (r *Register) Summarise(asOf, today time.Time) (Summary, error) {
	s := Summary{AsOf: ISO(asOf), Unconfirmed: r.Unconfirmed(), Attention: []Occurrence{}, Threshold: []ParamChange{}}
	if s.Unconfirmed == nil {
		s.Unconfirmed = []string{}
	}
	s.Draft = len(s.Unconfirmed) > 0
	s.Projects = r.Projects(asOf)
	if len(s.Projects) == 0 {
		s.ProjectNote = "No incentive periods are recorded. Add the ITH, SCIT or EDR periods from your certificate of entitlement under Incentives: until then this tool cannot say which incentive applies."
	}
	s.ThisYear = r.ShareOf(asOf.Year(), today)
	s.LastYear = r.ShareOf(asOf.Year()-1, today)
	s.Benefits = r.BenefitsOn(asOf, today)
	occ, err := r.Occurrences(asOf)
	if err != nil {
		return s, err
	}
	s.Occurrences = occ
	for _, o := range occ {
		if o.Status == OccOverdue || o.Status == OccDueSoon {
			s.Attention = append(s.Attention, o)
		}
	}
	switch {
	case len(r.Reports) == 0:
		s.ReportNote = "No reports are set up, so nothing can show as due. This is not the same as having nothing to file: set up each PEZA, BOI or BIR report your registration requires under Reports."
	case len(s.Attention) == 0:
		s.ReportNote = fmt.Sprintf("Nothing overdue or due within %d days among the %d report(s) you set up. Reports you have not set up are not checked.", r.Param(KeyReminderDays), len(r.Reports))
	}
	s.Violations = r.Violations(occ)
	for _, c := range r.ParamLog {
		if c.Key == KeyExportShare {
			s.Threshold = append(s.Threshold, c)
		}
	}
	return s, nil
}

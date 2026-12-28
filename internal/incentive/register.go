package incentive

import (
	"fmt"
	"strings"
	"unicode"
)

// Format tags the data file so that an empty object, "null" or another
// program's JSON is refused at start-up instead of opening as an empty tracker.
const Format = "peza-boi-incentive-tracker-v1"

// Register is everything the tool keeps, in one JSON file.
//
// Sales figures and filings are append-only logs: a correction is a new entry
// that supersedes the one before it, and the figure in force is the entry with
// the highest sequence number, whatever order the entries sit in. Incentive
// periods, certificates and report schedules are master data copied from the
// enterprise's own registration papers and can be edited.
type Register struct {
	Format       string                `json:"format"`
	Enterprise   Enterprise            `json:"enterprise"`
	Entitlements []Entitlement         `json:"entitlements"`
	Certificates []Certificate         `json:"certificates"`
	Sales        []SalesEntry          `json:"sales"`
	Reports      []Report              `json:"reports"`
	Filings      []Filing              `json:"filings"`
	Ticks        map[string][]string   `json:"ticks"`
	Params       map[string]ParamValue `json:"params"`
	ParamLog     []ParamChange         `json:"paramLog"`
	Seq          int                   `json:"seq"`
}

// Enterprise is who the tracker is for.
type Enterprise struct {
	Name         string `json:"name"`
	Registration string `json:"registration"`
}

// New starts an empty register.
func New() *Register {
	r := &Register{Format: Format}
	r.Normalise()
	return r
}

// Normalise fills nil collections so the JSON and the interface never see null.
func (r *Register) Normalise() {
	if r.Entitlements == nil {
		r.Entitlements = []Entitlement{}
	}
	if r.Certificates == nil {
		r.Certificates = []Certificate{}
	}
	if r.Sales == nil {
		r.Sales = []SalesEntry{}
	}
	if r.Reports == nil {
		r.Reports = []Report{}
	}
	for i := range r.Reports {
		if r.Reports[i].Items == nil {
			r.Reports[i].Items = []Item{}
		}
	}
	if r.Filings == nil {
		r.Filings = []Filing{}
	}
	if r.Ticks == nil {
		r.Ticks = map[string][]string{}
	}
	if r.Params == nil {
		r.Params = map[string]ParamValue{}
	}
	if r.ParamLog == nil {
		r.ParamLog = []ParamChange{}
	}
}

// Check refuses a decoded file that is not this tool's register, or one whose
// contents are damaged: a value the tool itself would never have saved must
// not open and then crash every page, or read as a clean result.
func (r *Register) Check() error {
	if r.Format != Format {
		return fmt.Errorf("it is not a PEZA/BOI tracker data file (format %q, expected %q)", r.Format, Format)
	}
	bad := func(format string, a ...any) error { return fmt.Errorf("it is damaged: "+format, a...) }
	for k, v := range r.Params {
		if d, ok := paramDef(k); ok && (v.Value < d.Min || v.Value > d.Max) {
			return bad("%s is %d, outside %d to %d (%s)", d.Label, v.Value, d.Min, d.Max, d.Unit)
		}
	}
	for _, e := range r.Sales {
		if _, _, err := parseMonth(e.Month); err != nil {
			return bad("sales entry #%d: %v", e.Seq, err)
		}
		if e.Export < 0 || e.Domestic < 0 || e.Export > MaxAmount || e.Domestic > MaxAmount {
			return bad("sales entry #%d has an amount outside 0 to %s", e.Seq, MaxAmount)
		}
	}
	for _, e := range r.Entitlements {
		if _, _, err := checkSpan(e.From, e.To, "incentive period "+e.ID); err != nil {
			return bad("%v", err)
		}
	}
	for _, c := range r.Certificates {
		if _, _, err := checkSpan(c.ValidFrom, c.ValidTo, "certificate "+c.Number); err != nil {
			return bad("%v", err)
		}
	}
	for _, rep := range r.Reports {
		if _, err := rep.periods(Day(2000, 1, 1)); err != nil {
			return bad("report %q: %v", rep.Name, err)
		}
	}
	for _, f := range r.Filings {
		if _, err := ParseDate(f.DueOn); err != nil {
			return bad("filing #%d due date: %v", f.Seq, err)
		}
		if _, err := ParseDate(f.FiledOn); err != nil && !f.Withdrawn {
			return bad("filing #%d filing date: %v", f.Seq, err)
		}
	}
	return nil
}

func (r *Register) nextSeq() int {
	r.Seq++
	return r.Seq
}

func (r *Register) newID(prefix string) string { return fmt.Sprintf("%s%d", prefix, r.nextSeq()) }

// norm folds case, spaces and punctuation so that "Project A", "project-a" and
// "PROJECT  A" are one thing.
func norm(s string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(s) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func clean(s string, max int, what string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) > max {
		return "", fmt.Errorf("%s is longer than %d characters", what, max)
	}
	return s, nil
}

// SetEnterprise records who the tracker is for.
func (r *Register) SetEnterprise(e Enterprise) error {
	var err error
	if e.Name, err = clean(e.Name, 200, "the enterprise name"); err != nil {
		return err
	}
	if e.Registration, err = clean(e.Registration, 200, "the registration reference"); err != nil {
		return err
	}
	r.Enterprise = e
	return nil
}

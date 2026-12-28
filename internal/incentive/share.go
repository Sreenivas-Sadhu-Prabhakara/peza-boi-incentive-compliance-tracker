package incentive

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"time"
)

// SalesEntry is one month's sales, in pesos, as typed by the operator. Export
// and domestic are separate, non-overlapping figures; their sum is the base the
// share is measured against. Entries are never edited: a correction is a new
// entry for the same month, and "Withdrawn" removes a month that was entered
// by mistake. The entry with the highest Seq for a month is the one in force.
type SalesEntry struct {
	Seq        int      `json:"seq"`
	Month      string   `json:"month"` // YYYY-MM
	Export     Centavos `json:"export"`
	Domestic   Centavos `json:"domestic"`
	Withdrawn  bool     `json:"withdrawn"`
	Supersedes int      `json:"supersedes"` // Seq of the entry this one replaces, 0 for the first
	Note       string   `json:"note"`
	RecordedAt string   `json:"recordedAt"` // when it was typed in; not a date the operator asserts
}

var monthPattern = regexp.MustCompile(`^([0-9]{4})-(0[1-9]|1[0-2])$`)

func parseMonth(s string) (int, time.Month, error) {
	m := monthPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, fmt.Errorf("%q is not a month in YYYY-MM form", s)
	}
	y, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	if y < 2000 || y > 2200 {
		return 0, 0, fmt.Errorf("%q is outside the years this tool tracks", s)
	}
	return y, time.Month(mo), nil
}

// effectiveSales returns the entry in force for every month that has one.
func (r *Register) effectiveSales() map[string]SalesEntry {
	out := map[string]SalesEntry{}
	for _, e := range r.Sales {
		if cur, ok := out[e.Month]; !ok || e.Seq > cur.Seq {
			out[e.Month] = e
		}
	}
	for k, e := range out {
		if e.Withdrawn {
			delete(out, k)
		}
	}
	return out
}

// AddSales appends a month's figures (or, with withdraw, takes a month out).
// A month that has not ended yet on today is refused: a part-month figure
// typed on the 29th would otherwise count as the whole month once the year
// closes, and the year would read as final on it.
func (r *Register) AddSales(month string, export, domestic Centavos, note string, withdraw bool, today time.Time, now string) (SalesEntry, error) {
	y, m, err := parseMonth(month)
	if err != nil {
		return SalesEntry{}, err
	}
	if Day(y, m+1, 1).After(today) {
		return SalesEntry{}, fmt.Errorf("%s is not over yet (today is %s): enter a month once it has ended, so a part-month figure is never counted as the whole month", month, ISO(today))
	}
	if export < 0 || domestic < 0 || export > MaxAmount || domestic > MaxAmount {
		return SalesEntry{}, fmt.Errorf("an amount is outside 0 to %s", MaxAmount)
	}
	if note, err = clean(note, 300, "the note"); err != nil {
		return SalesEntry{}, err
	}
	cur, has := r.effectiveSales()[month]
	e := SalesEntry{Month: month, Export: export, Domestic: domestic, Note: note, RecordedAt: now}
	if has {
		e.Supersedes = cur.Seq
	}
	if withdraw {
		if !has {
			return SalesEntry{}, fmt.Errorf("%s has no figures to take out", month)
		}
		if note == "" {
			return SalesEntry{}, fmt.Errorf("say why %s is being taken out", month)
		}
		e.Withdrawn, e.Export, e.Domestic = true, 0, 0
	} else if has {
		if cur.Export == export && cur.Domestic == domestic {
			return SalesEntry{}, fmt.Errorf("%s already holds these figures", month)
		}
		if note == "" {
			return SalesEntry{}, fmt.Errorf("%s already has figures: say why they are being corrected", month)
		}
	}
	e.Seq = r.nextSeq()
	r.Sales = append(r.Sales, e)
	return e, nil
}

// Share status values.
const (
	ShareNoFigures  = "no-figures"
	ShareBeforeRule = "before-rule"
	ShareYTDAbove   = "ytd-at-or-above"
	ShareYTDBelow   = "ytd-below"
	ShareMet        = "met"
	ShareBelow      = "below"
)

// YearShare is the export share of one calendar year.
type YearShare struct {
	Year     int      `json:"year"`
	Months   int      `json:"months"`
	Missing  []string `json:"missing"`
	Export   Centavos `json:"export"`
	Domestic Centavos `json:"domestic"`
	Total    Centavos `json:"total"`
	// ShareFloor is the share in hundredths of a percent, rounded DOWN, so
	// 69.996% shows as 69.99% and can never be displayed as 70.00%.
	ShareFloor  int64  `json:"shareFloor"`
	ThresholdBP int64  `json:"thresholdBP"`
	AtOrAbove   bool   `json:"atOrAbove"`
	Final       bool   `json:"final"`
	Status      string `json:"status"`
	// DomesticHeadroom is how much more could be sold at home, on the export
	// figure so far, before the share falls below the threshold.
	DomesticHeadroom Centavos `json:"domesticHeadroom"`
	// ExportShortfall is how much more export would lift the share to the
	// threshold, on the domestic figure so far.
	ExportShortfall Centavos `json:"exportShortfall"`
	AffectsYear     int      `json:"affectsYear"`
	Verdict         string   `json:"verdict"`
	Rule            string   `json:"rule"`
}

func pct(bp int64) string { return fmt.Sprintf("%d.%02d%%", bp/100, bp%100) }

// ShareOf works out the share for year from the months in force. The verdict
// is final only when all twelve months are entered and the year is over on
// today; anything less is reported as year to date, never as met.
func (r *Register) ShareOf(year int, today time.Time) YearShare {
	bp := r.Param(KeyExportShare)
	def, _ := paramDef(KeyExportShare)
	ys := YearShare{Year: year, ThresholdBP: bp, AffectsYear: year + 1, Missing: []string{}, Rule: def.Rule}
	sales := r.effectiveSales()
	for m := time.January; m <= time.December; m++ {
		key := fmt.Sprintf("%04d-%02d", year, int(m))
		e, ok := sales[key]
		if !ok {
			ys.Missing = append(ys.Missing, key)
			continue
		}
		ys.Months++
		ys.Export += e.Export
		ys.Domestic += e.Domestic
	}
	ys.Total = ys.Export + ys.Domestic
	if ys.Total == 0 {
		ys.Status = ShareNoFigures
		if ys.Months == 0 {
			ys.Verdict = fmt.Sprintf("No sales entered for %d. The tool cannot say anything about this year's export share.", year)
		} else {
			ys.Verdict = fmt.Sprintf("%d month(s) of %d are entered, all at zero. With no sales there is no share to measure.", ys.Months, year)
		}
		return ys
	}

	ex, tot := big.NewInt(int64(ys.Export)), big.NewInt(int64(ys.Total))
	dom := big.NewInt(int64(ys.Domestic))
	hundred := big.NewInt(10000)
	share := new(big.Int).Mul(ex, hundred)
	ys.ShareFloor = new(big.Int).Quo(share, tot).Int64()
	ys.AtOrAbove = share.Cmp(new(big.Int).Mul(big.NewInt(bp), tot)) >= 0

	// headroom = floor(export*(10000-bp)/bp) - domestic
	rest := big.NewInt(10000 - bp)
	head := new(big.Int).Quo(new(big.Int).Mul(ex, rest), big.NewInt(bp))
	head.Sub(head, dom)
	if head.Sign() > 0 {
		ys.DomesticHeadroom = Centavos(head.Int64())
	}
	// shortfall = ceil(bp*domestic/(10000-bp)) - export
	num := new(big.Int).Mul(big.NewInt(bp), dom)
	need := new(big.Int).Quo(new(big.Int).Add(num, new(big.Int).Sub(rest, big.NewInt(1))), rest)
	need.Sub(need, ex)
	if need.Sign() > 0 {
		ys.ExportShortfall = Centavos(need.Int64())
	}

	shown := pct(ys.ShareFloor)
	need70 := pct(bp)
	effective, _ := ParseDate(def.Effective)
	switch {
	case Day(year, time.December, 31).Before(effective):
		ys.Status = ShareBeforeRule
		ys.Verdict = fmt.Sprintf("%d ends before %s, when the rule this tool applies took effect. The share (%s) is shown but not judged.", year, def.Effective, shown)
	case ys.Months < 12 || !today.After(Day(year, time.December, 31)):
		ys.Status = ShareYTDBelow
		if ys.AtOrAbove {
			ys.Status = ShareYTDAbove
		}
		why := fmt.Sprintf("%d of 12 months entered", ys.Months)
		if ys.Months == 12 {
			why = "the year is not over"
		}
		ys.Verdict = fmt.Sprintf("Year to date only (%s): export share %s against %s needed. This is not the year's result.", why, shown, need70)
	default:
		ys.Final = true
		if ys.AtOrAbove {
			ys.Status = ShareMet
			ys.Verdict = fmt.Sprintf("On your figures, %d export share was %s, at or above the %s needed.", year, shown, need70)
		} else {
			ys.Status = ShareBelow
			ys.Verdict = fmt.Sprintf("On your figures, %d export share was %s, below the %s needed. Under Sec. 295(D) the duty exemption on importation, the VAT exemption on importation and VAT zero-rating on local purchases are not available in %d.", year, shown, need70, year+1)
		}
	}
	return ys
}

// Benefit status values.
const (
	BenefitKept    = "kept"
	BenefitLost    = "lost"
	BenefitUnknown = "unknown"
)

// Benefits says, for one year, what the previous year's share means for the
// duty and VAT benefits that depend on it, and whether a DTI Export Marketing
// Bureau certificate is recorded for the date asked about.
type Benefits struct {
	Year        int          `json:"year"`
	Basis       YearShare    `json:"basis"`
	Status      string       `json:"status"`
	Verdict     string       `json:"verdict"`
	Certificate *Certificate `json:"certificate"`
	CertNote    string       `json:"certNote"`
	Rule        string       `json:"rule"`
}

// BenefitsOn judges the year of asOf from the year before it.
func (r *Register) BenefitsOn(asOf, today time.Time) Benefits {
	y := asOf.Year()
	b := Benefits{Year: y, Basis: r.ShareOf(y-1, today)}
	b.Rule = "RA 12066: NIRC Sec. 295(D) (falling below the export share disqualifies the benefits in the immediately succeeding year) and Sec. 106(A)(2)(a)(3) (VAT zero-rating on local purchases needs export sales of at least the share of the preceding year's total annual production, with DTI Export Marketing Bureau certification)"
	switch b.Basis.Status {
	case ShareMet:
		b.Status = BenefitKept
		b.Verdict = fmt.Sprintf("%d export share met the threshold on your figures, so %d is not disqualified under Sec. 295(D) by the share. This does not decide any other condition of your registration.", y-1, y)
	case ShareBelow:
		b.Status = BenefitLost
		b.Verdict = fmt.Sprintf("%d export share was below the threshold on your figures: duty-free and VAT-free importation and 0%% VAT on local purchases are not available in %d.", y-1, y)
	default:
		b.Status = BenefitUnknown
		b.Verdict = fmt.Sprintf("Not known: %d has no final export share in this tool (%s).", y-1, b.Basis.Verdict)
	}
	b.Certificate = r.certificateOn(asOf)
	if b.Certificate == nil {
		b.CertNote = fmt.Sprintf("No DTI Export Marketing Bureau certificate recorded that covers %s. 0%% VAT on local purchases also needs one.", ISO(asOf))
	} else {
		b.CertNote = fmt.Sprintf("DTI-EMB certificate %s recorded, covering %s to %s.", b.Certificate.Number, b.Certificate.ValidFrom, b.Certificate.ValidTo)
	}
	return b
}

package incentive

import "fmt"

// Every statutory figure the tool uses is in this one file, with the rule it
// comes from, the source it was read in and the date it took effect. The
// operator can change any of them under "Rules & settings"; the overview and
// the printed summary are stamped DRAFT until each statutory figure has been
// confirmed by the operator against the current rule, and changing a figure
// withdraws its confirmation.

// Unit says how a parameter's integer value is read.
type Unit string

const (
	BasisPoints Unit = "bp"       // 7000 = 70.00%
	Money       Unit = "centavos" // 10000000 = PHP 100,000.00
	Count       Unit = "count"
	Days        Unit = "days"
)

// ParamDef is a figure the tool ships with.
type ParamDef struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Default   int64  `json:"default"`
	Unit      Unit   `json:"unit"`
	Rule      string `json:"rule"`
	Source    string `json:"source"`
	Effective string `json:"effective"`
	// Statutory figures need the operator's confirmation; the tool's own
	// settings (the reminder window) do not.
	Statutory bool   `json:"statutory"`
	Checked   string `json:"checked"`
	Min       int64  `json:"min"`
	Max       int64  `json:"max"`
}

const ra12066 = "https://lawphil.net/statutes/repacts/ra2024/ra_12066_2024.html"

// Parameter keys.
const (
	KeyExportShare  = "export_share_bp"
	KeyFineFirst    = "fine_first"
	KeyFineSecond   = "fine_second"
	KeyCancelAt     = "cancel_at_violation"
	KeySCIT         = "scit_bp"
	KeyEDR          = "edr_bp"
	KeyLocalTax     = "local_tax_bp"
	KeyReminderDays = "reminder_days"
)

// ParamDefs lists every figure, in the order the settings page shows them.
var ParamDefs = []ParamDef{
	{Key: KeyExportShare, Label: "Export sales share needed to keep duty and VAT benefits", Default: 7000, Unit: BasisPoints,
		Rule:   "RA 12066 (CREATE MORE), NIRC Sec. 295(D) and Sec. 106(A)(2)(a)(3): export sales at least 70% of total annual production; below it, duty exemption on importation (Sec. 294(D)) and VAT exemption on importation and VAT zero-rating on local purchases (Sec. 294(E)) are lost in the immediately succeeding year",
		Source: ra12066, Effective: "2024-11-28", Statutory: true, Checked: "read 2026-12-29; law check 2026-12-22", Min: 1, Max: 9999},
	{Key: KeyFineFirst, Label: "Fine, first violation of IPA filing and reportorial requirements", Default: 10_000_000, Unit: Money,
		Rule: "RA 12066, NIRC Sec. 308: first violation, fine of PHP 100,000", Source: ra12066, Effective: "2024-11-28", Statutory: true, Checked: "read 2026-12-29; law check 2026-12-22", Min: 0, Max: int64(MaxAmount)},
	{Key: KeyFineSecond, Label: "Fine, second violation", Default: 50_000_000, Unit: Money,
		Rule: "RA 12066, NIRC Sec. 308: second violation, fine of PHP 500,000", Source: ra12066, Effective: "2024-11-28", Statutory: true, Checked: "read 2026-12-29; law check 2026-12-22", Min: 0, Max: int64(MaxAmount)},
	{Key: KeyCancelAt, Label: "Violation at which the IPA cancels the registration", Default: 3, Unit: Count,
		Rule: "RA 12066, NIRC Sec. 308: third violation, cancellation by the Investment Promotion Agency of the registration of the RBE", Source: ra12066, Effective: "2024-11-28", Statutory: true, Checked: "read 2026-12-29; law check 2026-12-22", Min: 1, Max: 100},
	{Key: KeySCIT, Label: "Special corporate income tax rate (on gross income earned)", Default: 500, Unit: BasisPoints,
		Rule: "RA 12066, NIRC Sec. 294(B): 5% based on gross income earned, in lieu of all national and local taxes", Source: ra12066, Effective: "2024-11-28", Statutory: true, Checked: "read 2026-12-29; law check 2026-12-22", Min: 0, Max: 10000},
	{Key: KeyEDR, Label: "Income tax rate under the Enhanced Deductions Regime", Default: 2000, Unit: BasisPoints,
		Rule: "RA 12066, NIRC Secs. 27(A) and 28(A)(1): 20% on taxable income from the registered project or activity", Source: ra12066, Effective: "2024-11-28", Statutory: true, Checked: "read 2026-12-29; law check 2026-12-22", Min: 0, Max: 10000},
	{Key: KeyLocalTax, Label: "Most a local government may levy during ITH or Enhanced Deductions (of gross income)", Default: 200, Unit: BasisPoints,
		Rule: "RA 12066, NIRC Sec. 294(F): not more than 2% of gross income; not imposed on RBEs under SCIT", Source: ra12066, Effective: "2024-11-28", Statutory: true, Checked: "read 2026-12-29; law check 2026-12-22", Min: 0, Max: 10000},
	{Key: KeyReminderDays, Label: "Remind this many days before a report is due or an incentive ends", Default: 30, Unit: Days,
		Rule: "This tool's own setting, not a rule", Statutory: false, Min: 0, Max: 366},
}

func paramDef(key string) (ParamDef, bool) {
	for _, d := range ParamDefs {
		if d.Key == key {
			return d, true
		}
	}
	return ParamDef{}, false
}

// ParamValue is the operator's value for one parameter.
type ParamValue struct {
	Value     int64 `json:"value"`
	Confirmed bool  `json:"confirmed"`
}

// ParamChange is one entry in the append-only log of parameter changes, so a
// threshold relaxed afterwards to make a past year read clean leaves a trace.
type ParamChange struct {
	Seq        int    `json:"seq"`
	Key        string `json:"key"`
	From       int64  `json:"from"`
	To         int64  `json:"to"`
	RecordedAt string `json:"recordedAt"`
}

// Param returns the value in force for key.
func (r *Register) Param(key string) int64 {
	if v, ok := r.Params[key]; ok {
		return v.Value
	}
	d, _ := paramDef(key)
	return d.Default
}

// Unconfirmed lists the statutory figures the operator has not confirmed.
func (r *Register) Unconfirmed() []string {
	var out []string
	for _, d := range ParamDefs {
		if d.Statutory && !r.Params[d.Key].Confirmed {
			out = append(out, d.Label)
		}
	}
	return out
}

// SetParam changes one figure and/or its confirmation. A changed value is
// logged and is unconfirmed unless confirmed in the same request.
func (r *Register) SetParam(key string, value int64, confirmed bool, now string) error {
	d, ok := paramDef(key)
	if !ok {
		return fmt.Errorf("%q is not a setting this tool has", key)
	}
	if value < d.Min || value > d.Max {
		return fmt.Errorf("%s must be between %d and %d (%s)", d.Label, d.Min, d.Max, d.Unit)
	}
	old := r.Param(key)
	if old != value {
		r.ParamLog = append(r.ParamLog, ParamChange{Seq: r.nextSeq(), Key: key, From: old, To: value, RecordedAt: now})
	}
	r.Params[key] = ParamValue{Value: value, Confirmed: confirmed}
	return nil
}

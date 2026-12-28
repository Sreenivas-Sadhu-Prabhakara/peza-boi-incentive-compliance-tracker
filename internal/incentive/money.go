package incentive

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Centavos is an amount of Philippine pesos in integer hundredths. No binary
// float ever holds money in this tool.
type Centavos int64

// MaxAmount caps one typed amount at PHP 99,999,999,999.99. Twelve months of
// two amounts at this cap, multiplied by 10,000 basis points, still fit in an
// int64, but the share arithmetic uses math/big anyway.
const MaxAmount Centavos = 9_999_999_999_999

var (
	plainDigits   = regexp.MustCompile(`^[0-9]+$`)
	international = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)
	indian        = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`)
)

// ParsePesos reads an amount typed by a person: "1234", "1234.5",
// "1,234,567.89" (international grouping) or "12,34,567.89" (Indian grouping).
// A comma is accepted only as a well-formed thousands separator. "1,5",
// "1,00,00" and "80,50" are refused with what was typed, never read as 15,
// 10000 or 8050. More than two decimals is refused rather than rounded.
// Negative amounts are refused: a sales figure cannot be below nothing.
func ParsePesos(raw string) (Centavos, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "PHP")
	s = strings.TrimPrefix(s, "₱")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative: enter the amount without a minus sign", raw)
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if hasDot && strings.Contains(frac, ".") {
		return 0, fmt.Errorf("%q has more than one decimal point", raw)
	}
	if strings.Contains(frac, ",") {
		return 0, fmt.Errorf("%q has a comma after the decimal point", raw)
	}
	if whole == "" {
		whole = "0"
	}
	if strings.Contains(whole, ",") {
		if !international.MatchString(whole) && !indian.MatchString(whole) {
			return 0, fmt.Errorf("%q: a comma is accepted only as a thousands separator (100,000 or 1,00,000); a decimal comma is not accepted, use a point", raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if !plainDigits.MatchString(whole) {
		return 0, fmt.Errorf("%q is not an amount in pesos", raw)
	}
	if hasDot {
		if frac == "" || !plainDigits.MatchString(frac) {
			return 0, fmt.Errorf("%q is not an amount in pesos", raw)
		}
		if len(frac) > 2 {
			return 0, fmt.Errorf("%q has more than two decimals: enter pesos and centavos only", raw)
		}
	}
	for len(frac) < 2 {
		frac += "0"
	}
	if len(whole) > 11 {
		return 0, fmt.Errorf("%q is above the PHP 99,999,999,999.99 this tool accepts", raw)
	}
	pesos, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount in pesos", raw)
	}
	cents, _ := strconv.ParseInt(frac, 10, 64)
	return Centavos(pesos*100 + cents), nil
}

// String formats with international grouping and two decimals: "PHP 1,234.50".
func (c Centavos) String() string {
	neg := c < 0
	if neg {
		c = -c
	}
	whole := strconv.FormatInt(int64(c)/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%sPHP %s.%02d", sign, b.String(), int64(c)%100)
}

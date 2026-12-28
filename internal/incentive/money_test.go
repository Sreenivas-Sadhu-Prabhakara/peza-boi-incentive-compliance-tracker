package incentive

import "testing"

// Mislead 6: a typed amount read as a different number.
func TestParsePesosAcceptsBothGroupings(t *testing.T) {
	cases := map[string]Centavos{
		"1234":               123400,
		"1234.5":             123450,
		"0.05":               5,
		".5":                 50,
		"100,000":            10000000,
		"1,00,000":           10000000,
		"12,34,567.89":       123456789,
		"1,234,567.89":       123456789,
		"PHP 2,500":          250000,
		"₱99,999,999,999.99": 9999999999999,
	}
	for in, want := range cases {
		got, err := ParsePesos(in)
		if err != nil || got != want {
			t.Errorf("ParsePesos(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

func TestParsePesosRefusesMalformedCommas(t *testing.T) {
	for _, in := range []string{"1,5", "1,00,00", "80,50", "1,0000", ",100", "100,", "12,3456", "1.234,56", "1.2.3", "-5", "1.234", "abc", "", "100000000000"} {
		if got, err := ParsePesos(in); err == nil {
			t.Errorf("ParsePesos(%q) = %d; want an error", in, got)
		}
	}
}

func TestCentavosString(t *testing.T) {
	if s := Centavos(123456789).String(); s != "PHP 1,234,567.89" {
		t.Fatal(s)
	}
	if s := Centavos(5).String(); s != "PHP 0.05" {
		t.Fatal(s)
	}
}

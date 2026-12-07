package domain

import (
	"errors"
	"fmt"
)

// ErrInvalidSalary is returned when a currency, money amount or salary is
// not valid. Every such error is a *SalaryError that carries a reason code.
var ErrInvalidSalary = errors.New("invalid salary")

// Reasons of an invalid salary (R-003).
const (
	ReasonSalaryCurrencyMissing = "salary-currency-missing"
	ReasonSalaryCurrencyUnknown = "salary-currency-unknown"
	ReasonSalaryAmountNegative  = "salary-amount-negative"
	ReasonSalaryRangeInvalid    = "salary-range-invalid"
	ReasonSalaryPeriodMissing   = "salary-period-missing"
)

// SalaryError reports why a currency, money amount or salary is invalid.
// It matches ErrInvalidSalary with errors.Is.
type SalaryError struct {
	Reason string
}

func (e *SalaryError) Error() string {
	return fmt.Sprintf("%s: %s", ErrInvalidSalary, e.Reason)
}

// Unwrap lets errors.Is match ErrInvalidSalary.
func (e *SalaryError) Unwrap() error { return ErrInvalidSalary }

// currencyExponent returns the minor unit exponent of an ISO 4217
// alphabetic code. Source: SIX Group, ISO 4217 "List One" (list-one.xml),
// published 2026-09-17, accessed 2026-12-07. Entries without a minor unit
// (metals, the SDR and the test and no-currency codes) are left out on
// purpose. The table is local so that the package keeps no mutable state.
func currencyExponent(code string) (int, bool) {
	exp, ok := map[string]int{
		"AED": 2, "AFN": 2, "ALL": 2, "AMD": 2, "AOA": 2, "ARS": 2, "AUD": 2,
		"AWG": 2, "AZN": 2, "BAM": 2, "BBD": 2, "BDT": 2, "BHD": 3, "BIF": 0,
		"BMD": 2, "BND": 2, "BOB": 2, "BOV": 2, "BRL": 2, "BSD": 2, "BTN": 2,
		"BWP": 2, "BYN": 2, "BZD": 2, "CAD": 2, "CDF": 2, "CHE": 2, "CHF": 2,
		"CHW": 2, "CLF": 4, "CLP": 0, "CNY": 2, "COP": 2, "COU": 2, "CRC": 2,
		"CUP": 2, "CVE": 2, "CZK": 2, "DJF": 0, "DKK": 2, "DOP": 2, "DZD": 2,
		"EGP": 2, "ERN": 2, "ETB": 2, "EUR": 2, "FJD": 2, "FKP": 2, "GBP": 2,
		"GEL": 2, "GHS": 2, "GIP": 2, "GMD": 2, "GNF": 0, "GTQ": 2, "GYD": 2,
		"HKD": 2, "HNL": 2, "HTG": 2, "HUF": 2, "IDR": 2, "ILS": 2, "INR": 2,
		"IQD": 3, "IRR": 2, "ISK": 0, "JMD": 2, "JOD": 3, "JPY": 0, "KES": 2,
		"KGS": 2, "KHR": 2, "KMF": 0, "KPW": 2, "KRW": 0, "KWD": 3, "KYD": 2,
		"KZT": 2, "LAK": 2, "LBP": 2, "LKR": 2, "LRD": 2, "LSL": 2, "LYD": 3,
		"MAD": 2, "MDL": 2, "MGA": 2, "MKD": 2, "MMK": 2, "MNT": 2, "MOP": 2,
		"MRU": 2, "MUR": 2, "MVR": 2, "MWK": 2, "MXN": 2, "MXV": 2, "MYR": 2,
		"MZN": 2, "NAD": 2, "NGN": 2, "NIO": 2, "NOK": 2, "NPR": 2, "NZD": 2,
		"OMR": 3, "PAB": 2, "PEN": 2, "PGK": 2, "PHP": 2, "PKR": 2, "PLN": 2,
		"PYG": 0, "QAR": 2, "RON": 2, "RSD": 2, "RUB": 2, "RWF": 0, "SAR": 2,
		"SBD": 2, "SCR": 2, "SDG": 2, "SEK": 2, "SGD": 2, "SHP": 2, "SLE": 2,
		"SOS": 2, "SRD": 2, "SSP": 2, "STN": 2, "SVC": 2, "SYP": 2, "SZL": 2,
		"THB": 2, "TJS": 2, "TMT": 2, "TND": 3, "TOP": 2, "TRY": 2, "TTD": 2,
		"TWD": 2, "TZS": 2, "UAH": 2, "UGX": 0, "USD": 2, "USN": 2, "UYI": 0,
		"UYU": 2, "UYW": 4, "UZS": 2, "VED": 2, "VES": 2, "VND": 0, "VUV": 0,
		"WST": 2, "XAD": 2, "XAF": 0, "XCD": 2, "XCG": 2, "XOF": 0, "XPF": 0,
		"YER": 2, "ZAR": 2, "ZMW": 2, "ZWG": 2,
	}[code]
	return exp, ok
}

// Currency is an ISO 4217 currency and its minor unit exponent. Build it
// with NewCurrency; the zero value is a missing currency.
type Currency struct {
	code     string
	exponent int
}

// NewCurrency returns the currency of an ISO 4217 alphabetic code, written
// in upper case. It fails with a *SalaryError when the code is empty or is
// not a currency with a minor unit.
func NewCurrency(code string) (Currency, error) {
	if code == "" {
		return Currency{}, &SalaryError{Reason: ReasonSalaryCurrencyMissing}
	}
	exp, ok := currencyExponent(code)
	if !ok {
		return Currency{}, &SalaryError{Reason: ReasonSalaryCurrencyUnknown}
	}
	return Currency{code: code, exponent: exp}, nil
}

// Code returns the ISO 4217 alphabetic code.
func (c Currency) Code() string { return c.code }

// Exponent returns the number of decimal digits of the minor unit.
func (c Currency) Exponent() int { return c.exponent }

// Money is an amount of a currency in integer minor units, for example
// 900000 BRL is R$ 9.000,00. Build it with NewMoney.
type Money struct {
	amount   int64
	currency Currency
}

// NewMoney returns an amount in minor units. It fails with a *SalaryError
// when the amount is negative or the currency is missing.
func NewMoney(amount int64, currency Currency) (Money, error) {
	if currency.code == "" {
		return Money{}, &SalaryError{Reason: ReasonSalaryCurrencyMissing}
	}
	if amount < 0 {
		return Money{}, &SalaryError{Reason: ReasonSalaryAmountNegative}
	}
	return Money{amount: amount, currency: currency}, nil
}

// Amount returns the amount in minor units.
func (m Money) Amount() int64 { return m.amount }

// Currency returns the currency of the amount.
func (m Money) Currency() Currency { return m.currency }

// Period is the time unit a salary is paid for (R-003).
type Period string

// The periods of R-003.
const (
	PeriodHour  Period = "hour"
	PeriodMonth Period = "month"
	PeriodYear  Period = "year"
)

// Periods returns the periods in spec order.
func Periods() []Period {
	return []Period{PeriodHour, PeriodMonth, PeriodYear}
}

// ParsePeriod returns the Period named exactly s.
func ParsePeriod(s string) (Period, error) {
	return parseCatalog("period", Periods(), s)
}

// Salary is a fixed amount or a range of money for a period (R-003). Build
// it with NewSalary or NewFixedSalary.
type Salary struct {
	min    Money
	max    Money
	period Period
}

// NewSalary returns the range from lower to upper for period. It fails with
// a *SalaryError when a currency or the period is missing, or when the
// currencies differ or lower is above upper.
func NewSalary(lower, upper Money, period Period) (Salary, error) {
	if lower.currency.code == "" || upper.currency.code == "" {
		return Salary{}, &SalaryError{Reason: ReasonSalaryCurrencyMissing}
	}
	if period == "" {
		return Salary{}, &SalaryError{Reason: ReasonSalaryPeriodMissing}
	}
	if lower.currency != upper.currency || lower.amount > upper.amount {
		return Salary{}, &SalaryError{Reason: ReasonSalaryRangeInvalid}
	}
	return Salary{min: lower, max: upper, period: period}, nil
}

// NewFixedSalary returns a salary of exactly amount for period.
func NewFixedSalary(amount Money, period Period) (Salary, error) {
	return NewSalary(amount, amount, period)
}

// Min returns the lower bound; for a fixed salary it equals Max.
func (s Salary) Min() Money { return s.min }

// Max returns the upper bound; for a fixed salary it equals Min.
func (s Salary) Max() Money { return s.max }

// Period returns the period the salary is paid for.
func (s Salary) Period() Period { return s.period }

// IsFixed reports whether the salary is a single amount.
func (s Salary) IsFixed() bool { return s.min == s.max }

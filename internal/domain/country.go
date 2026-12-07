package domain

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidCountry is returned when a country is not valid. Every such
// error is a *CountryError that carries a reason code.
var ErrInvalidCountry = errors.New("invalid country")

// ErrInvalidContentLanguage is returned when a posting language is not
// valid. Every such error is a *ContentLanguageError that carries a reason
// code.
var ErrInvalidContentLanguage = errors.New("invalid content language")

// Reasons of an invalid country or posting language (R-004). The missing
// reasons are the ones the spec names; the unknown reasons cover a value
// that is present but not in the embedded list.
const (
	ReasonCountryMissing         = "country-missing"
	ReasonCountryUnknown         = "country-unknown"
	ReasonLanguageMissing        = "language-missing"
	ReasonContentLanguageUnknown = "language-unknown"
)

// CountryError reports why a country is invalid. It matches
// ErrInvalidCountry with errors.Is.
type CountryError struct {
	Reason string
}

func (e *CountryError) Error() string {
	return fmt.Sprintf("%s: %s", ErrInvalidCountry, e.Reason)
}

// Unwrap lets errors.Is match ErrInvalidCountry.
func (e *CountryError) Unwrap() error { return ErrInvalidCountry }

// ContentLanguageError reports why a posting language is invalid. It
// matches ErrInvalidContentLanguage with errors.Is.
type ContentLanguageError struct {
	Reason string
}

func (e *ContentLanguageError) Error() string {
	return fmt.Sprintf("%s: %s", ErrInvalidContentLanguage, e.Reason)
}

// Unwrap lets errors.Is match ErrInvalidContentLanguage.
func (e *ContentLanguageError) Unwrap() error { return ErrInvalidContentLanguage }

// isCountryCode reports whether code is an officially assigned ISO 3166-1
// alpha-2 code. Source: the IANA time zone database, file iso3166.tab
// (public domain), release 2026f, current as of ISO/TC 46 N1127
// (2024-02-29), accessed 2026-12-07. The table is local so that the package
// keeps no mutable state.
func isCountryCode(code string) bool {
	const codes = "AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ " +
		"BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ " +
		"CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ " +
		"DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR " +
		"GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY " +
		"HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP " +
		"KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY " +
		"MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ " +
		"NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN " +
		"PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL " +
		"SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR " +
		"TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA " +
		"ZM ZW"
	if len(code) != 2 {
		return false
	}
	for _, c := range strings.Fields(codes) {
		if c == code {
			return true
		}
	}
	return false
}

// isLanguageCode reports whether code is an ISO 639-1 two-letter language
// code, which is the primary language tag of BCP 47 for these languages.
// Source: Debian iso-codes 4.16.0, file iso_639-2.json (field alpha_2),
// accessed 2026-12-07. The table is local so that the package keeps no
// mutable state.
func isLanguageCode(code string) bool {
	const codes = "aa ab ae af ak am an ar as av ay az ba be bg bh bi bm bn bo " +
		"br bs ca ce ch co cr cs cu cv cy da de dv dz ee el en eo es et eu " +
		"fa ff fi fj fo fr fy ga gd gl gn gu gv ha he hi ho hr ht hu hy hz " +
		"ia id ie ig ii ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr " +
		"ks ku kv kw ky la lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms " +
		"mt my na nb nd ne ng nl nn no nr nv ny oc oj om or os pa pi pl ps " +
		"pt qu rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr ss st " +
		"su sv sw ta te tg th ti tk tl tn to tr ts tt tw ty ug uk ur uz ve " +
		"vi vo wa wo xh yi yo za zh zu"
	if len(code) != 2 {
		return false
	}
	for _, c := range strings.Fields(codes) {
		if c == code {
			return true
		}
	}
	return false
}

// Country is the country of a job, an ISO 3166-1 alpha-2 code in upper
// case. The zero value is not a valid country; use NewCountry.
type Country struct {
	code string
}

// NewCountry returns the country with the given alpha-2 code. The code must
// match the list exactly, so "br" and "ZZ" fail. It fails with a
// *CountryError when the code is empty or unknown.
func NewCountry(code string) (Country, error) {
	if code == "" {
		return Country{}, &CountryError{Reason: ReasonCountryMissing}
	}
	if !isCountryCode(code) {
		return Country{}, &CountryError{Reason: ReasonCountryUnknown}
	}
	return Country{code: code}, nil
}

// Code returns the alpha-2 code.
func (c Country) Code() string { return c.code }

// ContentLanguage is the language of a posting, kept as the BCP 47 primary
// tag in lower case. The zero value is not valid; use NewContentLanguage.
type ContentLanguage struct {
	primary string
}

// NewContentLanguage returns the language of a BCP 47 tag such as "pt-BR".
// Only the primary tag is kept. Tags are case-insensitive. It fails with a
// *ContentLanguageError when the tag is empty, malformed or its primary tag
// is not in the list.
func NewContentLanguage(tag string) (ContentLanguage, error) {
	if tag == "" {
		return ContentLanguage{}, &ContentLanguageError{Reason: ReasonLanguageMissing}
	}
	parts := strings.Split(strings.ToLower(tag), "-")
	if !isLanguageCode(parts[0]) {
		return ContentLanguage{}, &ContentLanguageError{Reason: ReasonContentLanguageUnknown}
	}
	for _, sub := range parts[1:] {
		if !isSubtag(sub) {
			return ContentLanguage{}, &ContentLanguageError{Reason: ReasonContentLanguageUnknown}
		}
	}
	return ContentLanguage{primary: parts[0]}, nil
}

// isSubtag reports whether s has the shape of a BCP 47 subtag: one to eight
// ASCII letters or digits.
func isSubtag(s string) bool {
	if len(s) < 1 || len(s) > 8 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// Primary returns the primary language tag, such as "pt".
func (l ContentLanguage) Primary() string { return l.primary }

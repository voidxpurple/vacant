package domain

import (
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidCountry = errors.New("invalid country")

var ErrInvalidContentLanguage = errors.New("invalid content language")

const (
	ReasonCountryMissing         RejectionReason = "country-missing"
	ReasonCountryUnknown         RejectionReason = "country-unknown"
	ReasonLanguageMissing        RejectionReason = "language-missing"
	ReasonContentLanguageUnknown RejectionReason = "language-unknown"
)

type CountryError struct {
	Reason RejectionReason
}

func (e *CountryError) Error() string {
	return fmt.Sprintf("%s: %s", ErrInvalidCountry, e.Reason)
}

func (e *CountryError) Unwrap() error { return ErrInvalidCountry }

type ContentLanguageError struct {
	Reason RejectionReason
}

func (e *ContentLanguageError) Error() string {
	return fmt.Sprintf("%s: %s", ErrInvalidContentLanguage, e.Reason)
}

func (e *ContentLanguageError) Unwrap() error { return ErrInvalidContentLanguage }

func isCountryCode(code string) bool {
	// why: source is IANA tz iso3166.tab, release 2026f, accessed 2026-12-07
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

func isLanguageCode(code string) bool {
	// why: source is Debian iso-codes 4.16.0 iso_639-2.json, accessed 2026-12-07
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

type Country struct {
	code string
}

func NewCountry(code string) (Country, error) {
	if code == "" {
		return Country{}, &CountryError{Reason: ReasonCountryMissing}
	}
	if !isCountryCode(code) {
		return Country{}, &CountryError{Reason: ReasonCountryUnknown}
	}
	return Country{code: code}, nil
}

func (c Country) Code() string { return c.code }

type ContentLanguage struct {
	primary string
}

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

func (l ContentLanguage) Primary() string { return l.primary }

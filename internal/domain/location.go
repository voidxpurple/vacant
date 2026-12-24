package domain

import "slices"

const ReasonRemoteNotOpenToBrazil RejectionReason = "remote-not-open-to-brazil"

const brazilCode = "BR"

type ScopeKind string

const (
	ScopeWorldwide ScopeKind = "worldwide"
	ScopeRegion    ScopeKind = "region"
	ScopeCountries ScopeKind = "countries"
	ScopeForeign   ScopeKind = "foreign"
)

type RemoteScope struct {
	kind      ScopeKind
	region    Region
	countries []Country
}

func WorldwideScope() RemoteScope {
	return RemoteScope{kind: ScopeWorldwide}
}

func ForeignScope() RemoteScope {
	return RemoteScope{kind: ScopeForeign}
}

func RegionScope(region Region) (RemoteScope, error) {
	known, err := ParseRegion(string(region))
	if err != nil {
		return RemoteScope{}, err
	}
	return RemoteScope{kind: ScopeRegion, region: known}, nil
}

func CountriesScope(countries ...Country) (RemoteScope, error) {
	if len(countries) == 0 || slices.Contains(countries, Country{}) {
		return RemoteScope{}, &CountryError{Reason: ReasonCountryMissing}
	}
	distinct := make([]Country, 0, len(countries))
	for _, c := range countries {
		if !slices.Contains(distinct, c) {
			distinct = append(distinct, c)
		}
	}
	return RemoteScope{kind: ScopeCountries, countries: distinct}, nil
}

func (s RemoteScope) Kind() ScopeKind { return s.kind }

func (s RemoteScope) Region() Region { return s.region }

func (s RemoteScope) Countries() []Country { return slices.Clone(s.countries) }

func (s RemoteScope) OpenToBrazil() bool {
	switch s.kind {
	case ScopeWorldwide:
		return true
	case ScopeRegion:
		return s.region.OpenToBrazil()
	case ScopeCountries:
		return slices.ContainsFunc(s.countries, func(c Country) bool { return c.code == brazilCode })
	default:
		return false
	}
}

type Location struct {
	country Country
	scope   RemoteScope
}

func CountryLocation(country Country) Location {
	return Location{country: country}
}

func RemoteLocation(scope RemoteScope) Location {
	return Location{scope: scope}
}

func (l Location) hasCountry() bool { return l.country != Country{} }

func (l Location) hasScope() bool { return l.scope.kind != "" }

func (l Location) Country() (Country, bool) {
	return l.country, l.hasCountry()
}

func (l Location) Scope() (RemoteScope, bool) {
	return l.scope, l.hasScope()
}

func (l Location) IsZero() bool {
	return !l.hasCountry() && !l.hasScope()
}

func checkLocation(workModel WorkModel, location Location) error {
	if location.IsZero() {
		return nil
	}
	if workModel == WorkModelRemote {
		scope, ok := location.Scope()
		switch {
		case !ok:
			return &JobError{Reason: ReasonCountryMissing}
		case !scope.OpenToBrazil():
			return &JobError{Reason: ReasonRemoteNotOpenToBrazil}
		}
		return nil
	}
	if !location.hasCountry() {
		return &JobError{Reason: ReasonCountryMissing}
	}
	return nil
}

package domain_test

import (
	"reflect"
	"slices"
	"testing"

	"vacant/internal/domain"
)

func allReasons() []any {
	return []any{
		domain.ReasonTitleMissing,
		domain.ReasonCompanyMissing,
		domain.ReasonSourceNameMissing,
		domain.ReasonSourceURLMissing,
		domain.ReasonSourceURLInvalid,
		domain.ReasonContractTypeMissing,
		domain.ReasonWorkModelMissing,
		domain.ReasonAreaMissing,
		domain.ReasonLevelMissing,
		domain.ReasonPublishedDateMissing,
		domain.ReasonTitleTooLong,
		domain.ReasonCompanyTooLong,
		domain.ReasonSourceNameTooLong,
		domain.ReasonSourceURLTooLong,
		domain.ReasonApplyLinkTooLong,
		domain.ReasonApplyLinkInvalid,
		domain.ReasonSummaryTooLong,
		domain.ReasonSalaryCurrencyMissing,
		domain.ReasonSalaryCurrencyUnknown,
		domain.ReasonSalaryAmountNegative,
		domain.ReasonSalaryRangeInvalid,
		domain.ReasonSalaryPeriodMissing,
		domain.ReasonSalaryPeriodUnknown,
		domain.ReasonCountryMissing,
		domain.ReasonCountryUnknown,
		domain.ReasonRemoteNotOpenToBrazil,
		domain.ReasonLanguageMissing,
		domain.ReasonContentLanguageUnknown,
		domain.ReasonLanguageBanned,
		domain.ReasonLanguageWarning,
		domain.ReasonTooOld,
		domain.ReasonStale,
	}
}

func TestReasonConstantsHaveTheReasonType(t *testing.T) {
	want := reflect.TypeFor[domain.RejectionReason]()
	for _, reason := range allReasons() {
		if got := reflect.TypeOf(reason); got != want {
			t.Errorf("%v has type %v, want %v", reason, got, want)
		}
	}
}

func TestFieldsThatCarryAReasonHaveTheReasonType(t *testing.T) {
	want := reflect.TypeFor[domain.RejectionReason]()
	carriers := map[string]reflect.Type{
		"JobError":             reflect.TypeFor[domain.JobError](),
		"SalaryError":          reflect.TypeFor[domain.SalaryError](),
		"CountryError":         reflect.TypeFor[domain.CountryError](),
		"ContentLanguageError": reflect.TypeFor[domain.ContentLanguageError](),
		"LanguageEvaluation":   reflect.TypeFor[domain.LanguageEvaluation](),
	}
	for name, carrier := range carriers {
		field, ok := carrier.FieldByName("Reason")
		if !ok {
			t.Errorf("%s has no Reason field", name)
			continue
		}
		if field.Type != want {
			t.Errorf("%s.Reason has type %v, want %v", name, field.Type, want)
		}
	}
}

func TestRejectionReasonsListsEveryReason(t *testing.T) {
	listed := domain.RejectionReasons()
	for _, reason := range allReasons() {
		typed, ok := reason.(domain.RejectionReason)
		if !ok {
			t.Errorf("%v is not a RejectionReason", reason)
			continue
		}
		if !slices.Contains(listed, typed) {
			t.Errorf("RejectionReasons lacks %q", typed)
		}
	}
	if len(listed) != len(allReasons()) {
		t.Errorf("RejectionReasons has %d reasons, the test names %d", len(listed), len(allReasons()))
	}
}

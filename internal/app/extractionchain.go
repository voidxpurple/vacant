package app

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"vacant/internal/domain"
)

const summaryEllipsis = "…"

type ExtractionChain struct {
	stack      *StackDetector
	classifier *Classifier
}

func NewExtractionChain(stack *StackDetector, classifier *Classifier) *ExtractionChain {
	return &ExtractionChain{stack: stack, classifier: classifier}
}

func (c *ExtractionChain) Extract(raw RawJob) (Candidate, error) {
	text := raw.Title + "\n" + raw.Body
	classification := c.classify(raw, text)
	workModel := firstSet(parsedWorkModel(raw.WorkModel), classification.WorkModel)
	stack := c.stack.Detect(text)
	return Candidate{
		JobCandidate: domain.JobCandidate{
			Title:          raw.Title,
			Company:        raw.Company,
			SourceName:     raw.SourceName,
			SourceURL:      raw.SourceURL,
			ApplyLink:      raw.ApplyLink,
			Summary:        shortenSummary(raw.Body),
			ContractType:   classification.ContractType,
			WorkModel:      workModel,
			Area:           classification.Area,
			Level:          classification.Level,
			Salary:         chainSalary(raw),
			Location:       chainLocation(raw, workModel),
			Language:       detectedLanguage(text),
			StackLanguages: stack.Languages,
			PublishedAt:    raw.PublishedAt,
		},
		Frameworks: stack.Frameworks,
	}, nil
}

func parsedWorkModel(value string) domain.WorkModel {
	model := domain.WorkModel(strings.ToLower(strings.TrimSpace(value)))
	if slices.Contains(domain.WorkModels(), model) {
		return model
	}
	return ""
}

func detectedLanguage(text string) domain.ContentLanguage {
	language, found := ExtractContentLanguage(text)
	if !found {
		return domain.ContentLanguage{}
	}
	return language
}

func (c *ExtractionChain) classify(raw RawJob, text string) Classification {
	fromTitle := c.classifier.Classify(raw.Title)
	fromText := c.classifier.Classify(text)
	return Classification{
		Area: c.pickArea(
			c.classifier.Classify(raw.Category).Area,
			c.classifier.ClassifyTitleArea(raw.Title),
			fromText.Area,
		),
		Level:        firstSet(c.classifier.Classify(raw.Level).Level, firstSet(fromTitle.Level, fromText.Level)),
		ContractType: firstSet(c.classifier.Classify(raw.Type).ContractType, firstSet(fromTitle.ContractType, fromText.ContractType)),
		WorkModel:    firstSet(fromTitle.WorkModel, fromText.WorkModel),
	}
}

func (c *ExtractionChain) pickArea(fromCategory, fromTitle, fromText domain.Area) domain.Area {
	for _, area := range []domain.Area{fromCategory, fromTitle, fromText} {
		if area != "" && !c.classifier.isFallbackArea(area) {
			return area
		}
	}
	return firstSet(fromCategory, firstSet(fromTitle, fromText))
}

func firstSet[T comparable](preferred, fallback T) T {
	var zero T
	if preferred != zero {
		return preferred
	}
	return fallback
}

func shortenSummary(body string) string {
	text := collapseSpaces(body)
	if utf16Units(text) <= domain.MaxSummaryLength {
		return text
	}
	room := domain.MaxSummaryLength - utf16Units(summaryEllipsis)
	kept := ""
	for _, word := range strings.Fields(text) {
		next := word
		if kept != "" {
			next = kept + " " + word
		}
		if utf16Units(next) > room {
			break
		}
		kept = next
	}
	return kept + summaryEllipsis
}

func utf16Units(s string) int { return len(utf16.Encode([]rune(s))) }

func chainLocation(raw RawJob, workModel domain.WorkModel) domain.Location {
	text := strings.TrimSpace(raw.Location)
	if workModel == domain.WorkModelRemote {
		if scope, ok := ExtractRemoteScope(text); ok {
			return domain.RemoteLocation(scope)
		}
		if country, err := domain.NewCountry(strings.ToUpper(strings.TrimSpace(raw.Country))); err == nil {
			if scope, err := domain.CountriesScope(country); err == nil {
				return domain.RemoteLocation(scope)
			}
		}
		return domain.Location{}
	}
	if text == "" {
		return domain.Location{}
	}
	if country, ok := ExtractCountry(text); ok {
		return domain.CountryLocation(country)
	}
	return domain.Location{}
}

func chainSalary(raw RawJob) domain.Salary {
	given := []string{raw.SalaryMin, raw.SalaryMax, raw.SalaryCurrency, raw.SalaryPeriod}
	if slices.ContainsFunc(given, func(field string) bool { return strings.TrimSpace(field) != "" }) {
		return salaryFromFields(raw)
	}
	return salaryFromText(raw)
}

func salaryFromText(raw RawJob) domain.Salary {
	for _, text := range []string{raw.Title, raw.Body} {
		if salary, ok := ParseSalary(text); ok {
			return salary
		}
	}
	return domain.Salary{}
}

func salaryFromFields(raw RawJob) domain.Salary {
	lower, upper := strings.TrimSpace(raw.SalaryMin), strings.TrimSpace(raw.SalaryMax)
	if lower == "" {
		lower = upper
	}
	if upper == "" {
		upper = lower
	}
	currency, err := domain.NewCurrency(raw.SalaryCurrency)
	if err != nil {
		return domain.Salary{}
	}
	low, ok := salaryAmount(lower, currency)
	if !ok {
		return domain.Salary{}
	}
	high, ok := salaryAmount(upper, currency)
	if !ok {
		return domain.Salary{}
	}
	salary, err := domain.NewOptionalSalary(low, high, domain.Period(raw.SalaryPeriod))
	if err != nil {
		return domain.Salary{}
	}
	return salary
}

func salaryAmount(figure string, currency domain.Currency) (domain.Money, bool) {
	whole, fraction, hasPoint := strings.Cut(figure, ".")
	digits := whole + fraction
	if whole == "" || hasPoint && fraction == "" ||
		len(digits) > maxSalaryDigits || strings.ContainsFunc(digits, func(r rune) bool { return !isASCIIDigit(r) }) {
		return domain.Money{}, false
	}
	value, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return domain.Money{}, false
	}
	minor, ok := shiftDecimal(value, currency.Exponent()-len(fraction))
	if !ok {
		return domain.Money{}, false
	}
	money, err := domain.NewMoney(minor, currency)
	return money, err == nil
}

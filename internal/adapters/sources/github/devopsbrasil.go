package github

import (
	"fmt"
	"strings"
	"unicode"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type DevOpsBrasilExtractor struct {
	stack      *app.StackDetector
	classifier *app.Classifier
}

func NewDevOpsBrasilExtractor(stack *app.StackDetector, classifier *app.Classifier) (*DevOpsBrasilExtractor, error) {
	if stack == nil || classifier == nil {
		return nil, fmt.Errorf("%w: stack detector and classifier are required", ErrInvalidExtractorConfig)
	}
	return &DevOpsBrasilExtractor{stack: stack, classifier: classifier}, nil
}

func (e *DevOpsBrasilExtractor) Extract(raw app.RawJob) (app.Candidate, error) {
	sections, ok := parseSections(raw.Body, matchDevOpsBrasilHeading)
	if !ok {
		return app.Candidate{}, nil
	}

	cleanedTitle := collapseSpaces(scrubContactData(raw.Title))
	parsed := parseBracketedTitle(e.classifier, cleanedTitle)
	labels := classifyLabels(e.classifier, raw.Labels)

	role := resolveDevOpsRole(sections, parsed)
	company := firstSet(collapseSpaces(sections[sectionCompany]), parsed.company)

	workModel := resolveWorkModel(e.classifier, labels, parsed,
		sections[sectionWorkModel], role, parsed.leadingTag, sections[sectionLocation])
	contractType := resolveContractType(e.classifier, labels, parsed, sections[sectionContract], role)
	level := resolveLevel(e.classifier, labels, parsed, sections[sectionLevel], role)

	stackText := strings.Join(raw.Labels, " , ") + "\n" + role + "\n" +
		sections[sectionStack] + "\n" + sections[sectionDescription] + "\n" + sections[sectionRequirements]
	stack := e.stack.Detect(stackText)

	area := e.resolveArea(role, parsed.leadingTag, labels, sections[sectionDescription])

	summary := app.ShortenSummary(firstSectionText(sections, sectionDescription, sectionRequirements, sectionStack))
	location := resolveDevOpsBrasilLocation(sections[sectionLocation], raw.Labels, workModel)
	salary := parseDevOpsBrasilSalary(sections[sectionSalary], sections[sectionCurrency])
	applyLink := firstSet(extractApplyLink(sections[sectionApply]), extractApplyLink(sections[sectionJobLink]))
	language := detectPostingLanguage(role, sections,
		sectionDescription, sectionRequirements, sectionBenefits, sectionStack,
		sectionLocation, sectionContract, sectionSalary, sectionApply)

	return app.Candidate{
		JobCandidate: domain.JobCandidate{
			Title:          role,
			Company:        company,
			SourceName:     raw.SourceName,
			SourceURL:      raw.SourceURL,
			ApplyLink:      applyLink,
			Summary:        summary,
			ContractType:   contractType,
			WorkModel:      workModel,
			Area:           area,
			Level:          level,
			Salary:         salary,
			Location:       location,
			Language:       language,
			StackLanguages: stack.Languages,
			PublishedAt:    raw.PublishedAt,
		},
		Frameworks: stack.Frameworks,
	}, nil
}

func resolveDevOpsRole(sections map[sectionKey]string, parsed titleDetails) string {
	if role := collapseSpaces(sections[sectionRole]); role != "" {
		return role
	}
	if company := collapseSpaces(sections[sectionCompany]); company != "" &&
		parsed.leadingTag != "" &&
		strings.HasPrefix(parsed.role, company) {
		return parsed.leadingTag
	}
	return parsed.role
}

func (e *DevOpsBrasilExtractor) resolveArea(
	role string,
	titleTag string,
	labels labelClassification,
	description string,
) domain.Area {
	roleArea := e.classifier.ClassifyTitleArea(role)
	if roleArea != "" && roleArea != domain.AreaSoftwareEngineer {
		return roleArea
	}
	if titleTag != "" && titleTag != role {
		titleArea := e.classifier.ClassifyTitleArea(titleTag)
		if titleArea != "" && titleArea != domain.AreaSoftwareEngineer {
			return titleArea
		}
	}
	if labels.area != "" {
		return labels.area
	}
	if roleArea == domain.AreaSoftwareEngineer {
		return domain.AreaSoftwareEngineer
	}
	if !labels.areaConflict && labels.areaFallback == domain.AreaSoftwareEngineer {
		return domain.AreaSoftwareEngineer
	}
	if description != "" {
		return e.classifier.ClassifyBodyArea(description)
	}
	return ""
}

func matchDevOpsBrasilHeading(heading string) (sectionKey, bool, bool) {
	key, known := devOpsBrasilHeadingKey(heading)
	return key, known && key != sectionLabels, false
}

func devOpsBrasilHeadingKey(heading string) (sectionKey, bool) {
	switch heading {
	case "cargo", "cargo/posicao", "posicao", "vaga":
		return sectionRole, true
	case "empresa", "empresa contratante", "nome da empresa":
		return sectionCompany, true
	case "nivel de experiencia", "nivel", "senioridade":
		return sectionLevel, true
	case "modalidade de trabalho", "modalidade", "modelo de trabalho", "formato de trabalho", "alocacao":
		return sectionWorkModel, true
	case "localizacao", "local", "local de trabalho", "onde":
		return sectionLocation, true
	case "tipo de contratacao", "contratacao", "regime de contratacao", "regime", "forma de contratacao":
		return sectionContract, true
	case "moeda", "tipo de moeda":
		return sectionCurrency, true
	case "faixa salarial", "salario", "remuneracao", "pretensao salarial", "valor":
		return sectionSalary, true
	case "descricao da vaga", "descricao", "sobre a vaga", "atividades", "responsabilidades", "o que voce vai fazer":
		return sectionDescription, true
	case "requisitos tecnicos", "requisitos", "diferenciais", "desejavel", "qualificacoes":
		return sectionRequirements, true
	case "beneficios":
		return sectionBenefits, true
	case "stack/tecnologias", "stack", "tecnologias", "tecnologias utilizadas":
		return sectionStack, true
	case "como se candidatar", "candidatura", "inscricao", "como aplicar":
		return sectionApply, true
	case "link da vaga (opcional)", "link da vaga", "link":
		return sectionJobLink, true
	case "labels", "etiquetas", "tags":
		return sectionLabels, true
	}
	return "", false
}

func resolveDevOpsBrasilLocation(locationText string, labels []string, workModel domain.WorkModel) domain.Location {
	if loc := resolveBrazilianOrRemoteLocation(locationText, workModel); !loc.IsZero() {
		return loc
	}
	if isExplicitForeignRegion(locationText) {
		return domain.Location{}
	}
	if hasBrazilianLocationLabel(labels) {
		if workModel == domain.WorkModelRemote {
			return brazilRemoteLocation()
		}
		return brazilCountryLocation()
	}
	return domain.Location{}
}

func isExplicitForeignRegion(locationText string) bool {
	folded := foldAccentsASCII(strings.ToLower(locationText))
	for _, region := range []string{
		"europa", "europe", "european union", "uniao europeia",
		"emea", "apac",
		"asia", "africa", "oceania", "north america", "america do norte",
	} {
		if containsPhrase(folded, region) {
			return true
		}
	}
	return false
}

func hasBrazilianLocationLabel(labels []string) bool {
	for _, label := range labels {
		trimmed := strings.TrimSpace(label)
		if strings.EqualFold(trimmed, "Brasil") || strings.EqualFold(trimmed, "Brazil") {
			return true
		}
		if trimmed == strings.ToUpper(trimmed) && isBrazilianUFCode(trimmed) {
			return true
		}
	}
	return false
}

func parseDevOpsBrasilSalary(salarySection, currencySection string) domain.Salary {
	if salarySection == "" {
		return domain.Salary{}
	}
	if salary := parsePortugueseSalary(salarySection); salary.Kind() != domain.SalaryNone {
		return salary
	}
	currencyCode := parseCurrencyField(currencySection)
	if currencyCode == "" {
		return domain.Salary{}
	}
	if salary, ok := parseSalaryWithFallbackCurrency(salarySection, currencyCode); ok {
		return salary
	}
	for _, line := range strings.Split(salarySection, "\n") {
		if salary, ok := parseSalaryWithFallbackCurrency(line, currencyCode); ok {
			return salary
		}
	}
	return domain.Salary{}
}

func parseCurrencyField(section string) string {
	trimmed := strings.TrimSpace(section)
	if trimmed == "" {
		return ""
	}
	if code, ok := currencyCodeToken(trimmed); ok {
		return code
	}
	for _, token := range strings.FieldsFunc(trimmed, func(r rune) bool {
		return !unicode.IsLetter(r) && r != '$' && r != '\u20ac' && r != '\u00a3'
	}) {
		if code, ok := currencyCodeToken(token); ok {
			return code
		}
	}
	return ""
}

func currencyCodeToken(token string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "r$":
		return "BRL", true
	case "us$", "$":
		return "USD", true
	case "\u20ac":
		return "EUR", true
	case "\u00a3":
		return "GBP", true
	}
	upper := strings.ToUpper(strings.TrimSpace(token))
	if len([]rune(upper)) == 3 {
		if c, err := domain.NewCurrency(upper); err == nil {
			return c.Code(), true
		}
	}
	return "", false
}

func parseSalaryWithFallbackCurrency(text, currencyCode string) (domain.Salary, bool) {
	normalized, ok := normalizeSalaryPeriod(text)
	if !ok || hasExplicitCurrencyMarker(text) {
		return domain.Salary{}, false
	}
	withCurrency, ok := insertCurrencyBeforeFirstDigit(normalized, currencyCode)
	if !ok {
		return domain.Salary{}, false
	}
	return app.ParseSalary(withCurrency)
}

func hasExplicitCurrencyMarker(text string) bool {
	if strings.ContainsAny(text, "$\u20ac\u00a3") {
		return true
	}
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if len([]rune(word)) == 3 && word == strings.ToUpper(word) {
			if currency, err := domain.NewCurrency(word); err == nil && currency.Code() != "" {
				return true
			}
		}
	}
	return false
}

func insertCurrencyBeforeFirstDigit(text, currencyCode string) (string, bool) {
	idx := strings.IndexFunc(text, func(r rune) bool { return r >= '0' && r <= '9' })
	if idx < 0 {
		return "", false
	}
	return text[:idx] + currencyCode + " " + text[idx:], true
}

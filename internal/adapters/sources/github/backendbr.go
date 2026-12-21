package github

import (
	"fmt"
	"slices"
	"strings"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type BackendBRExtractor struct {
	stack      *app.StackDetector
	classifier *app.Classifier
}

func NewBackendBRExtractor(stack *app.StackDetector, classifier *app.Classifier) (*BackendBRExtractor, error) {
	if stack == nil || classifier == nil {
		return nil, fmt.Errorf("%w: stack detector and classifier are required", ErrInvalidExtractorConfig)
	}
	return &BackendBRExtractor{stack: stack, classifier: classifier}, nil
}

func (e *BackendBRExtractor) Extract(raw app.RawJob) (app.Candidate, error) {
	sections, ok := parseSections(raw.Body, matchBackendBRHeading)
	if !ok {
		return app.Candidate{}, nil
	}

	cleanedTitle := collapseSpaces(scrubContactData(raw.Title))
	parsed := parseBracketedTitle(e.classifier, cleanedTitle)
	labels := classifyLabels(e.classifier, raw.Labels)

	workModel := resolveWorkModel(e.classifier, labels, parsed, sections[sectionWorkModel], parsed.role, sections[sectionLocation])
	contractType := resolveContractType(e.classifier, labels, parsed, sections[sectionContract], parsed.role)
	level := resolveLevel(e.classifier, labels, parsed, sections[sectionLevel], parsed.role)

	stackText := strings.Join(raw.Labels, " , ") + "\n" + parsed.role + "\n" +
		sections[sectionDescription] + "\n" + sections[sectionRequirements]
	stack := e.stack.Detect(stackText)

	area := e.resolveArea(parsed.role, raw.Labels, labels, stack, sections[sectionDescription])

	summary := shortenSummary(firstSectionText(sections, sectionDescription, sectionRequirements, sectionCompanyDesc))
	location := resolveBrazilianOrRemoteLocation(sections[sectionLocation], workModel)
	salary := parsePortugueseSalary(sections[sectionSalary])
	applyLink := extractApplyLink(sections[sectionApply])
	language := detectPostingLanguage(parsed.role, sections,
		sectionDescription, sectionCompanyDesc, sectionRequirements,
		sectionBenefits, sectionLocation, sectionContract, sectionSalary, sectionApply)

	return app.Candidate{
		JobCandidate: domain.JobCandidate{
			Title:          parsed.role,
			Company:        parsed.company,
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

func (e *BackendBRExtractor) resolveArea(
	role string,
	rawLabels []string,
	labels labelClassification,
	stack app.Stack,
	description string,
) domain.Area {
	roleArea := e.classifier.Classify(role).Area
	roleSpecific := roleArea != "" && roleArea != domain.AreaSoftwareEngineer
	labelSpecific := labels.area != ""

	switch {
	case roleSpecific && labelSpecific && roleArea != labels.area:
		return ""
	case roleSpecific:
		return roleArea
	case labelSpecific:
		return labels.area
	case labels.areaConflict:
		return ""
	case roleArea == domain.AreaSoftwareEngineer:
		return domain.AreaSoftwareEngineer
	case labels.areaFallback == domain.AreaSoftwareEngineer:
		return domain.AreaSoftwareEngineer
	}

	if inferred := inferAreaFromStackLabels(rawLabels, stack); inferred != "" {
		return inferred
	}
	if description != "" {
		return e.classifier.Classify(description).Area
	}
	return ""
}

func inferAreaFromStackLabels(rawLabels []string, stack app.Stack) domain.Area {
	backend, frontend, mobile := false, false, false
	for _, label := range rawLabels {
		switch foldAccentsASCII(strings.ToLower(strings.TrimSpace(label))) {
		case "react", "reactjs", "react.js", "angular", "angularjs", "vue", "vuejs", "vue.js",
			"next", "nextjs", "next.js", "nuxt", "nuxtjs", "nuxt.js", "svelte", "tailwind",
			"tailwindcss", "html", "css", "sass", "scss", "redux":
			frontend = true
		case "flutter", "android", "ios", "swift", "react native", "react-native", "kotlin multiplatform":
			mobile = true
		case "node", "nodejs", "node.js", "nest", "nestjs", "nest.js", "spring", "spring boot",
			"django", "flask", "fastapi", "rails", "ruby on rails", "laravel", "symfony",
			".net", "dotnet", "asp.net", "aspnet", "postgres", "postgresql", "mysql",
			"mongodb", "redis", "kafka", "rabbitmq", "graphql", "microservicos", "microservices",
			"api", "apis", "rest":
			backend = true
		}
	}
	for _, lang := range stack.Languages {
		switch lang {
		case domain.LanguageGo, domain.LanguageJava, domain.LanguageRust,
			domain.LanguageElixir, domain.LanguageCSharp, domain.LanguagePHP,
			domain.LanguageRuby, domain.LanguagePython, domain.LanguageSQL,
			domain.LanguageKotlin, domain.LanguageC, domain.LanguageCPP:
			backend = true
		}
	}
	if slices.Contains(stack.Frameworks, domain.FrameworkNestJS) {
		backend = true
	}
	switch {
	case mobile && !backend && !frontend:
		return domain.AreaMobile
	case backend && frontend:
		return domain.AreaFullstack
	case backend:
		return domain.AreaBackend
	case frontend:
		return domain.AreaFrontend
	default:
		return ""
	}
}

func matchBackendBRHeading(heading string) (sectionKey, bool, bool) {
	if isEnglishFormHeading(heading) {
		return "", false, true
	}
	key, known := portugueseHeadingKey(heading)
	return key, known && key != sectionLabels, false
}

func isEnglishFormHeading(heading string) bool {
	switch heading {
	case "work model", "contract type", "location", "salary range", "salary",
		"job description", "description", "how to apply", "apply",
		"about the company", "company", "about us", "requirements",
		"nice to have", "benefits", "level", "seniority":
		return true
	}
	return false
}

func portugueseHeadingKey(heading string) (sectionKey, bool) {
	switch heading {
	case "nossa empresa", "empresa", "sobre a empresa":
		return sectionCompanyDesc, true
	case "descricao da vaga", "descricao", "sobre a vaga", "atividades", "responsabilidades", "o que voce vai fazer":
		return sectionDescription, true
	case "local", "localizacao", "local de trabalho", "onde":
		return sectionLocation, true
	case "requisitos", "diferenciais", "desejavel", "qualificacoes":
		return sectionRequirements, true
	case "beneficios":
		return sectionBenefits, true
	case "contratacao", "regime de contratacao", "tipo de contratacao", "regime", "forma de contratacao":
		return sectionContract, true
	case "salario", "remuneracao", "faixa salarial", "pretensao salarial", "valor":
		return sectionSalary, true
	case "como se candidatar", "candidatura", "inscricao", "como aplicar":
		return sectionApply, true
	case "nivel", "senioridade":
		return sectionLevel, true
	case "alocacao", "modelo de trabalho", "formato de trabalho":
		return sectionWorkModel, true
	case "labels", "etiquetas", "tags":
		return sectionLabels, true
	}
	return "", false
}

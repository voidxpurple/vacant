package github

import (
	"fmt"
	"strings"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type FrontendBRExtractor struct {
	stack      *app.StackDetector
	classifier *app.Classifier
}

func NewFrontendBRExtractor(stack *app.StackDetector, classifier *app.Classifier) (*FrontendBRExtractor, error) {
	if stack == nil || classifier == nil {
		return nil, fmt.Errorf("%w: stack detector and classifier are required", ErrInvalidExtractorConfig)
	}
	return &FrontendBRExtractor{stack: stack, classifier: classifier}, nil
}

func (e *FrontendBRExtractor) Extract(raw app.RawJob) (app.Candidate, error) {
	sections, ok := parseSections(raw.Body, matchFrontendBRHeading)
	if !ok {
		return app.Candidate{}, nil
	}

	parsed := parseBracketedTitle(e.classifier, collapseSpaces(scrubContactData(raw.Title)))
	labels := classifyLabels(e.classifier, translateFrontendBRLabels(raw.Labels))
	workModel := resolveWorkModel(e.classifier, labels, parsed,
		sections[sectionWorkModel], parsed.role, sections[sectionLocation])

	stack := e.stack.Detect(strings.Join([]string{
		strings.Join(raw.Labels, " , "), parsed.role, sections[sectionDescription], sections[sectionRequirements],
	}, "\n"))

	return app.Candidate{
		JobCandidate: domain.JobCandidate{
			Title:        parsed.role,
			Company:      parsed.company,
			SourceName:   raw.SourceName,
			SourceURL:    raw.SourceURL,
			ApplyLink:    extractApplyLink(sections[sectionApply]),
			Summary:      app.ShortenSummary(firstSectionText(sections, sectionDescription, sectionRequirements, sectionCompanyDesc)),
			ContractType: resolveContractType(e.classifier, labels, parsed, sections[sectionContract], parsed.role),
			WorkModel:    workModel,
			Area:         resolveAreaWithoutStack(e.classifier, parsed.role, parsed.leadingTag, labels, sections[sectionDescription]),
			Level:        resolveLevel(e.classifier, labels, parsed, sections[sectionLevel], parsed.role),
			Salary:       parsePortugueseSalary(sections[sectionSalary]),
			Location:     resolveFrontendBRLocation(sections[sectionLocation], parsed.leadingTag, workModel),
			Language: detectPostingLanguage(parsed.role, sections,
				sectionDescription, sectionCompanyDesc, sectionRequirements,
				sectionBenefits, sectionLocation, sectionContract, sectionSalary, sectionApply),
			StackLanguages: stack.Languages,
			PublishedAt:    raw.PublishedAt,
		},
		Frameworks: stack.Frameworks,
	}, nil
}

func matchFrontendBRHeading(heading string) (sectionKey, bool, bool) {
	key, known := portugueseHeadingKey(heading)
	return key, known && key != sectionLabels, false
}

func translateFrontendBRLabels(labels []string) []string {
	translated := make([]string, 0, len(labels))
	for _, label := range labels {
		switch strings.ToLower(strings.TrimSpace(label)) {
		case "alocado":
			label = "Presencial"
		case "freela":
			label = "Freelancer"
		}
		translated = append(translated, label)
	}
	return translated
}

func resolveFrontendBRLocation(section, titlePlace string, workModel domain.WorkModel) domain.Location {
	if location := resolveBrazilianOrRemoteLocation(section, workModel); !location.IsZero() {
		return location
	}
	return resolveBrazilianOrRemoteLocation(titlePlace, workModel)
}

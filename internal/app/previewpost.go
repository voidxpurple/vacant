package app

import (
	"fmt"
	"time"

	"vacant/internal/domain"
)

type PreviewPost struct {
	renderer PostRenderer
}

func NewPreviewPost(renderer PostRenderer) *PreviewPost {
	return &PreviewPost{renderer: renderer}
}

func (p *PreviewPost) Run() (Post, error) {
	job, err := sampleJob()
	if err != nil {
		return Post{}, fmt.Errorf("build the sample job: %w", err)
	}
	post, err := p.renderer.Render(job, domain.LanguageEvaluation{})
	if err != nil {
		return Post{}, fmt.Errorf("render the sample job: %w", err)
	}
	return post, nil
}

func sampleJob() (domain.Job, error) {
	currency, err := domain.NewCurrency("BRL")
	if err != nil {
		return domain.Job{}, fmt.Errorf("currency: %w", err)
	}
	amount, err := domain.NewMoney(900000, currency)
	if err != nil {
		return domain.Job{}, fmt.Errorf("salary amount: %w", err)
	}
	salary, err := domain.NewFixedSalary(amount, domain.PeriodMonth)
	if err != nil {
		return domain.Job{}, fmt.Errorf("salary: %w", err)
	}
	country, err := domain.NewCountry("BR")
	if err != nil {
		return domain.Job{}, fmt.Errorf("country: %w", err)
	}
	language, err := domain.NewContentLanguage("pt-BR")
	if err != nil {
		return domain.Job{}, fmt.Errorf("language: %w", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          "Backend Developer",
		Company:        "Acme",
		SourceName:     "sample",
		SourceURL:      "https://jobs.example/sample",
		ApplyLink:      "https://jobs.example/sample/apply",
		Summary:        "Build and run the payments API.",
		ContractType:   domain.ContractCLT,
		WorkModel:      domain.WorkModelRemote,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         salary,
		Country:        country,
		Language:       language,
		StackLanguages: []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageGo},
		PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		return domain.Job{}, fmt.Errorf("job: %w", err)
	}
	return job, nil
}

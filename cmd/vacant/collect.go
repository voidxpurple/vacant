package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/github"
	"vacant/internal/adapters/sources/himalayas"
	"vacant/internal/adapters/sources/jobicy"
	"vacant/internal/adapters/sources/lever"
	"vacant/internal/adapters/sources/weworkremotely"
	"vacant/internal/app"
	"vacant/internal/domain"
)

type sourceKit struct {
	Source  app.JobSource
	Extract app.Extractor
	Policy  domain.LanguagePolicy
}

type sourceEntry struct {
	Name    string
	Label   string
	Enabled bool
	Open    func(*etiquette.Client) (sourceKit, error)
}

var errNoExtractor = errors.New("source has no extractor")

const (
	githubBaseURL         = "https://api.github.com"
	jobicyBaseURL         = "https://jobicy.com"
	himalayasBaseURL      = "https://himalayas.app"
	weWorkRemotelyBaseURL = "https://weworkremotely.com"
	leverCompaniesPath    = "config/lever-companies.yaml"
	classifierAliasesPath = "specs/003-job-model/contracts/aliases.yaml"
	languagePolicyPath    = "specs/003-job-model/contracts/language-policy.yaml"
)

func approvedSources() []sourceEntry {
	return []sourceEntry{
		{Name: "github:backend-br/vagas", Label: "Back-End Brasil (GitHub)", Enabled: true, Open: openBackendBR},
		{Name: "github:DevOps-Brasil/Vagas", Label: "DevOps Brasil (GitHub)", Enabled: true, Open: openDevOpsBrasil},
		{Name: "github:frontendbr/vagas", Label: "Front-end Brasil (GitHub)", Enabled: true, Open: openFrontendBR},
		{Name: "jobicy", Label: "Jobicy", Enabled: true, Open: openJobicy},
		{Name: "himalayas", Label: "Himalayas", Enabled: true, Open: openHimalayas},
		{Name: "weworkremotely", Label: "We Work Remotely", Enabled: true, Open: openWeWorkRemotely},
		{Name: "lever", Label: "Lever", Enabled: true, Open: openLever},
	}
}

func sourceOptions(entries []sourceEntry) []app.SourceOption {
	options := make([]app.SourceOption, len(entries))
	for i, entry := range entries {
		options[i] = app.SourceOption{Name: entry.Name, Label: entry.Label}
	}
	return options
}

func newSourceClient(clock app.Clock, sleep scheduler.Sleep) *etiquette.Client {
	return etiquette.NewClient(etiquette.DefaultClientConfig(version), clock, etiquette.Sleep(sleep))
}

func openBackendBR(client *etiquette.Client) (sourceKit, error) {
	return openBackendBRFrom(client, githubBaseURL, classifierAliasesPath, languagePolicyPath, systemClock{})
}

func openBackendBRFrom(
	client *etiquette.Client,
	baseURL string,
	aliasesPath string,
	policyPath string,
	clock app.Clock,
) (sourceKit, error) {
	return openGitHubFrom(
		client, baseURL, "backend-br", "vagas", aliasesPath, policyPath, clock,
		func(stack *app.StackDetector, classifier *app.Classifier) (app.Extractor, error) {
			extractor, err := github.NewBackendBRExtractor(stack, classifier)
			if err != nil {
				return nil, fmt.Errorf("backend-br extractor: %w", err)
			}
			return extractor.Extract, nil
		},
	)
}

func openDevOpsBrasil(client *etiquette.Client) (sourceKit, error) {
	return openDevOpsBrasilFrom(client, githubBaseURL, classifierAliasesPath, languagePolicyPath, systemClock{})
}

func openDevOpsBrasilFrom(
	client *etiquette.Client,
	baseURL string,
	aliasesPath string,
	policyPath string,
	clock app.Clock,
) (sourceKit, error) {
	return openGitHubFrom(
		client, baseURL, "DevOps-Brasil", "Vagas", aliasesPath, policyPath, clock,
		func(stack *app.StackDetector, classifier *app.Classifier) (app.Extractor, error) {
			extractor, err := github.NewDevOpsBrasilExtractor(stack, classifier)
			if err != nil {
				return nil, fmt.Errorf("devops-brasil extractor: %w", err)
			}
			return extractor.Extract, nil
		},
	)
}

func openFrontendBR(client *etiquette.Client) (sourceKit, error) {
	return openFrontendBRFrom(client, githubBaseURL, classifierAliasesPath, languagePolicyPath, systemClock{})
}

func openFrontendBRFrom(
	client *etiquette.Client,
	baseURL string,
	aliasesPath string,
	policyPath string,
	clock app.Clock,
) (sourceKit, error) {
	return openGitHubFrom(
		client, baseURL, "frontendbr", "vagas", aliasesPath, policyPath, clock,
		func(stack *app.StackDetector, classifier *app.Classifier) (app.Extractor, error) {
			extractor, err := github.NewFrontendBRExtractor(stack, classifier)
			if err != nil {
				return nil, fmt.Errorf("frontendbr extractor: %w", err)
			}
			return extractor.Extract, nil
		},
	)
}

func loadExtractorKit(
	name string,
	aliasesPath string,
	policyPath string,
) (*app.StackDetector, *app.Classifier, domain.LanguagePolicy, error) {
	ctx := context.Background()
	stackAliases, err := config.LoadStackAliases(ctx, aliasesPath)
	if err != nil {
		return nil, nil, domain.LanguagePolicy{}, fmt.Errorf("%s stack aliases: %w", name, err)
	}
	stack, err := app.NewStackDetector(stackAliases)
	if err != nil {
		return nil, nil, domain.LanguagePolicy{}, fmt.Errorf("%s stack detector: %w", name, err)
	}
	classifierAliases, err := config.LoadClassifierAliases(ctx, aliasesPath)
	if err != nil {
		return nil, nil, domain.LanguagePolicy{}, fmt.Errorf("%s classifier aliases: %w", name, err)
	}
	classifier, err := app.NewClassifier(classifierAliases)
	if err != nil {
		return nil, nil, domain.LanguagePolicy{}, fmt.Errorf("%s classifier: %w", name, err)
	}
	policy, err := config.LoadLanguagePolicy(ctx, policyPath)
	if err != nil {
		return nil, nil, domain.LanguagePolicy{}, fmt.Errorf("%s language policy: %w", name, err)
	}
	return stack, classifier, policy, nil
}

func openGitHubFrom(
	client *etiquette.Client,
	baseURL string,
	owner string,
	repo string,
	aliasesPath string,
	policyPath string,
	clock app.Clock,
	buildExtractor func(*app.StackDetector, *app.Classifier) (app.Extractor, error),
) (sourceKit, error) {
	stack, classifier, policy, err := loadExtractorKit(owner+"/"+repo, aliasesPath, policyPath)
	if err != nil {
		return sourceKit{}, err
	}
	source, err := github.NewSource(client, github.Config{
		BaseURL: baseURL,
		Owner:   owner,
		Repo:    repo,
		Clock:   clock,
	})
	if err != nil {
		return sourceKit{}, fmt.Errorf("%s/%s source: %w", owner, repo, err)
	}
	extract, err := buildExtractor(stack, classifier)
	if err != nil {
		return sourceKit{}, err
	}
	return sourceKit{
		Source:  source,
		Extract: extract,
		Policy:  policy,
	}, nil
}

func openLever(client *etiquette.Client) (sourceKit, error) {
	return openLeverFrom(client, "", "", leverCompaniesPath, classifierAliasesPath, languagePolicyPath, systemClock{})
}

func openLeverFrom(
	client *etiquette.Client,
	globalBaseURL string,
	euBaseURL string,
	companiesPath string,
	aliasesPath string,
	policyPath string,
	clock app.Clock,
) (sourceKit, error) {
	ctx := context.Background()
	companies, err := lever.LoadCompanies(ctx, companiesPath)
	if err != nil {
		return sourceKit{}, fmt.Errorf("lever companies: %w", err)
	}
	stack, classifier, policy, err := loadExtractorKit("lever", aliasesPath, policyPath)
	if err != nil {
		return sourceKit{}, err
	}
	source, err := lever.NewSource(client, lever.Config{
		Companies:     companies,
		Classifier:    classifier,
		Clock:         clock,
		GlobalBaseURL: globalBaseURL,
		EUBaseURL:     euBaseURL,
	})
	if err != nil {
		return sourceKit{}, fmt.Errorf("lever source: %w", err)
	}
	chain := app.NewExtractionChain(stack, classifier)
	return sourceKit{
		Source:  source,
		Extract: chain.Extract,
		Policy:  policy,
	}, nil
}

func openWeWorkRemotely(client *etiquette.Client) (sourceKit, error) {
	return openWeWorkRemotelyFrom(client, weWorkRemotelyBaseURL, classifierAliasesPath, languagePolicyPath)
}

func openWeWorkRemotelyFrom(
	client *etiquette.Client,
	baseURL string,
	aliasesPath string,
	policyPath string,
) (sourceKit, error) {
	return openChainSource("weworkremotely", aliasesPath, policyPath, func() (app.JobSource, error) {
		return weworkremotely.NewSource(client, weworkremotely.Config{BaseURL: baseURL})
	})
}

func openChainSource(
	name string,
	aliasesPath string,
	policyPath string,
	buildSource func() (app.JobSource, error),
) (sourceKit, error) {
	stack, classifier, policy, err := loadExtractorKit(name, aliasesPath, policyPath)
	if err != nil {
		return sourceKit{}, err
	}
	source, err := buildSource()
	if err != nil {
		return sourceKit{}, fmt.Errorf("%s source: %w", name, err)
	}
	chain := app.NewExtractionChain(stack, classifier)
	return sourceKit{
		Source:  source,
		Extract: chain.Extract,
		Policy:  policy,
	}, nil
}

func openHimalayas(client *etiquette.Client) (sourceKit, error) {
	return openHimalayasFrom(client, himalayasBaseURL, classifierAliasesPath, languagePolicyPath, systemClock{})
}

func openHimalayasFrom(
	client *etiquette.Client,
	baseURL string,
	aliasesPath string,
	policyPath string,
	clock app.Clock,
) (sourceKit, error) {
	return openChainSource("himalayas", aliasesPath, policyPath, func() (app.JobSource, error) {
		return himalayas.NewSource(client, himalayas.Config{BaseURL: baseURL, Clock: clock})
	})
}

func openJobicy(client *etiquette.Client) (sourceKit, error) {
	return openJobicyFrom(client, jobicyBaseURL, classifierAliasesPath, languagePolicyPath, systemClock{})
}

func openJobicyFrom(
	client *etiquette.Client,
	baseURL string,
	aliasesPath string,
	policyPath string,
	clock app.Clock,
) (sourceKit, error) {
	return openChainSource("jobicy", aliasesPath, policyPath, func() (app.JobSource, error) {
		return jobicy.NewSource(client, jobicy.Config{BaseURL: baseURL, Clock: clock})
	})
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

type collectionDeps struct {
	Setup      app.SetupReader
	Bundles    map[string]app.Messages
	Repository app.JobRepository
	Publisher  app.Publisher
	Entries    []sourceEntry
	Clock      app.Clock
	Sleep      scheduler.Sleep
	Random     scheduler.Random
	LastRuns   app.LastRunStore
	Log        *slog.Logger

	GonePoster          app.GonePoster
	GoneAfterMissedRuns int
	DMNotifier          app.DMNotifier
	ResultLog           app.ResultLogWriter
	OnRun               func(context.Context, app.CollectReport)
}

func newGoneJobs(deps collectionDeps) (*app.GoneJobs, error) {
	repository, ok := deps.Repository.(app.GoneRepository)
	if !ok || deps.GonePoster == nil {
		return nil, nil
	}
	gone, err := app.NewGoneJobs(repository, deps.GonePoster, deps.Clock, deps.GoneAfterMissedRuns, deps.Log)
	if err != nil {
		return nil, fmt.Errorf("gone jobs: %w", err)
	}
	return gone, nil
}

func startCollection(ctx context.Context, deps collectionDeps) error {
	record, found, err := deps.Setup.ReadSetup(ctx)
	if err != nil {
		return fmt.Errorf("read the setup record: %w", err)
	}
	if !found {
		deps.Log.InfoContext(ctx, "collection is off: /vacant setup is needed")
		return nil
	}
	if _, ok := deps.Bundles[record.Locale]; !ok {
		return fmt.Errorf("no message bundle for the locale %q", record.Locale)
	}
	renderers, err := app.RecordedPostRenderer(deps.Setup, deps.Bundles)
	if err != nil {
		return fmt.Errorf("start the collection: %w", err)
	}
	var publishOpts []app.PublishOption
	if deps.DMNotifier != nil {
		publishOpts = append(publishOpts, app.WithDMNotifier(deps.DMNotifier))
	}
	publish := app.NewPublishJob(renderers, deps.Repository, deps.Publisher, deps.Log, publishOpts...)

	gone, err := newGoneJobs(deps)
	if err != nil {
		return err
	}
	if gone == nil {
		deps.Log.InfoContext(ctx, "gone jobs are not handled")
	}

	var collectOpts []app.CollectOption
	if deps.ResultLog != nil {
		collectOpts = append(collectOpts, app.WithResultLog(deps.ResultLog, deps.Setup, deps.Bundles))
	}
	client := newSourceClient(deps.Clock, deps.Sleep)
	var sources []scheduler.Source
	for _, entry := range deps.Entries {
		if !entry.Enabled {
			continue
		}
		kit, err := entry.Open(client)
		if err != nil {
			return fmt.Errorf("open source %s: %w", entry.Name, err)
		}
		if kit.Extract == nil {
			return fmt.Errorf("open source %s: %w", entry.Name, errNoExtractor)
		}
		collect := app.NewCollectJobs(
			[]app.JobSource{kit.Source}, kit.Extract, kit.Policy, deps.Repository, publish, gone,
			deps.Clock, deps.Log, collectOpts...)
		sources = append(sources, scheduler.Source{Name: entry.Name, Run: collect.Run})
	}
	if len(sources) == 0 {
		deps.Log.InfoContext(ctx, "collection is off: no source is enabled")
		return nil
	}
	runner, err := scheduler.New(deps.Clock, deps.Sleep, deps.Random, deps.LastRuns, deps.Log, sources)
	if err != nil {
		return fmt.Errorf("scheduler: %w", err)
	}
	runner.Observe(func(name string, report app.CollectReport, err error) {
		logRun(ctx, deps.Log, name, report, err)
		if deps.OnRun != nil {
			deps.OnRun(ctx, report)
		}
	})
	if err := runner.Run(ctx); err != nil {
		return fmt.Errorf("collection: %w", err)
	}
	return nil
}

func logRun(ctx context.Context, log *slog.Logger, name string, report app.CollectReport, err error) {
	if err != nil {
		log.ErrorContext(ctx, "collection run failed", "source", name, "error", err)
	}
	for _, source := range report.Sources {
		counts := log.With(
			"source", source.Source, "fetched", source.Fetched, "published", source.Published, "listed", source.Listed,
			"duplicates", source.Duplicates, "rejected", source.Rejected)
		if source.Err != nil {
			counts.ErrorContext(ctx, "source failed", "error", source.Err)
		} else {
			counts.InfoContext(ctx, "source collected")
		}
		if source.PublishErr != nil {
			log.ErrorContext(ctx, "publish failed", "source", source.Source, "error", source.PublishErr)
		}
		if source.GoneErr != nil {
			log.WarnContext(ctx, "gone jobs failed", "source", source.Source, "error", source.GoneErr)
		}
	}
}

package lever

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/htmltext"
	"vacant/internal/app"
	"vacant/internal/domain"
)

const (
	sourceName         = "lever"
	defaultGlobalBase  = "https://api.lever.co"
	defaultEUBase      = "https://api.eu.lever.co"
	pageLimit          = 50
	MaxPagesPerCompany = 40
	maxRequestsPerRun  = 200
)

var (
	ErrBoardNotFound   = errors.New("lever board not found")
	ErrRateLimited     = errors.New("lever rate limit")
	ErrUnexpected      = errors.New("unexpected lever response")
	ErrMaxPagesReached = errors.New("lever maximum pages per company reached")
	ErrMaxRequests     = errors.New("lever maximum requests per run reached")
)

var (
	_ app.JobSource     = (*Source)(nil)
	_ app.CompanySource = (*Source)(nil)
	_ app.GoneDeclarer  = (*Source)(nil)
)

type Config struct {
	Companies     []Company
	Classifier    *app.Classifier
	Clock         app.Clock
	GlobalBaseURL string
	EUBaseURL     string
	OnDrop        func(url string, reason domain.RejectionReason)

	OnDropLocation func(location string, reason domain.RejectionReason)
}

type Source struct {
	client     *etiquette.Client
	clock      app.Clock
	classifier *app.Classifier
	companies  []Company
	globalBase string
	euBase     string
	onDrop     func(url string, reason domain.RejectionReason)

	onDropLocation func(location string, reason domain.RejectionReason)

	mu           sync.Mutex
	blockedUntil map[Instance]time.Time
	knownPages   map[string]int
}

type postingCategory struct {
	Commitment   string   `json:"commitment"`
	Department   string   `json:"department"`
	Location     string   `json:"location"`
	Team         string   `json:"team"`
	AllLocations []string `json:"allLocations"`
}

type salaryRange struct {
	Min      json.Number `json:"min"`
	Max      json.Number `json:"max"`
	Currency string      `json:"currency"`
	Interval string      `json:"interval"`
}

type postingFields struct {
	ID            string          `json:"id"`
	Text          string          `json:"text"`
	HostedURL     string          `json:"hostedUrl"`
	ApplyURL      string          `json:"applyUrl"`
	CreatedAt     int64           `json:"createdAt"`
	Categories    postingCategory `json:"categories"`
	WorkplaceType string          `json:"workplaceType"`
	Country       *string         `json:"country"`
	SalaryRange   *salaryRange    `json:"salaryRange"`
}

type postingList struct {
	Text    string `json:"text"`
	Content string `json:"content"`
}

type postingDescription struct {
	DescriptionPlain       string        `json:"descriptionPlain"`
	DescriptionBody        string        `json:"descriptionBody"`
	Lists                  []postingList `json:"lists"`
	SalaryDescriptionPlain string        `json:"salaryDescriptionPlain"`
	AdditionalPlain        string        `json:"additionalPlain"`
}

type pageResult struct {
	notModified bool
	items       []json.RawMessage
}

func NewSource(client *etiquette.Client, cfg Config) (*Source, error) {
	if client == nil || cfg.Clock == nil || cfg.Classifier == nil {
		return nil, fmt.Errorf("%w: client, clock and classifier are required", ErrInvalidConfig)
	}
	companies, err := validateCompanies(cfg.Companies)
	if err != nil {
		return nil, err
	}
	globalBase := strings.TrimRight(cfg.GlobalBaseURL, "/")
	if globalBase == "" {
		globalBase = defaultGlobalBase
	}
	euBase := strings.TrimRight(cfg.EUBaseURL, "/")
	if euBase == "" {
		euBase = defaultEUBase
	}
	return &Source{
		client:     client,
		clock:      cfg.Clock,
		classifier: cfg.Classifier,
		companies:  companies,
		globalBase: globalBase,
		euBase:     euBase,
		onDrop:     cfg.OnDrop,

		onDropLocation: cfg.OnDropLocation,
		blockedUntil:   map[Instance]time.Time{},
		knownPages:     map[string]int{},
	}, nil
}

func (s *Source) Name() string {
	return sourceName
}

func (s *Source) Gone() app.GoneDeclaration {
	return app.GoneDeclaration{Mode: app.GoneByAbsence, Action: app.GoneActionClose}
}

func (s *Source) Fetch(ctx context.Context) ([]app.RawJob, error) {
	batches, err := s.FetchCompanies(ctx)
	if err != nil {
		return nil, err
	}
	var jobs []app.RawJob
	var errs []error
	for _, batch := range batches {
		if batch.Err != nil {
			errs = append(errs, batch.Err)
			continue
		}
		jobs = append(jobs, batch.Jobs...)
	}
	return jobs, errors.Join(errs...)
}

func (s *Source) FetchCompanies(ctx context.Context) ([]app.CompanyCollection, error) {
	if len(s.companies) == 0 {
		return nil, nil
	}
	requests := 0
	collections := make([]app.CompanyCollection, 0, len(s.companies))
	for _, company := range s.companies {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("fetch %s: %w", sourceName, err)
		}
		jobs, complete, err := s.fetchCompany(ctx, company, &requests)
		collections = append(collections, app.CompanyCollection{
			Company:  company.displayName(),
			Jobs:     jobs,
			Complete: complete,
			Err:      err,
		})
	}
	return collections, nil
}

func (s *Source) fetchCompany(
	ctx context.Context, company Company, requests *int,
) ([]app.RawJob, bool, error) {
	known := s.companyPages(company)
	var pages []pageResult
	any200 := false
	for page := 0; ; page++ {
		if page >= MaxPagesPerCompany {
			return nil, false, fmt.Errorf("%w: %s", ErrMaxPagesReached, company.Site)
		}
		resp, err := s.fetchPage(ctx, company, page, true, requests)
		if err != nil {
			return nil, false, err
		}
		if resp.NotModified {
			pages = append(pages, pageResult{notModified: true})
			if page+1 < known {
				continue
			}
			break
		}
		items, err := parsePage(resp.Body)
		if err != nil {
			return nil, false, err
		}
		any200 = true
		pages = append(pages, pageResult{items: items})
		if len(items) < pageLimit {
			break
		}
	}
	if !any200 {
		return nil, false, nil
	}
	pages, err := s.completePages(ctx, company, pages, requests)
	if err != nil {
		return nil, false, err
	}
	s.rememberCompanyPages(company, len(pages))
	jobs, err := s.decodePages(company, pages)
	if err != nil {
		return nil, false, err
	}
	return jobs, true, nil
}

func (s *Source) completePages(
	ctx context.Context, company Company, pages []pageResult, requests *int,
) ([]pageResult, error) {
	for i := range pages {
		if !pages[i].notModified {
			continue
		}
		resp, err := s.fetchPage(ctx, company, i, false, requests)
		if err != nil {
			return nil, err
		}
		if resp.NotModified {
			return nil, fmt.Errorf("%w: unexpected 304 without validators", ErrUnexpected)
		}
		items, err := parsePage(resp.Body)
		if err != nil {
			return nil, err
		}
		pages[i].notModified = false
		pages[i].items = items
	}
	for len(pages) > 0 && len(pages[len(pages)-1].items) == pageLimit {
		page := len(pages)
		if page >= MaxPagesPerCompany {
			return nil, fmt.Errorf("%w: %s", ErrMaxPagesReached, company.Site)
		}
		resp, err := s.fetchPage(ctx, company, page, true, requests)
		if err != nil {
			return nil, err
		}
		if resp.NotModified {
			resp, err = s.fetchPage(ctx, company, page, false, requests)
			if err != nil {
				return nil, err
			}
			if resp.NotModified {
				return nil, fmt.Errorf("%w: unexpected 304 without validators", ErrUnexpected)
			}
		}
		items, err := parsePage(resp.Body)
		if err != nil {
			return nil, err
		}
		pages = append(pages, pageResult{items: items})
		if len(items) < pageLimit {
			break
		}
	}
	return pages, nil
}

func (s *Source) fetchPage(
	ctx context.Context, company Company, page int, useValidators bool, requests *int,
) (etiquette.Response, error) {
	target := s.pageURL(company, page*pageLimit)
	resp, err := s.countedGet(ctx, company.Instance, target, useValidators, requests)
	if !timedOut(err) || ctx.Err() != nil {
		return resp, err
	}
	resp, err = s.countedGet(ctx, company.Instance, target, useValidators, requests)
	if err != nil {
		return etiquette.Response{}, fmt.Errorf("retry page %d of %s after a timeout: %w",
			page+1, company.displayName(), err)
	}
	return resp, nil
}

func timedOut(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func (s *Source) countedGet(
	ctx context.Context, instance Instance, target string, useValidators bool, requests *int,
) (etiquette.Response, error) {
	if *requests >= maxRequestsPerRun {
		return etiquette.Response{}, fmt.Errorf("%w: %d requests", ErrMaxRequests, *requests)
	}
	*requests++
	return s.get(ctx, instance, target, useValidators)
}

func (s *Source) pageURL(company Company, skip int) string {
	base := s.globalBase
	if company.Instance == InstanceEU {
		base = s.euBase
	}
	return base + "/v0/postings/" + url.PathEscape(company.Site) +
		"?mode=json&skip=" + strconv.Itoa(skip) + "&limit=" + strconv.Itoa(pageLimit)
}

func (s *Source) get(
	ctx context.Context, instance Instance, target string, useValidators bool,
) (etiquette.Response, error) {
	if until, blocked := s.blocked(instance); blocked {
		return etiquette.Response{}, fmt.Errorf("%w: no request before %s",
			ErrRateLimited, until.Format(time.RFC3339))
	}
	var (
		resp etiquette.Response
		err  error
	)
	if useValidators {
		resp, err = s.client.Get(ctx, target)
	} else {
		resp, err = s.client.GetWithoutValidators(ctx, target)
	}
	if err != nil {
		return etiquette.Response{}, fmt.Errorf("request %s: %w", target, err)
	}
	if resp.NotModified || resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return etiquette.Response{}, fmt.Errorf("%w: status %d", ErrBoardNotFound, resp.StatusCode)
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		if until, ok := s.retryAfter(resp.Header.Get("Retry-After")); ok {
			s.block(instance, until)
			return etiquette.Response{}, fmt.Errorf("%w: status %d, retry after %s",
				ErrRateLimited, resp.StatusCode, until.Format(time.RFC3339))
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return etiquette.Response{}, fmt.Errorf("%w: status %d", ErrRateLimited, resp.StatusCode)
		}
	}
	return etiquette.Response{}, fmt.Errorf("%w: status %d", ErrUnexpected, resp.StatusCode)
}

func (s *Source) retryAfter(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return s.clock.Now().Add(time.Duration(seconds) * time.Second), true
	}
	if date, err := http.ParseTime(value); err == nil {
		return date, true
	}
	return time.Time{}, false
}

func (s *Source) block(instance Instance, until time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if until.After(s.blockedUntil[instance]) {
		s.blockedUntil[instance] = until
	}
}

func (s *Source) blocked(instance Instance) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	until := s.blockedUntil[instance]
	return until, s.clock.Now().Before(until)
}

func companyKey(company Company) string {
	return string(company.Instance) + ":" + strings.ToLower(company.Site)
}

func (s *Source) companyPages(company Company) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.knownPages[companyKey(company)]
}

func (s *Source) rememberCompanyPages(company Company, pages int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.knownPages[companyKey(company)] = pages
}

func parsePage(body []byte) ([]json.RawMessage, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, fmt.Errorf("%w: empty body", ErrUnexpected)
	}
	var items []json.RawMessage
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("%w: decode postings: %w", ErrUnexpected, err)
	}
	if items == nil {
		return nil, fmt.Errorf("%w: null postings list", ErrUnexpected)
	}
	return items, nil
}

func (s *Source) decodePages(company Company, pages []pageResult) ([]app.RawJob, error) {
	var jobs []app.RawJob
	for _, page := range pages {
		for i, rawItem := range page.items {
			job, keep, err := s.decodeItem(company, rawItem)
			if err != nil {
				return nil, fmt.Errorf("%w: item %d: %w", ErrUnexpected, i, err)
			}
			if keep {
				jobs = append(jobs, job)
			}
		}
	}
	return jobs, nil
}

func (s *Source) decodeItem(company Company, rawItem json.RawMessage) (app.RawJob, bool, error) {
	var fields postingFields
	if err := json.Unmarshal(rawItem, &fields); err != nil {
		return app.RawJob{}, false, fmt.Errorf("decode fields: %w", err)
	}
	if fields.ID == "" || fields.HostedURL == "" || strings.TrimSpace(fields.Text) == "" || fields.CreatedAt <= 0 {
		return app.RawJob{}, false, errors.New("missing id, hostedUrl, text or createdAt")
	}
	location := fields.locationText()
	workModel, country, reason, keep := s.filterPosting(fields.WorkplaceType, fields.Country, location)
	if !keep {
		if s.onDrop != nil {
			s.onDrop(fields.HostedURL, reason)
		}
		if s.onDropLocation != nil {
			s.onDropLocation(location, reason)
		}
		return app.RawJob{}, false, nil
	}
	var desc postingDescription
	if err := json.Unmarshal(rawItem, &desc); err != nil {
		return app.RawJob{}, false, fmt.Errorf("decode description: %w", err)
	}
	raw := app.RawJob{
		SourceName:  sourceName,
		SourceURL:   fields.HostedURL,
		Title:       fields.Text,
		Company:     company.displayName(),
		Body:        buildBody(desc),
		PublishedAt: time.UnixMilli(fields.CreatedAt).UTC(),
		Location:    location,
		Country:     country,
		WorkModel:   string(workModel),
		Type:        fields.Categories.Commitment,
		Category:    joinNonEmpty(fields.Categories.Department, fields.Categories.Team),
		ApplyLink:   fields.ApplyURL,
	}
	if fields.SalaryRange != nil && (fields.SalaryRange.Min != "" || fields.SalaryRange.Max != "") {
		raw.SalaryMin = fields.SalaryRange.Min.String()
		raw.SalaryMax = fields.SalaryRange.Max.String()
		raw.SalaryCurrency = fields.SalaryRange.Currency
		raw.SalaryPeriod = mapSalaryPeriod(fields.SalaryRange.Interval)
	}
	return raw, true, nil
}

func mapSalaryPeriod(interval string) string {
	switch interval {
	case "per-year-salary":
		return string(domain.PeriodYear)
	case "per-month-salary":
		return string(domain.PeriodMonth)
	case "per-hour-wage":
		return string(domain.PeriodHour)
	default:
		return ""
	}
}

func (f postingFields) locationText() string {
	if text := strings.TrimSpace(f.Categories.Location); text != "" {
		return text
	}
	return joinNonEmpty(f.Categories.AllLocations...)
}

func (s *Source) filterPosting(
	workplaceType string, countryPtr *string, location string,
) (domain.WorkModel, string, domain.RejectionReason, bool) {
	countryCode := ""
	if countryPtr != nil {
		countryCode = strings.ToUpper(strings.TrimSpace(*countryPtr))
	}
	switch workplaceType {
	case "remote":
		return s.filterRemote(location, countryCode)
	case "on-site":
		return filterCountryModel(domain.WorkModelOnsite, countryCode)
	case "hybrid":
		return filterCountryModel(domain.WorkModelHybrid, countryCode)
	case "unspecified", "":
		model := s.classifier.Classify(location).WorkModel
		switch model {
		case domain.WorkModelRemote:
			return s.filterRemote(location, countryCode)
		case domain.WorkModelHybrid, domain.WorkModelOnsite:
			return filterCountryModel(model, countryCode)
		default:
			return filterCountryModel("", countryCode)
		}
	default:
		return filterCountryModel("", countryCode)
	}
}

func (s *Source) filterRemote(
	location, countryCode string,
) (domain.WorkModel, string, domain.RejectionReason, bool) {
	if scope, ok := app.ExtractRemoteScope(location); ok {
		if !scope.OpenToBrazil() {
			return "", "", domain.ReasonRemoteNotOpenToBrazil, false
		}
		return domain.WorkModelRemote, countryCode, "", true
	}
	if countryCode == "" {
		return domain.WorkModelRemote, "", "", true
	}
	country, reason, ok := parseCountryCode(countryCode)
	if !ok {
		return "", "", reason, false
	}
	scope, err := domain.CountriesScope(country)
	if err != nil || !scope.OpenToBrazil() {
		return "", "", domain.ReasonRemoteNotOpenToBrazil, false
	}
	return domain.WorkModelRemote, country.Code(), "", true
}

func filterCountryModel(
	model domain.WorkModel, countryCode string,
) (domain.WorkModel, string, domain.RejectionReason, bool) {
	if countryCode == "" {
		return model, "", "", true
	}
	country, reason, ok := parseCountryCode(countryCode)
	if !ok {
		return "", "", reason, false
	}
	return model, country.Code(), "", true
}

func parseCountryCode(countryCode string) (domain.Country, domain.RejectionReason, bool) {
	if countryCode == "" {
		return domain.Country{}, domain.ReasonCountryMissing, false
	}
	country, err := domain.NewCountry(countryCode)
	if err != nil {
		return domain.Country{}, domain.ReasonCountryUnknown, false
	}
	return country, "", true
}

func joinNonEmpty(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			kept = append(kept, trimmed)
		}
	}
	return strings.Join(kept, ", ")
}

func buildBody(desc postingDescription) string {
	var parts []string
	descPlain := normalizePlain(desc.DescriptionPlain)
	if descPlain != "" {
		parts = append(parts, descPlain)
	}
	if descBody := htmltext.PlainText(desc.DescriptionBody); descBody != "" &&
		(descPlain == "" || !containsNormalized(descPlain, descBody)) {
		parts = append(parts, descBody)
	}
	for _, item := range desc.Lists {
		if section := joinLines(normalizePlain(item.Text), htmltext.PlainText(item.Content)); section != "" {
			parts = append(parts, section)
		}
	}
	if salary := normalizePlain(desc.SalaryDescriptionPlain); salary != "" {
		parts = append(parts, salary)
	}
	if additional := normalizePlain(desc.AdditionalPlain); additional != "" {
		parts = append(parts, additional)
	}
	return strings.Join(parts, "\n\n")
}

func normalizePlain(raw string) string {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.TrimSpace(text)
}

func containsNormalized(haystack, needle string) bool {
	return strings.Contains(strings.Join(strings.Fields(haystack), " "), strings.Join(strings.Fields(needle), " "))
}

func joinLines(lines ...string) string {
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if line != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

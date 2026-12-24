package lever_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/lever"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

var testStart = time.Date(2026, time.December, 19, 9, 0, 0, 0, time.UTC)

type seenRequest struct {
	path            string
	query           string
	userAgent       string
	ifNoneMatch     string
	ifModifiedSince string
	at              time.Time
}

type host struct {
	base    string
	clock   *testkit.FakeClock
	mu      sync.Mutex
	seen    []seenRequest
	respond func(w http.ResponseWriter, r *http.Request, call int)
}

func (h *host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/robots.txt" {
		http.NotFound(w, r)
		return
	}
	h.mu.Lock()
	h.seen = append(h.seen, seenRequest{
		path:            r.URL.Path,
		query:           r.URL.RawQuery,
		userAgent:       r.Header.Get("User-Agent"),
		ifNoneMatch:     r.Header.Get("If-None-Match"),
		ifModifiedSince: r.Header.Get("If-Modified-Since"),
		at:              h.clock.Now(),
	})
	call := len(h.seen)
	h.mu.Unlock()
	h.respond(w, r, call)
}

func (h *host) requests() []seenRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]seenRequest(nil), h.seen...)
}

func writeText(t *testing.T, w http.ResponseWriter, body []byte) {
	t.Helper()
	if written, err := w.Write(body); err != nil || written != len(body) {
		t.Errorf("write body: %d of %d bytes: %v", written, len(body), err)
	}
}

type droppedItem struct {
	url    string
	reason domain.RejectionReason
}

type rig struct {
	source     *lever.Source
	globalHost *host
	euHost     *host
	clock      *testkit.FakeClock
	dropped    []droppedItem
	locations  []droppedLocation
}

type droppedLocation struct {
	location string
	reason   domain.RejectionReason
}

func testClassifier(t *testing.T) *app.Classifier {
	t.Helper()
	aliases, err := config.LoadClassifierAliases(
		context.Background(), "../../../../specs/003-job-model/contracts/aliases.yaml")
	if err != nil {
		t.Fatalf("LoadClassifierAliases: %v", err)
	}
	classifier, err := app.NewClassifier(aliases)
	if err != nil {
		t.Fatalf("NewClassifier: %v", err)
	}
	return classifier
}

func newRig(
	t *testing.T,
	companies []lever.Company,
	globalRespond func(http.ResponseWriter, *http.Request, int),
	euRespond func(http.ResponseWriter, *http.Request, int),
) *rig {
	t.Helper()
	return newRigWith(t, etiquette.DefaultClientConfig("1.2.3"), companies, globalRespond, euRespond)
}

func newRigWith(
	t *testing.T,
	clientConfig etiquette.ClientConfig,
	companies []lever.Company,
	globalRespond func(http.ResponseWriter, *http.Request, int),
	euRespond func(http.ResponseWriter, *http.Request, int),
) *rig {
	t.Helper()
	r := &rig{clock: testkit.NewFakeClock(testStart)}
	r.globalHost = &host{clock: r.clock, respond: globalRespond}
	r.globalHost.base = testkit.NewServer(t, r.globalHost).URL
	r.euHost = &host{clock: r.clock, respond: euRespond}
	r.euHost.base = testkit.NewServer(t, r.euHost).URL
	sleep := func(_ context.Context, d time.Duration) error {
		r.globalHost.mu.Lock()
		defer r.globalHost.mu.Unlock()
		r.euHost.mu.Lock()
		defer r.euHost.mu.Unlock()
		r.clock.Advance(d)
		return nil
	}
	client := etiquette.NewClient(clientConfig, r.clock, sleep)
	source, err := lever.NewSource(client, lever.Config{
		Companies:     companies,
		Classifier:    testClassifier(t),
		Clock:         r.clock,
		GlobalBaseURL: r.globalHost.base,
		EUBaseURL:     r.euHost.base,
		OnDrop: func(url string, reason domain.RejectionReason) {
			r.dropped = append(r.dropped, droppedItem{url: url, reason: reason})
		},
		OnDropLocation: func(location string, reason domain.RejectionReason) {
			r.locations = append(r.locations, droppedLocation{location: location, reason: reason})
		},
	})
	if err != nil {
		t.Fatalf("NewSource: %v", err)
	}
	r.source = source
	return r
}

func globalCompany(site, name string) lever.Company {
	return lever.Company{Product: "lever", Site: site, Instance: lever.InstanceGlobal, Name: name}
}

func euCompany(site, name string) lever.Company {
	return lever.Company{Product: "lever", Site: site, Instance: lever.InstanceEU, Name: name}
}

func nopRespond(w http.ResponseWriter, _ *http.Request, _ int) {
	w.WriteHeader(http.StatusNotFound)
}

func TestSourceNameAndGoneDeclaration(t *testing.T) {
	r := newRig(t, nil, nopRespond, nopRespond)

	if got := r.source.Name(); got != "lever" {
		t.Fatalf("Name = %q, want lever", got)
	}
	declarer, ok := any(r.source).(app.GoneDeclarer)
	if !ok || declarer.Gone() != (app.GoneDeclaration{Mode: app.GoneByAbsence, Action: app.GoneActionClose}) {
		t.Fatalf("Gone = %+v, want GoneByAbsence and GoneActionClose", declarer.Gone())
	}
}

func TestEmptyCompanyListMakesNoRequest(t *testing.T) {
	data := []byte("companies: []\n")
	companies, err := lever.ParseCompanies(data)
	if err != nil || len(companies) != 0 {
		t.Fatalf("ParseCompanies = %v, %v; want empty slice and nil", companies, err)
	}
	r := newRig(t, companies, nopRespond, nopRespond)

	jobs, err := r.source.Fetch(context.Background())

	if err != nil || len(jobs) != 0 {
		t.Fatalf("Fetch = %v, %v; want no jobs and no error", jobs, err)
	}
	if len(r.globalHost.requests()) != 0 || len(r.euHost.requests()) != 0 {
		t.Fatalf("requests made: global=%d eu=%d, want 0",
			len(r.globalHost.requests()), len(r.euHost.requests()))
	}
}

func TestMalformedCompanyListFailsWithAnErrorNamingTheEntry(t *testing.T) {
	cases := map[string]struct {
		yaml string
		want string
	}{
		"wrong product": {
			"companies:\n  - product: greenhouse\n    site: alpha-co\n    instance: global\n",
			"alpha-co",
		},
		"unknown instance": {
			"companies:\n  - product: lever\n    site: beta-co\n    instance: asia\n",
			"beta-co",
		},
		"missing site": {
			"companies:\n  - product: lever\n    instance: global\n",
			"0",
		},
		"bad site path": {
			"companies:\n  - product: lever\n    site: bad/site\n    instance: global\n",
			"bad/site",
		},
		"duplicate site": {
			"companies:\n  - product: lever\n    site: dup-co\n    instance: global\n" +
				"  - product: lever\n    site: dup-co\n    instance: global\n",
			"dup-co",
		},
		"duplicate display name": {
			"companies:\n  - product: lever\n    site: alpha-co\n    instance: global\n    name: Acme\n" +
				"  - product: lever\n    site: beta-co\n    instance: eu\n    name: \" acme \"\n",
			"beta-co",
		},
		"same site on global and eu without name": {
			"companies:\n  - product: lever\n    site: shared-co\n    instance: global\n" +
				"  - product: lever\n    site: shared-co\n    instance: eu\n",
			"shared-co",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			companies, err := lever.ParseCompanies([]byte(c.yaml))
			var cfgErr *lever.CompanyConfigError
			if !errors.As(err, &cfgErr) || len(companies) != 0 {
				t.Fatalf("ParseCompanies = %v, %v; want CompanyConfigError", companies, err)
			}
			if !strings.Contains(cfgErr.Entry, c.want) {
				t.Errorf("entry %q does not name %q", cfgErr.Entry, c.want)
			}
		})
	}
}

func TestLoadCompaniesReadsFileFromDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lever-companies.yaml")
	if err := os.WriteFile(path, []byte("companies: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	companies, err := lever.LoadCompanies(context.Background(), path)
	if err != nil || len(companies) != 0 {
		t.Fatalf("LoadCompanies = %v, %v; want empty list", companies, err)
	}
}

func TestFetchCallsOnlyListedCompanyOnGlobalHost(t *testing.T) {
	fixture := testkit.LoadFixture(t, "postings.json")
	r := newRig(t, []lever.Company{globalCompany("example-company", "Example Company")},
		func(w http.ResponseWriter, req *http.Request, _ int) {
			if req.URL.Path != "/v0/postings/example-company" {
				http.NotFound(w, req)
				return
			}
			writeText(t, w, fixture)
		}, nopRespond)

	jobs, err := r.source.Fetch(context.Background())

	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	seen := r.globalHost.requests()
	if len(seen) != 1 || seen[0].path != "/v0/postings/example-company" ||
		seen[0].query != "mode=json&skip=0&limit=50" {
		t.Fatalf("requests = %+v, want one request to example-company", seen)
	}
	if len(r.euHost.requests()) != 0 {
		t.Fatalf("eu requests = %+v, want 0", r.euHost.requests())
	}
	if len(jobs) != 3 {
		t.Fatalf("jobs = %d, want 3 passing jobs from fixture", len(jobs))
	}
	wantFirst := app.RawJob{
		SourceName:     "lever",
		SourceURL:      "https://jobs.example/example-company/00000000-0000-4000-8000-000000000001",
		Title:          "Senior Backend Engineer",
		Company:        "Example Company",
		Body:           "Synthetic backend fixture posting open to Brazil.",
		PublishedAt:    time.Date(2026, time.December, 18, 10, 30, 0, 0, time.UTC),
		Location:       "Remote - Brazil",
		Country:        "BR",
		WorkModel:      "remote",
		Type:           "Full-time",
		Category:       "Engineering, Platform",
		ApplyLink:      "https://jobs.example/example-company/00000000-0000-4000-8000-000000000001/apply",
		SalaryMin:      "90000",
		SalaryMax:      "120000",
		SalaryCurrency: "USD",
		SalaryPeriod:   string(domain.PeriodYear),
	}
	if !reflect.DeepEqual(jobs[0], wantFirst) {
		t.Fatalf("first job = %+v, want %+v", jobs[0], wantFirst)
	}
	if jobs[1].Country != "PT" || jobs[1].WorkModel != "hybrid" || jobs[1].SalaryPeriod != string(domain.PeriodMonth) {
		t.Fatalf("second job = %+v, want PT hybrid with month period", jobs[1])
	}
}

func TestFetchRoutesEUInstanceToEUHost(t *testing.T) {
	fixture := testkit.LoadFixture(t, "postings.json")
	r := newRig(t, []lever.Company{euCompany("eu-company", "EU Company")}, nopRespond,
		func(w http.ResponseWriter, req *http.Request, _ int) {
			if req.URL.Path != "/v0/postings/eu-company" {
				http.NotFound(w, req)
				return
			}
			writeText(t, w, fixture)
		})

	jobs, err := r.source.Fetch(context.Background())

	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(r.globalHost.requests()) != 0 {
		t.Fatalf("global requests = %+v, want 0", r.globalHost.requests())
	}
	seen := r.euHost.requests()
	if len(seen) != 1 || seen[0].path != "/v0/postings/eu-company" {
		t.Fatalf("eu requests = %+v, want /v0/postings/eu-company", seen)
	}
	if len(jobs) != 3 || jobs[0].Company != "EU Company" {
		t.Fatalf("jobs = %+v, want 3 jobs for EU Company", jobs)
	}
}

func postingJSON(id int, workplace, country, location, extra string) string {
	countryJSON := "null"
	if country != "" {
		countryJSON = strconv.Quote(country)
	}
	return fmt.Sprintf(`{"id":"id-%d","text":"Engineer %d","hostedUrl":"https://jobs.example/co/%d",`+
		`"applyUrl":"https://jobs.example/co/%d/apply","createdAt":1797589800000,`+
		`"categories":{"commitment":"Full-time","location":%s},`+
		`"workplaceType":%s,"country":%s%s}`,
		id, id, id, id, strconv.Quote(location), strconv.Quote(workplace), countryJSON, extra)
}

func pageJSON(count, start int) string {
	items := make([]string, 0, count)
	for i := range count {
		items = append(items, postingJSON(start+i, "remote", "BR", "Remote - Brazil", ""))
	}
	return "[" + strings.Join(items, ",") + "]"
}

func TestFetchPaginatesSeriallyNeverFasterThanOnePerFiveSeconds(t *testing.T) {
	r := newRig(t, []lever.Company{globalCompany("paged-co", "Paged Co")},
		func(w http.ResponseWriter, req *http.Request, _ int) {
			switch req.URL.Query().Get("skip") {
			case "0":
				writeText(t, w, []byte(pageJSON(50, 1)))
			case "50":
				writeText(t, w, []byte(pageJSON(10, 51)))
			default:
				http.NotFound(w, req)
			}
		}, nopRespond)

	jobs, err := r.source.Fetch(context.Background())

	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(jobs) != 60 {
		t.Fatalf("jobs = %d, want 60", len(jobs))
	}
	seen := r.globalHost.requests()
	if len(seen) != 2 || seen[0].query != "mode=json&skip=0&limit=50" ||
		seen[1].query != "mode=json&skip=50&limit=50" {
		t.Fatalf("requests = %+v, want skip=0 then skip=50", seen)
	}
	if gap := seen[1].at.Sub(seen[0].at); gap < 5*time.Second {
		t.Fatalf("gap between page 1 and 2 = %v, want >= 5s", gap)
	}
}

func TestFetchReadsABoardOf1321PostingsIn27Requests(t *testing.T) {
	r := newRig(t, []lever.Company{globalCompany("big-co", "Big Co")},
		func(w http.ResponseWriter, req *http.Request, _ int) {
			skip, err := strconv.Atoi(req.URL.Query().Get("skip"))
			if err != nil {
				t.Errorf("skip = %q: %v", req.URL.Query().Get("skip"), err)
			}
			writeText(t, w, []byte(pageJSON(min(50, 1321-skip), skip+1)))
		}, nopRespond)

	batches, err := r.source.FetchCompanies(context.Background())

	if err != nil {
		t.Fatalf("FetchCompanies: %v", err)
	}
	if len(batches) != 1 || batches[0].Err != nil || !batches[0].Complete || len(batches[0].Jobs) != 1321 {
		t.Fatalf("batch = %+v, want nil err, complete, 1321 jobs", batches)
	}
	if got := len(r.globalHost.requests()); got != 27 {
		t.Fatalf("requests = %d, want 27", got)
	}
}

func TestFilterRulesForWorkplaceTypes(t *testing.T) {
	cases := map[string]struct {
		item       string
		wantPass   bool
		wantReason domain.RejectionReason
	}{
		"remote without Brazil": {
			postingJSON(1, "remote", "US", "Remote - United States, Canada", ""),
			false, domain.ReasonRemoteNotOpenToBrazil,
		},
		"remote in Europe with no country": {
			postingJSON(22, "remote", "", "Remote - Europe", ""),
			false, domain.ReasonRemoteNotOpenToBrazil,
		},
		"remote in EMEA with no country": {
			postingJSON(23, "remote", "", "EMEA", ""),
			false, domain.ReasonRemoteNotOpenToBrazil,
		},
		"remote in APAC with no country": {
			postingJSON(24, "remote", "", "APAC", ""),
			false, domain.ReasonRemoteNotOpenToBrazil,
		},
		"remote in North America with no country": {
			postingJSON(25, "remote", "", "North America", ""),
			false, domain.ReasonRemoteNotOpenToBrazil,
		},
		"remote in Europe and Brazil with no country": {
			postingJSON(26, "remote", "", "Remote - Europe, Brazil", ""),
			true, "",
		},
		"remote in Europe and LATAM with no country": {
			postingJSON(27, "remote", "", "Remote - Europe, LATAM", ""),
			true, "",
		},
		"remote in Europe or Worldwide with no country": {
			postingJSON(28, "remote", "", "Remote - Europe, Worldwide", ""),
			true, "",
		},
		"remote in Americas with no country": {
			postingJSON(29, "remote", "", "Remote - Americas", ""),
			true, "",
		},
		"remote without scope": {
			postingJSON(2, "remote", "", "Remote", ""),
			true, "",
		},
		"remote with Remoto and no country": {
			postingJSON(12, "remote", "", "Remoto", ""),
			true, "",
		},
		"remote with Remoto and country BR": {
			postingJSON(13, "remote", "BR", "Remoto", ""),
			true, "",
		},
		"remote with Sao Paulo, Remote and country BR": {
			postingJSON(14, "remote", "BR", "Sao Paulo, Remote", ""),
			true, "",
		},
		"remote with Remoto and country US": {
			postingJSON(15, "remote", "US", "Remoto", ""),
			false, domain.ReasonRemoteNotOpenToBrazil,
		},
		"remote with Remoto and unknown country": {
			postingJSON(16, "remote", "ZZ", "Remoto", ""),
			false, domain.ReasonCountryUnknown,
		},
		"remote with scope Brazil and country US": {
			postingJSON(17, "remote", "US", "Remote - Brazil", ""),
			true, "",
		},
		"remote with scope US and country BR": {
			postingJSON(18, "remote", "BR", "Remote - United States", ""),
			false, domain.ReasonRemoteNotOpenToBrazil,
		},
		"remote with Brazil": {
			postingJSON(3, "remote", "BR", "Remote - Brazil, Argentina", ""),
			true, "",
		},
		"remote anywhere in Latin America": {
			postingJSON(11, "remote", "", "Anywhere in Latin America", ""),
			true, "",
		},
		"onsite with country": {
			postingJSON(4, "on-site", "DE", "Berlin", ""),
			true, "",
		},
		"hybrid with country": {
			postingJSON(5, "hybrid", "BR", "Sao Paulo", ""),
			true, "",
		},
		"onsite without country": {
			postingJSON(6, "on-site", "", "Berlin", ""),
			true, "",
		},
		"hybrid without country": {
			postingJSON(7, "hybrid", "", "Sao Paulo", ""),
			true, "",
		},
		"unspecified without work model": {
			postingJSON(8, "unspecified", "BR", "Sao Paulo", ""),
			true, "",
		},
		"unspecified without work model or country": {
			postingJSON(21, "unspecified", "", "Berlin", ""),
			true, "",
		},
		"unspecified naming remote open to Brazil": {
			postingJSON(9, "unspecified", "BR", "Remote, Brazil", ""),
			true, "",
		},
		"unspecified naming remote without scope and country BR": {
			postingJSON(19, "unspecified", "BR", "Remoto", ""),
			true, "",
		},
		"unspecified naming remote without scope and country US": {
			postingJSON(20, "unspecified", "US", "Sao Paulo, Remote", ""),
			false, domain.ReasonRemoteNotOpenToBrazil,
		},
		"unspecified naming hybrid with country": {
			postingJSON(10, "unspecified", "BR", "Hybrid, Sao Paulo", ""),
			true, "",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, []lever.Company{globalCompany("filter-co", "Filter Co")},
				func(w http.ResponseWriter, _ *http.Request, _ int) {
					writeText(t, w, []byte("["+c.item+"]"))
				}, nopRespond)

			jobs, err := r.source.Fetch(context.Background())

			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if c.wantPass {
				if len(jobs) != 1 || len(r.dropped) != 0 {
					t.Fatalf("jobs = %d, dropped = %+v; want 1 pass and 0 drops", len(jobs), r.dropped)
				}
				return
			}
			if len(jobs) != 0 || len(r.dropped) != 1 || r.dropped[0].reason != c.wantReason {
				t.Fatalf("jobs = %d, dropped = %+v; want 0 jobs and drop reason %q", len(jobs), r.dropped, c.wantReason)
			}
		})
	}
}

func testExtractionChain(t *testing.T) *app.ExtractionChain {
	t.Helper()
	const aliasesPath = "../../../../specs/003-job-model/contracts/aliases.yaml"
	stackAliases, err := config.LoadStackAliases(context.Background(), aliasesPath)
	if err != nil {
		t.Fatalf("LoadStackAliases: %v", err)
	}
	stack, err := app.NewStackDetector(stackAliases)
	if err != nil {
		t.Fatalf("NewStackDetector: %v", err)
	}
	classifierAliases, err := config.LoadClassifierAliases(context.Background(), aliasesPath)
	if err != nil {
		t.Fatalf("LoadClassifierAliases: %v", err)
	}
	classifier, err := app.NewClassifier(classifierAliases)
	if err != nil {
		t.Fatalf("NewClassifier: %v", err)
	}
	return app.NewExtractionChain(stack, classifier)
}

func TestRemotePostingWithCountryBRAndNoScopeInTextSurvivesAdapterAndChain(t *testing.T) {
	cases := map[string]struct {
		workplace string
		location  string
	}{
		"remote with Remoto": {
			workplace: "remote",
			location:  "Remoto",
		},
		"remote with Sao Paulo, Remote": {
			workplace: "remote",
			location:  "Sao Paulo, Remote",
		},
		"unspecified naming remote": {
			workplace: "unspecified",
			location:  "Remoto",
		},
	}
	const body = "We are looking for you to join our company. Contract: CLT. " +
		"You will have experience with the team and your skills for this role."
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			item := fmt.Sprintf(
				`{"id":"id-br","text":"Senior Backend Developer (Java)",`+
					`"hostedUrl":"https://jobs.example/co/br","applyUrl":"https://jobs.example/co/br/apply",`+
					`"createdAt":1797589800000,"categories":{"commitment":"Full-time","location":%s},`+
					`"workplaceType":%s,"country":"BR","descriptionPlain":%s}`,
				strconv.Quote(c.location), strconv.Quote(c.workplace), strconv.Quote(body),
			)
			r := newRig(t, []lever.Company{globalCompany("br-co", "BR Co")},
				func(w http.ResponseWriter, _ *http.Request, _ int) {
					writeText(t, w, []byte("["+item+"]"))
				}, nopRespond)

			jobs, err := r.source.Fetch(context.Background())
			if err != nil || len(jobs) != 1 {
				t.Fatalf("Fetch = %d jobs, err = %v; want 1", len(jobs), err)
			}

			candidate, err := testExtractionChain(t).Extract(jobs[0])
			if err != nil {
				t.Fatalf("Extract: %v", err)
			}
			built, err := domain.NewJob(candidate.JobCandidate)
			if err != nil {
				t.Fatalf("NewJob: %v", err)
			}
			if built.WorkModel() != domain.WorkModelRemote {
				t.Fatalf("work model = %q, want remote", built.WorkModel())
			}
			scope, ok := built.Location().Scope()
			if !ok || !scope.OpenToBrazil() || len(scope.Countries()) != 1 || scope.Countries()[0].Code() != "BR" {
				t.Fatalf("location = %+v, want remote scope [BR]", built.Location())
			}
		})
	}
}

func TestSalaryMappingAndDomainNoSalaryWithoutInterval(t *testing.T) {
	itemYear := postingJSON(1, "remote", "BR", "Remote - Brazil",
		`,"salaryRange":{"min":90000,"max":120000,"currency":"USD","interval":"per-year-salary"}`)
	itemMonth := postingJSON(2, "remote", "BR", "Remote - Brazil",
		`,"salaryRange":{"min":4000,"max":5000,"currency":"EUR","interval":"per-month-salary"}`)
	itemHour := postingJSON(3, "remote", "BR", "Remote - Brazil",
		`,"salaryRange":{"min":50,"max":70,"currency":"USD","interval":"per-hour-wage"}`)
	itemWithoutInterval := postingJSON(4, "remote", "BR", "Remote - Brazil",
		`,"salaryRange":{"min":90000,"max":120000,"currency":"USD","interval":""}`)
	r := newRig(t, []lever.Company{globalCompany("salary-co", "Salary Co")},
		func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte("["+itemYear+","+itemMonth+","+itemHour+","+itemWithoutInterval+"]"))
		}, nopRespond)

	jobs, err := r.source.Fetch(context.Background())

	if err != nil || len(jobs) != 4 {
		t.Fatalf("Fetch = %d jobs, err = %v; want 4", len(jobs), err)
	}
	wantPeriods := []domain.Period{domain.PeriodYear, domain.PeriodMonth, domain.PeriodHour, ""}
	for i, want := range wantPeriods {
		if jobs[i].SalaryPeriod != string(want) {
			t.Errorf("jobs[%d].SalaryPeriod = %q, want %q", i, jobs[i].SalaryPeriod, want)
		}
	}
	if jobs[0].SalaryMin != "90000" || jobs[0].SalaryMax != "120000" || jobs[0].SalaryCurrency != "USD" {
		t.Fatalf("first salary = %+v", jobs[0])
	}
	usd, err := domain.NewCurrency(jobs[3].SalaryCurrency)
	if err != nil {
		t.Fatal(err)
	}
	low, err := domain.NewMoney(9000000, usd)
	if err != nil {
		t.Fatal(err)
	}
	high, err := domain.NewMoney(12000000, usd)
	if err != nil {
		t.Fatal(err)
	}
	salaryWithAmounts, err := domain.NewOptionalSalary(low, high, domain.Period(jobs[3].SalaryPeriod))
	if err != nil || salaryWithAmounts.Kind() != domain.SalaryNone {
		t.Fatalf("domain salary with amounts and empty period = %+v, %v; want SalaryNone", salaryWithAmounts, err)
	}
}

func TestMappedFixtureItemBuildsDomainSalaryRangeThroughExtractionChain(t *testing.T) {
	fixture := testkit.LoadFixture(t, "postings.json")
	r := newRig(t, []lever.Company{globalCompany("example-company", "Example Company")},
		func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, fixture)
		}, nopRespond)

	jobs, err := r.source.Fetch(context.Background())
	if err != nil || len(jobs) == 0 {
		t.Fatalf("Fetch = %d jobs, err = %v; want fixture jobs", len(jobs), err)
	}

	candidate, err := testExtractionChain(t).Extract(jobs[0])
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	salary := candidate.Salary
	if salary.Kind() != domain.SalaryRange || salary.Min().Currency().Code() != "USD" ||
		salary.Min().Amount() != 9000000 || salary.Max().Amount() != 12000000 ||
		salary.Period() != domain.PeriodYear {
		t.Fatalf("extracted salary = %+v, want USD 90000.00-120000.00 per year", salary)
	}

	country, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatal(err)
	}
	scope, err := domain.CountriesScope(country)
	if err != nil {
		t.Fatal(err)
	}
	lang, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatal(err)
	}
	candidate.ContractType = domain.ContractContractor
	candidate.WorkModel = domain.WorkModelRemote
	candidate.Location = domain.RemoteLocation(scope)
	candidate.Language = lang
	built, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if built.Salary().Kind() != domain.SalaryRange || built.Salary().Period() != domain.PeriodYear {
		t.Fatalf("built job salary = %+v, want SalaryRange per year", built.Salary())
	}
}

func TestUnmappedSalaryIntervalEndsAsNoSalaryThroughExtractionChain(t *testing.T) {
	item := postingJSON(1, "remote", "BR", "Remote - Brazil",
		`,"salaryRange":{"min":2000,"max":3000,"currency":"USD","interval":"per-week-salary"}`)
	r := newRig(t, []lever.Company{globalCompany("unmapped-co", "Unmapped Co")},
		func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte("["+item+"]"))
		}, nopRespond)

	jobs, err := r.source.Fetch(context.Background())
	if err != nil || len(jobs) != 1 {
		t.Fatalf("Fetch = %d jobs, err = %v; want 1", len(jobs), err)
	}
	if jobs[0].SalaryPeriod != "" {
		t.Fatalf("SalaryPeriod = %q, want empty", jobs[0].SalaryPeriod)
	}

	candidate, err := testExtractionChain(t).Extract(jobs[0])
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if candidate.Salary.Kind() != domain.SalaryNone || candidate.Salary != (domain.Salary{}) {
		t.Fatalf("extracted salary = %+v, want SalaryNone", candidate.Salary)
	}
}

func TestDroppedItemDescriptionIsNeverParsedOrStored(t *testing.T) {
	droppedWithUnparseableDescription := postingJSON(1, "remote", "US", "Remote - United States",
		`,"descriptionPlain":{"not":"a string"},"description":12345`)
	r := newRig(t, []lever.Company{globalCompany("drop-co", "Drop Co")},
		func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte("["+droppedWithUnparseableDescription+"]"))
		}, nopRespond)

	jobs, err := r.source.Fetch(context.Background())

	if err != nil {
		t.Fatalf("Fetch failed on dropped item description: %v", err)
	}
	if len(jobs) != 0 || len(r.dropped) != 1 {
		t.Fatalf("jobs = %d, dropped = %d; want 0 jobs and 1 dropped", len(jobs), len(r.dropped))
	}
}

func TestBoard404Or410YieldsErrorForThatCompanyAndRunsOthers(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			fixture := testkit.LoadFixture(t, "postings.json")
			r := newRig(t, []lever.Company{
				globalCompany("gone-co", "Gone Co"),
				globalCompany("live-co", "Live Co"),
			}, func(w http.ResponseWriter, req *http.Request, _ int) {
				if req.URL.Path == "/v0/postings/gone-co" {
					w.WriteHeader(status)
					return
				}
				writeText(t, w, fixture)
			}, nopRespond)

			batches, err := r.source.FetchCompanies(context.Background())
			if err != nil {
				t.Fatalf("FetchCompanies: %v", err)
			}
			if len(batches) != 2 {
				t.Fatalf("batches = %d, want 2", len(batches))
			}
			if batches[0].Err == nil || !errors.Is(batches[0].Err, lever.ErrBoardNotFound) || batches[0].Complete {
				t.Fatalf("first batch = %+v, want ErrBoardNotFound and incomplete", batches[0])
			}
			if batches[1].Err != nil || !batches[1].Complete || len(batches[1].Jobs) != 3 {
				t.Fatalf("second batch = %+v, want complete with 3 jobs", batches[1])
			}

			jobs, fetchErr := r.source.Fetch(context.Background())
			if fetchErr == nil || !errors.Is(fetchErr, lever.ErrBoardNotFound) || len(jobs) != 3 {
				t.Fatalf("Fetch = %d jobs, err = %v; want 3 jobs and ErrBoardNotFound", len(jobs), fetchErr)
			}
		})
	}
}

func TestMiddlePageFailureMakesCompanyUnsuccessful(t *testing.T) {
	r := newRig(t, []lever.Company{globalCompany("midfail-co", "MidFail Co")},
		func(w http.ResponseWriter, req *http.Request, _ int) {
			if req.URL.Query().Get("skip") == "0" {
				writeText(t, w, []byte(pageJSON(50, 1)))
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		}, nopRespond)

	batches, err := r.source.FetchCompanies(context.Background())

	if err != nil {
		t.Fatalf("FetchCompanies: %v", err)
	}
	if len(batches) != 1 || batches[0].Err == nil || batches[0].Complete || len(batches[0].Jobs) != 0 {
		t.Fatalf("batch = %+v, want error, incomplete, and no partial jobs", batches)
	}
}

func impatientClientConfig() etiquette.ClientConfig {
	cfg := etiquette.DefaultClientConfig("1.2.3")
	cfg.Timeout = 500 * time.Millisecond
	return cfg
}

func hangBeforeHeaders(_ http.ResponseWriter, r *http.Request) {
	<-r.Context().Done()
}

func hangInsideBody(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	if err := http.NewResponseController(w).Flush(); err != nil {
		return
	}
	<-r.Context().Done()
}

func TestPageThatTimesOutOnceIsRetriedOnceAtTheRateLimit(t *testing.T) {
	for name, hang := range map[string]http.HandlerFunc{
		"before the headers": hangBeforeHeaders,
		"inside the body":    hangInsideBody,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRigWith(t, impatientClientConfig(), []lever.Company{globalCompany("slow-co", "Slow Co")},
				func(w http.ResponseWriter, req *http.Request, call int) {
					switch {
					case req.URL.Query().Get("skip") == "0":
						writeText(t, w, []byte(pageJSON(50, 1)))
					case call == 2:
						hang(w, req)
					default:
						writeText(t, w, []byte(pageJSON(10, 51)))
					}
				}, nopRespond)

			batches, err := r.source.FetchCompanies(context.Background())

			if err != nil {
				t.Fatalf("FetchCompanies: %v", err)
			}
			if len(batches) != 1 || batches[0].Err != nil || !batches[0].Complete || len(batches[0].Jobs) != 60 {
				t.Fatalf("batches = %+v, want one complete company with 60 jobs", batches)
			}
			seen := r.globalHost.requests()
			if len(seen) != 3 || seen[2].query != seen[1].query {
				t.Fatalf("requests = %+v, want the second page requested twice", seen)
			}
			if gap := seen[2].at.Sub(seen[1].at); gap < 5*time.Second {
				t.Fatalf("gap before the retry = %v, want >= 5s", gap)
			}
		})
	}
}

func TestPageThatTimesOutTwiceFailsOnlyItsCompanyAndNamesThePage(t *testing.T) {
	r := newRigWith(t, impatientClientConfig(), []lever.Company{
		globalCompany("stuck-co", "Stuck Co"),
		globalCompany("live-co", "Live Co"),
	}, func(w http.ResponseWriter, req *http.Request, _ int) {
		switch {
		case req.URL.Path == "/v0/postings/live-co":
			writeText(t, w, []byte(pageJSON(3, 1)))
		case req.URL.Query().Get("skip") == "0":
			writeText(t, w, []byte(pageJSON(50, 1)))
		default:
			hangBeforeHeaders(w, req)
		}
	}, nopRespond)

	batches, err := r.source.FetchCompanies(context.Background())

	if err != nil {
		t.Fatalf("FetchCompanies: %v", err)
	}
	if len(batches) != 2 {
		t.Fatalf("batches = %d, want 2", len(batches))
	}
	stuck, live := batches[0], batches[1]
	if !errors.Is(stuck.Err, context.DeadlineExceeded) || stuck.Complete || len(stuck.Jobs) != 0 {
		t.Fatalf("stuck batch = %+v, want a timeout, incomplete and no jobs", stuck)
	}
	if !strings.Contains(stuck.Err.Error(), "page 2 of Stuck Co") {
		t.Errorf("error = %q, want it to name page 2 of Stuck Co", stuck.Err)
	}
	if live.Err != nil || !live.Complete || len(live.Jobs) != 3 {
		t.Fatalf("live batch = %+v, want complete with 3 jobs", live)
	}
	if got := len(r.globalHost.requests()); got != 4 {
		t.Fatalf("requests = %d, want 3 for Stuck Co and 1 for Live Co", got)
	}
}

func TestRetryAfterATimeoutCountsTowardTheRequestCap(t *testing.T) {
	const requestCap = 200
	companies := make([]lever.Company, 0, 20)
	for i := range 20 {
		companies = append(companies, globalCompany(fmt.Sprintf("co-%d", i), fmt.Sprintf("Co %d", i)))
	}
	r := newRigWith(t, impatientClientConfig(), companies,
		func(w http.ResponseWriter, req *http.Request, call int) {
			switch {
			case call == requestCap:
				hangBeforeHeaders(w, req)
			case req.URL.Query().Get("skip") == "450":
				writeText(t, w, []byte("[]"))
			default:
				writeText(t, w, []byte(pageJSON(50, 1)))
			}
		}, nopRespond)

	batches, err := r.source.FetchCompanies(context.Background())

	if err != nil {
		t.Fatalf("FetchCompanies: %v", err)
	}
	last := batches[len(batches)-1]
	if !errors.Is(last.Err, lever.ErrMaxRequests) || last.Complete {
		t.Fatalf("last batch err = %v, complete = %v; want ErrMaxRequests and incomplete", last.Err, last.Complete)
	}
	if got := len(r.globalHost.requests()); got != requestCap {
		t.Fatalf("requests = %d, want the cap of %d", got, requestCap)
	}
}

func TestPageIsNotRetriedWhenTheRunIsOver(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newRig(t, []lever.Company{globalCompany("slow-co", "Slow Co")},
		func(_ http.ResponseWriter, req *http.Request, _ int) {
			cancel()
			<-req.Context().Done()
		}, nopRespond)

	batches, err := r.source.FetchCompanies(ctx)

	if err != nil {
		t.Fatalf("FetchCompanies: %v", err)
	}
	if len(batches) != 1 || !errors.Is(batches[0].Err, context.Canceled) || batches[0].Complete {
		t.Fatalf("batches = %+v, want one canceled company", batches)
	}
	if got := len(r.globalHost.requests()); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestFirstPage200SecondPage304RequestsSecondPageAgainWithoutValidators(t *testing.T) {
	page1 := pageJSON(50, 1)
	page2 := pageJSON(10, 51)
	var page2Calls int
	r := newRig(t, []lever.Company{globalCompany("etag-co", "ETag Co")},
		func(w http.ResponseWriter, req *http.Request, _ int) {
			switch req.URL.Query().Get("skip") {
			case "0":
				w.Header().Set("ETag", `"p1-v1"`)
				writeText(t, w, []byte(page1))
			case "50":
				page2Calls++
				if page2Calls == 1 {
					w.Header().Set("ETag", `"p2-v1"`)
					writeText(t, w, []byte(page2))
					return
				}
				if req.Header.Get("If-None-Match") != "" {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				writeText(t, w, []byte(page2))
			}
		}, nopRespond)

	firstJobs, err := r.source.Fetch(context.Background())
	if err != nil || len(firstJobs) != 60 {
		t.Fatalf("first Fetch = %d jobs, %v; want 60", len(firstJobs), err)
	}

	batches, err := r.source.FetchCompanies(context.Background())
	if err != nil {
		t.Fatalf("second FetchCompanies: %v", err)
	}
	if len(batches) != 1 || batches[0].Err != nil || !batches[0].Complete || len(batches[0].Jobs) != 60 {
		t.Fatalf("second batch = %+v, want complete with 60 jobs", batches)
	}
	reqs := r.globalHost.requests()
	last := reqs[len(reqs)-1]
	if last.query != "mode=json&skip=50&limit=50" || last.ifNoneMatch != "" {
		t.Fatalf("re-fetch request = %+v, want skip=50 without If-None-Match", last)
	}
}

func TestAllPages304ReturnsNoJobsNoErrorAndNotComplete(t *testing.T) {
	page1 := pageJSON(50, 1)
	page2 := pageJSON(10, 51)
	r := newRig(t, []lever.Company{globalCompany("cached-co", "Cached Co")},
		func(w http.ResponseWriter, req *http.Request, _ int) {
			if req.Header.Get("If-None-Match") != "" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			switch req.URL.Query().Get("skip") {
			case "0":
				w.Header().Set("ETag", `"p1"`)
				writeText(t, w, []byte(page1))
			case "50":
				w.Header().Set("ETag", `"p2"`)
				writeText(t, w, []byte(page2))
			}
		}, nopRespond)

	if warmJobs, err := r.source.Fetch(context.Background()); err != nil || len(warmJobs) != 60 {
		t.Fatalf("warm Fetch = %d jobs, %v; want 60", len(warmJobs), err)
	}

	batches, err := r.source.FetchCompanies(context.Background())
	if err != nil {
		t.Fatalf("second FetchCompanies: %v", err)
	}
	if len(batches) != 1 || batches[0].Err != nil || batches[0].Complete || len(batches[0].Jobs) != 0 {
		t.Fatalf("batch = %+v, want nil err, Complete=false, 0 jobs", batches)
	}
}

func TestEndlessBoardStopsAtMaxPagesAndIsUnsuccessful(t *testing.T) {
	r := newRig(t, []lever.Company{globalCompany("endless-co", "Endless Co")},
		func(w http.ResponseWriter, req *http.Request, _ int) {
			skip, err := strconv.Atoi(req.URL.Query().Get("skip"))
			if err != nil {
				t.Errorf("skip = %q: %v", req.URL.Query().Get("skip"), err)
			}
			writeText(t, w, []byte(pageJSON(50, skip+1)))
		}, nopRespond)

	batches, err := r.source.FetchCompanies(context.Background())

	if err != nil {
		t.Fatalf("FetchCompanies: %v", err)
	}
	if len(batches) != 1 || !errors.Is(batches[0].Err, lever.ErrMaxPagesReached) ||
		batches[0].Complete || len(batches[0].Jobs) != 0 {
		t.Fatalf("batch = %+v, want ErrMaxPagesReached, incomplete, 0 jobs", batches)
	}
	if got := len(r.globalHost.requests()); got != lever.MaxPagesPerCompany {
		t.Fatalf("requests = %d, want MaxPagesPerCompany (%d)", got, lever.MaxPagesPerCompany)
	}
}

func TestFirstPage304SecondPage200RefetchesFirstPageWithoutValidators(t *testing.T) {
	page1 := pageJSON(50, 1)
	page2 := pageJSON(10, 51)
	page2Updated := pageJSON(12, 51)
	var runCount int
	r := newRig(t, []lever.Company{globalCompany("mixed-co", "Mixed Co")},
		func(w http.ResponseWriter, req *http.Request, _ int) {
			switch req.URL.Query().Get("skip") {
			case "0":
				if runCount == 2 && req.Header.Get("If-None-Match") != "" {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				w.Header().Set("ETag", `"p1"`)
				writeText(t, w, []byte(page1))
			case "50":
				if runCount == 1 {
					w.Header().Set("ETag", `"p2-v1"`)
					writeText(t, w, []byte(page2))
					return
				}
				w.Header().Set("ETag", `"p2-v2"`)
				writeText(t, w, []byte(page2Updated))
			}
		}, nopRespond)

	runCount = 1
	if firstJobs, err := r.source.Fetch(context.Background()); err != nil || len(firstJobs) != 60 {
		t.Fatalf("first Fetch = %d jobs, %v; want 60", len(firstJobs), err)
	}

	runCount = 2
	batches, err := r.source.FetchCompanies(context.Background())
	if err != nil {
		t.Fatalf("second FetchCompanies: %v", err)
	}
	if len(batches) != 1 || batches[0].Err != nil || !batches[0].Complete || len(batches[0].Jobs) != 62 {
		t.Fatalf("second batch = %+v, want complete with 62 jobs", batches)
	}
}

func TestFetchRespectsRetryAfterAndStopsOnMaxRequests(t *testing.T) {
	limited := true
	r := newRig(t, []lever.Company{globalCompany("rate-co", "Rate Co")},
		func(w http.ResponseWriter, _ *http.Request, _ int) {
			if limited {
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			writeText(t, w, []byte("[]"))
		}, nopRespond)

	if jobs, err := r.source.Fetch(context.Background()); !errors.Is(err, lever.ErrRateLimited) || len(jobs) != 0 {
		t.Fatalf("first Fetch = %d jobs, err = %v; want ErrRateLimited", len(jobs), err)
	}
	r.clock.Advance(30 * time.Second)
	if jobs, err := r.source.Fetch(context.Background()); !errors.Is(err, lever.ErrRateLimited) || len(jobs) != 0 {
		t.Fatalf("blocked Fetch = %d jobs, err = %v; want ErrRateLimited", len(jobs), err)
	}
	if got := len(r.globalHost.requests()); got != 1 {
		t.Fatalf("requests = %d, want 1 while blocked", got)
	}
	r.clock.Advance(31 * time.Second)
	limited = false
	if jobs, err := r.source.Fetch(context.Background()); err != nil || len(jobs) != 0 {
		t.Fatalf("unblocked Fetch = %v, %v; want empty nil", jobs, err)
	}
}

func TestFetchStopsAtMaxRequestsPerRun(t *testing.T) {
	companies := make([]lever.Company, 0, 25)
	for i := range 25 {
		companies = append(companies, globalCompany(fmt.Sprintf("co-%d", i), fmt.Sprintf("Co %d", i)))
	}
	r := newRig(t, companies, func(w http.ResponseWriter, req *http.Request, _ int) {
		skip, err := strconv.Atoi(req.URL.Query().Get("skip"))
		if err != nil {
			t.Errorf("skip = %q: %v", req.URL.Query().Get("skip"), err)
		}
		if skip < 450 {
			writeText(t, w, []byte(pageJSON(50, skip+1)))
			return
		}
		writeText(t, w, []byte("[]"))
	}, nopRespond)

	batches, err := r.source.FetchCompanies(context.Background())

	if err != nil {
		t.Fatalf("FetchCompanies: %v", err)
	}
	last := batches[len(batches)-1]
	if !errors.Is(last.Err, lever.ErrMaxRequests) || last.Complete {
		t.Fatalf("last batch = %+v, want ErrMaxRequests and incomplete", last)
	}
}

func TestNewSourceAndLoadCompaniesRejectInvalidInputs(t *testing.T) {
	client := etiquette.NewClient(etiquette.DefaultClientConfig(""), testkit.NewFakeClock(testStart), nil)
	clock := testkit.NewFakeClock(testStart)
	classifier := testClassifier(t)

	for name, cfg := range map[string]lever.Config{
		"no client":     {Clock: clock, Classifier: classifier},
		"no clock":      {Classifier: classifier},
		"no classifier": {Clock: clock},
	} {
		usedClient := client
		if name == "no client" {
			usedClient = nil
		}
		if src, err := lever.NewSource(usedClient, cfg); !errors.Is(err, lever.ErrInvalidConfig) || src != nil {
			t.Errorf("%s: src = %v, err = %v; want ErrInvalidConfig", name, src, err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := lever.LoadCompanies(ctx, "any.yaml"); !errors.Is(err, context.Canceled) || len(got) != 0 {
		t.Errorf("canceled LoadCompanies = %v, %v; want context.Canceled", got, err)
	}
	if got, err := lever.LoadCompanies(context.Background(), filepath.Join(t.TempDir(), "missing.yaml")); err == nil || len(got) != 0 {
		t.Errorf("missing file LoadCompanies = %v, %v; want error", got, err)
	}
	badFile := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(badFile, []byte("companies: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := lever.LoadCompanies(context.Background(), badFile); !errors.Is(err, lever.ErrInvalidConfig) || len(got) != 0 {
		t.Errorf("invalid yaml LoadCompanies = %v, %v; want ErrInvalidConfig", got, err)
	}
}

func TestFetchRejectsMalformedResponsesAndDropsUnknownCountries(t *testing.T) {
	badBodies := []string{
		"",
		"null",
		"not json",
		`[{"id":"","text":"A","hostedUrl":"https://jobs.example/1","createdAt":1797589800000}]`,
	}
	for i, body := range badBodies {
		t.Run(fmt.Sprintf("bad-%d", i), func(t *testing.T) {
			r := newRig(t, []lever.Company{globalCompany("bad-co", "")},
				func(w http.ResponseWriter, _ *http.Request, _ int) {
					writeText(t, w, []byte(body))
				}, nopRespond)
			if jobs, err := r.source.Fetch(context.Background()); !errors.Is(err, lever.ErrUnexpected) || len(jobs) != 0 {
				t.Fatalf("Fetch = %v, %v; want ErrUnexpected", jobs, err)
			}
		})
	}

	r := newRig(t, []lever.Company{globalCompany("unknown-country-co", "")},
		func(w http.ResponseWriter, _ *http.Request, _ int) {
			item := postingJSON(1, "on-site", "ZZ", "Unknownland",
				`,"categories":{"allLocations":["Unknownland"]}`)
			writeText(t, w, []byte("["+item+"]"))
		}, nopRespond)
	jobs, err := r.source.Fetch(context.Background())
	if err != nil || len(jobs) != 0 || len(r.dropped) != 1 || r.dropped[0].reason != domain.ReasonCountryUnknown {
		t.Fatalf("jobs = %v, dropped = %+v, err = %v; want country-unknown drop", jobs, r.dropped, err)
	}
}

func TestOnDropLocationReportsTheLocationTextAndTheReasonOfEachDroppedPosting(t *testing.T) {
	body := "[" + postingJSON(1, "remote", "US", "Remote - United States", "") + "," +
		postingJSON(2, "remote", "BR", "Remote - Brazil", "") + "," +
		postingJSON(3, "unspecified", "BR", "Sao Paulo", "") + "," +
		postingJSON(4, "on-site", "ZZ", "Unknownland", "") + "]"
	r := newRig(t, []lever.Company{globalCompany("loc-co", "Loc Co")},
		func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte(body))
		}, nopRespond)

	jobs, err := r.source.Fetch(context.Background())
	if err != nil || len(jobs) != 2 {
		t.Fatalf("Fetch = %d jobs, %v; want 2 jobs", len(jobs), err)
	}

	want := []droppedLocation{
		{"Remote - United States", domain.ReasonRemoteNotOpenToBrazil},
		{"Unknownland", domain.ReasonCountryUnknown},
	}
	if len(r.locations) != len(want) || r.locations[0] != want[0] || r.locations[1] != want[1] {
		t.Fatalf("locations = %+v, want %+v", r.locations, want)
	}
}

func TestFetchBuildsBodyFromDescriptionListsSalaryAndAdditionalInOrder(t *testing.T) {
	cases := map[string]struct {
		extra    string
		wantBody string
	}{
		"all parts in order when descriptionBody adds new text": {
			extra: `,"descriptionPlain":"Company introduction.",` +
				`"descriptionBody":"<p>Build <strong>Go</strong> &amp; SQL services.</p>",` +
				`"lists":[{"text":"Requirements","content":"<ul><li>Senior experience</li><li>Write tests</li></ul>"},` +
				`{"text":"Nice to have","content":"<p>Docker</p>"}],` +
				`"salaryDescriptionPlain":"USD 90000 to 120000 per year.",` +
				`"additionalPlain":"Apply in English."`,
			wantBody: "Company introduction.\n\n" +
				"Build Go & SQL services.\n\n" +
				"Requirements\nSenior experience\nWrite tests\n\n" +
				"Nice to have\nDocker\n\n" +
				"USD 90000 to 120000 per year.\n\n" +
				"Apply in English.",
		},
		"skips descriptionBody when descriptionPlain already contains it": {
			extra: `,"descriptionPlain":"Company introduction.\nBuild Go & SQL services.",` +
				`"descriptionBody":"<p>Build <strong>Go</strong> &amp; SQL services.</p>",` +
				`"lists":[{"text":"Stack","content":"<ul><li>Go</li></ul>"}]`,
			wantBody: "Company introduction.\nBuild Go & SQL services.\n\nStack\nGo",
		},
		"uses descriptionBody when descriptionPlain is empty": {
			extra: `,"descriptionPlain":"",` +
				`"descriptionBody":"<h2>Role</h2><p>Backend services &amp; APIs.</p>",` +
				`"additionalPlain":"Remote role."`,
			wantBody: "Role\n\nBackend services & APIs.\n\nRemote role.",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			item := postingJSON(1, "remote", "BR", "Remote - Brazil", tc.extra)
			r := newRig(t, []lever.Company{globalCompany("body-co", "Body Co")},
				func(w http.ResponseWriter, _ *http.Request, _ int) {
					writeText(t, w, []byte("["+item+"]"))
				}, nopRespond)

			jobs, err := r.source.Fetch(context.Background())

			if err != nil || len(jobs) != 1 {
				t.Fatalf("Fetch = %d jobs, err = %v; want 1 job", len(jobs), err)
			}
			if jobs[0].Body != tc.wantBody {
				t.Fatalf("Body = %q, want %q", jobs[0].Body, tc.wantBody)
			}
		})
	}
}

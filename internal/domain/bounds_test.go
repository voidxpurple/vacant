package domain_test

import (
	"errors"
	"strings"
	"testing"

	"vacant/internal/domain"
)

const postBudget = 4000

const fixedPartAndCatalogFieldsWithoutStack = 448

type boundedField struct {
	name   string
	max    int
	reason domain.RejectionReason
	set    func(*domain.JobCandidate, string)
	get    func(domain.Job) string
}

func boundedFields() []boundedField {
	return []boundedField{
		{"title", domain.MaxTitleLength, domain.ReasonTitleTooLong,
			func(c *domain.JobCandidate, v string) { c.Title = v },
			func(j domain.Job) string { return j.Title() }},
		{"company", domain.MaxCompanyLength, domain.ReasonCompanyTooLong,
			func(c *domain.JobCandidate, v string) { c.Company = v },
			func(j domain.Job) string { return j.Company() }},
		{"source name", domain.MaxSourceNameLength, domain.ReasonSourceNameTooLong,
			func(c *domain.JobCandidate, v string) { c.SourceName = v },
			func(j domain.Job) string { return j.SourceName() }},
		{"summary", domain.MaxSummaryLength, domain.ReasonSummaryTooLong,
			func(c *domain.JobCandidate, v string) { c.Summary = v },
			func(j domain.Job) string { return j.Summary() }},
	}
}

func linkOfLength(prefix string, n int) string {
	return prefix + strings.Repeat("a", n-len(prefix))
}

func linkFields() []boundedField {
	return []boundedField{
		{"source URL", domain.MaxSourceURLLength, domain.ReasonSourceURLTooLong,
			func(c *domain.JobCandidate, v string) { c.SourceURL = v },
			func(j domain.Job) string { return j.SourceURL() }},
		{"apply link", domain.MaxApplyLinkLength, domain.ReasonApplyLinkTooLong,
			func(c *domain.JobCandidate, v string) { c.ApplyLink = v },
			func(j domain.Job) string { return j.ApplyLink() }},
	}
}

func build(t *testing.T, c domain.JobCandidate) domain.Job {
	t.Helper()
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

func rejectWith(t *testing.T, c domain.JobCandidate, want domain.RejectionReason) {
	t.Helper()
	wantReason(t, reject(t, c), want)
}

func wantReason(t *testing.T, err error, want domain.RejectionReason) {
	t.Helper()
	var je *domain.JobError
	if !errors.As(err, &je) || je.Reason != want {
		t.Fatalf("error = %v, want reason %s", err, want)
	}
}

func TestTextFieldsAcceptTheirMaximum(t *testing.T) {
	for _, f := range boundedFields() {
		t.Run(f.name, func(t *testing.T) {
			c := validCandidate(t)
			f.set(&c, strings.Repeat("a", f.max))
			job, err := domain.NewJob(c)
			if err != nil {
				t.Fatalf("NewJob: %v", err)
			}
			if got := len(f.get(job)); got != f.max {
				t.Fatalf("stored length = %d, want %d", got, f.max)
			}
		})
	}
}

func TestTextFieldsRejectOneUnitOver(t *testing.T) {
	for _, f := range boundedFields() {
		t.Run(f.name, func(t *testing.T) {
			c := validCandidate(t)
			f.set(&c, strings.Repeat("a", f.max+1))
			rejectWith(t, c, f.reason)
		})
	}
}

func TestLinksAcceptTheirMaximumAndRejectOneUnitOver(t *testing.T) {
	for _, f := range linkFields() {
		t.Run(f.name, func(t *testing.T) {
			c := validCandidate(t)
			f.set(&c, linkOfLength("https://jobs.example/", f.max))
			if got := len(f.get(build(t, c))); got != f.max {
				t.Fatalf("stored length = %d, want %d", got, f.max)
			}
			f.set(&c, linkOfLength("https://jobs.example/", f.max+1))
			rejectWith(t, c, f.reason)
		})
	}
}

func TestLengthIsCountedInUTF16CodeUnits(t *testing.T) {
	emoji := "😀"
	c := validCandidate(t)
	c.Company = strings.Repeat(emoji, domain.MaxCompanyLength/2)
	build(t, c)
	c.Company += emoji
	rejectWith(t, c, domain.ReasonCompanyTooLong)
}

func TestLengthIgnoresSurroundingSpace(t *testing.T) {
	c := validCandidate(t)
	c.Company = "  " + strings.Repeat("a", domain.MaxCompanyLength) + "  "
	build(t, c)
}

func TestLinksAreStoredInASCII(t *testing.T) {
	c := validCandidate(t)
	cedilla, tilde := string(rune(0xe7)), string(rune(0xe3))
	c.SourceURL = "https://jobs.example/vagas/programa" + cedilla + tilde + "o?q=a" + cedilla + tilde + "o"
	c.ApplyLink = "https://jobs.example/apply/s" + tilde + "o-paulo"
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if got, want := job.SourceURL(), "https://jobs.example/vagas/programa%C3%A7%C3%A3o?q=a%C3%A7%C3%A3o"; got != want {
		t.Fatalf("SourceURL = %q, want %q", got, want)
	}
	if got, want := job.ApplyLink(), "https://jobs.example/apply/s%C3%A3o-paulo"; got != want {
		t.Fatalf("ApplyLink = %q, want %q", got, want)
	}
}

func TestTheBoundIsCountedOnTheStoredLink(t *testing.T) {
	c := validCandidate(t)
	prefix := "https://jobs.example/"
	c.ApplyLink = prefix + strings.Repeat(string(rune(0xe3)), (domain.MaxApplyLinkLength-len(prefix))/6+1)
	rejectWith(t, c, domain.ReasonApplyLinkTooLong)
}

func TestApplyLinkLosesTrackingParametersOnly(t *testing.T) {
	c := validCandidate(t)
	c.ApplyLink = "https://jobs.example/apply/7?utm_source=feed&id=7&gclid=x&ref=a%20b&UTM_medium=m#top"
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if got, want := job.ApplyLink(), "https://jobs.example/apply/7?id=7&ref=a%20b#top"; got != want {
		t.Fatalf("ApplyLink = %q, want %q", got, want)
	}
}

func TestApplyLinkWithOnlyTrackingParametersHasNoQuery(t *testing.T) {
	c := validCandidate(t)
	c.ApplyLink = "https://jobs.example/apply/7?utm_source=feed&fbclid=1"
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if got, want := job.ApplyLink(), "https://jobs.example/apply/7"; got != want {
		t.Fatalf("ApplyLink = %q, want %q", got, want)
	}
}

func TestSourceURLKeepsItsTrackingParameters(t *testing.T) {
	job, err := domain.NewJob(validCandidate(t))
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if got, want := job.SourceURL(), "https://jobs.example/jobs/1?utm_source=feed"; got != want {
		t.Fatalf("SourceURL = %q, want %q", got, want)
	}
}

func TestApplyLinkMustBeAWebLink(t *testing.T) {
	for _, raw := range []string{"ftp://jobs.example/a", "not a url", "/relative/path"} {
		c := validCandidate(t)
		c.ApplyLink = raw
		rejectWith(t, c, domain.ReasonApplyLinkInvalid)
	}
}

func TestApplyLinkAndSummaryAreOptional(t *testing.T) {
	job, err := domain.NewJob(validCandidate(t))
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if job.ApplyLink() != "" || job.Summary() != "" {
		t.Fatalf("apply link %q and summary %q, want both empty", job.ApplyLink(), job.Summary())
	}
}

func TestSummaryHoldsFifteenHundredUnits(t *testing.T) {
	if domain.MaxSummaryLength != 1500 {
		t.Fatalf("summary bound = %d, want 1500", domain.MaxSummaryLength)
	}
}

func TestMaximumsFitTheBudgetOfThePost(t *testing.T) {
	stack := 0
	for _, l := range domain.ProgrammingLanguages() {
		stack += len(string(l)) + 2
	}
	shown := domain.MaxCompanyLength + domain.MaxSourceNameLength +
		domain.MaxSourceURLLength + domain.MaxApplyLinkLength + domain.MaxSummaryLength
	total := fixedPartAndCatalogFieldsWithoutStack + stack + shown
	if total > postBudget {
		t.Fatalf("fixed part and catalog fields without the stack (%d) + every language of the catalog with its separator (%d) + the five unbounded fields at their maximum (%d) = %d, budget = %d",
			fixedPartAndCatalogFieldsWithoutStack, stack, shown, total, postBudget)
	}
}

func TestNewReasonsAreListed(t *testing.T) {
	listed := map[domain.RejectionReason]bool{}
	for _, r := range domain.RejectionReasons() {
		listed[r] = true
	}
	for _, want := range []domain.RejectionReason{
		domain.ReasonTitleTooLong, domain.ReasonCompanyTooLong,
		domain.ReasonSourceNameTooLong, domain.ReasonSourceURLTooLong,
		domain.ReasonApplyLinkTooLong, domain.ReasonApplyLinkInvalid,
		domain.ReasonSummaryTooLong,
	} {
		if !listed[want] {
			t.Fatalf("RejectionReasons lacks %q", want)
		}
	}
}

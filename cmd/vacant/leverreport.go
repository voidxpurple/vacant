package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/lever"
	"vacant/internal/app"
	"vacant/internal/domain"
)

const (
	leverReportCommand    = "lever-report"
	maxLocationsPerReason = 5
)

const leverReportUsage = `usage: vacant lever-report [-locations] [-site NAME[,NAME...]]

Fetches every company of config/lever-companies.yaml with the Lever adapter and
prints, for each company, the postings read, the postings kept and the postings
dropped for each rejection reason, then one total line. It sends real requests
at one per five seconds for each host. It writes nothing and needs no token.

  -site NAME[,NAME...]
        only the companies with these site names, as written in the list,
        separated by commas. The total line and -locations cover only them.
        A name that is not in the list exits with code 2 and sends no request.

  -locations
        also print, for each rejection reason, up to five distinct location
        texts of dropped postings with their count. These texts are third-party
        data for your screen only. They must not be pasted into an issue or a pull request.
`

type leverReportDeps struct {
	CompaniesPath string
	AliasesPath   string
	Client        *etiquette.Client
	Clock         app.Clock
	GlobalBaseURL string
	EUBaseURL     string
}

func productionLeverReportDeps() leverReportDeps {
	return newLeverReportDeps(systemClock{}, scheduler.Sleep(etiquette.SleepContext))
}

func newLeverReportDeps(clock app.Clock, sleep scheduler.Sleep) leverReportDeps {
	return leverReportDeps{
		CompaniesPath: leverCompaniesPath,
		AliasesPath:   classifierAliasesPath,
		Client:        newSourceClient(clock, sleep),
		Clock:         clock,
	}
}

type leverTally struct {
	kept      int
	drops     map[domain.RejectionReason]int
	locations map[domain.RejectionReason]map[string]int
}

func newLeverTally() *leverTally {
	return &leverTally{
		drops:     map[domain.RejectionReason]int{},
		locations: map[domain.RejectionReason]map[string]int{},
	}
}

func (t *leverTally) dropped() int {
	total := 0
	for _, count := range t.drops {
		total += count
	}
	return total
}

func (t *leverTally) read() int {
	return t.kept + t.dropped()
}

func (t *leverTally) addLocation(location string, reason domain.RejectionReason) {
	if t.locations[reason] == nil {
		t.locations[reason] = map[string]int{}
	}
	t.locations[reason][location]++
}

func (t *leverTally) merge(other *leverTally) {
	t.kept += other.kept
	for reason, count := range other.drops {
		t.drops[reason] += count
	}
	for reason, texts := range other.locations {
		for text, count := range texts {
			if t.locations[reason] == nil {
				t.locations[reason] = map[string]int{}
			}
			t.locations[reason][text] += count
		}
	}
}

func (t *leverTally) dropSummary() string {
	reasons := make([]string, 0, len(t.drops))
	for reason := range t.drops {
		reasons = append(reasons, string(reason))
	}
	slices.Sort(reasons)
	var b strings.Builder
	for _, reason := range reasons {
		fmt.Fprintf(&b, " %s=%d", reason, t.drops[domain.RejectionReason(reason)])
	}
	return b.String()
}

type reportWriter struct {
	out io.Writer
	err error
}

func (w *reportWriter) line(format string, args ...any) {
	if w.err != nil {
		return
	}
	w.err = writeAll(w.out, fmt.Sprintf(format+"\n", args...))
}

func writeAll(w io.Writer, text string) error {
	written, err := io.WriteString(w, text)
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if written != len(text) {
		return io.ErrShortWrite
	}
	return nil
}

func runLeverReport(
	ctx context.Context, args []string, deps leverReportDeps, stdout, stderr io.Writer,
) int {
	flags := flag.NewFlagSet(leverReportCommand, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		if err := writeAll(stderr, leverReportUsage); err != nil {
			return
		}
	}
	showLocations := flags.Bool("locations", false, "")
	sites := flags.String("site", "", "")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	companies, classifier, err := loadLeverReportInputs(ctx, deps)
	if err != nil {
		reportFailure(stderr, err)
		return 1
	}
	if *sites != "" {
		companies, err = selectLeverSites(companies, *sites)
		if err != nil {
			reportFailure(stderr, err)
			flags.Usage()
			return 2
		}
	}

	out := &reportWriter{out: stdout}
	total := newLeverTally()
	failed := 0
	for _, company := range companies {
		tally, err := collectLeverCompany(ctx, deps, classifier, company, *showLocations)
		if ctxErr := ctx.Err(); ctxErr != nil {
			reportFailure(stderr, fmt.Errorf("lever report: %w", ctxErr))
			return 1
		}
		if err != nil {
			failed++
			out.line("site=%s instance=%s error=%s%s", company.Site, company.Instance, err, capNote(err))
			continue
		}
		out.line("site=%s instance=%s read=%d kept=%d dropped=%d%s",
			company.Site, company.Instance, tally.read(), tally.kept, tally.dropped(), tally.dropSummary())
		total.merge(tally)
	}
	out.line("total companies=%d failed=%d read=%d kept=%d dropped=%d%s",
		len(companies), failed, total.read(), total.kept, total.dropped(), total.dropSummary())
	if *showLocations {
		printLeverLocations(out, total)
	}
	if out.err != nil {
		reportFailure(stderr, fmt.Errorf("write the report: %w", out.err))
		return 1
	}
	return 0
}

func selectLeverSites(companies []lever.Company, names string) ([]lever.Company, error) {
	wanted := map[string]bool{}
	for name := range strings.SplitSeq(names, ",") {
		name = strings.TrimSpace(name)
		if !slices.ContainsFunc(companies, func(c lever.Company) bool { return c.Site == name }) {
			return nil, fmt.Errorf("site %q is not in the list of Lever companies", name)
		}
		wanted[name] = true
	}
	return slices.DeleteFunc(slices.Clone(companies), func(c lever.Company) bool {
		return !wanted[c.Site]
	}), nil
}

func reportFailure(stderr io.Writer, err error) {
	if writeErr := writeAll(stderr, fmt.Sprintf("lever-report: %v\n", err)); writeErr != nil {
		return
	}
}

func loadLeverReportInputs(ctx context.Context, deps leverReportDeps) ([]lever.Company, *app.Classifier, error) {
	companies, err := lever.LoadCompanies(ctx, deps.CompaniesPath)
	if err != nil {
		return nil, nil, fmt.Errorf("lever companies: %w", err)
	}
	aliases, err := config.LoadClassifierAliases(ctx, deps.AliasesPath)
	if err != nil {
		return nil, nil, fmt.Errorf("lever classifier aliases: %w", err)
	}
	classifier, err := app.NewClassifier(aliases)
	if err != nil {
		return nil, nil, fmt.Errorf("lever classifier: %w", err)
	}
	return companies, classifier, nil
}

func collectLeverCompany(
	ctx context.Context, deps leverReportDeps, classifier *app.Classifier, company lever.Company, withLocations bool,
) (*leverTally, error) {
	tally := newLeverTally()
	cfg := lever.Config{
		Companies:     []lever.Company{company},
		Classifier:    classifier,
		Clock:         deps.Clock,
		GlobalBaseURL: deps.GlobalBaseURL,
		EUBaseURL:     deps.EUBaseURL,
		OnDrop: func(_ string, reason domain.RejectionReason) {
			tally.drops[reason]++
		},
	}
	if withLocations {
		cfg.OnDropLocation = tally.addLocation
	}
	source, err := lever.NewSource(deps.Client, cfg)
	if err != nil {
		return nil, fmt.Errorf("lever source: %w", err)
	}
	batches, err := source.FetchCompanies(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch lever: %w", err)
	}
	if len(batches) != 1 {
		return nil, fmt.Errorf("lever returned %d batches, want 1", len(batches))
	}
	if batches[0].Err != nil {
		return nil, batches[0].Err
	}
	tally.kept = len(batches[0].Jobs)
	return tally, nil
}

func capNote(err error) string {
	switch {
	case errors.Is(err, lever.ErrMaxPagesReached):
		return fmt.Sprintf(" (cap reached: maximum pages per company (%d))", lever.MaxPagesPerCompany)
	case errors.Is(err, lever.ErrMaxRequests):
		return " (cap reached: maximum requests per run)"
	default:
		return ""
	}
}

func printLeverLocations(out *reportWriter, total *leverTally) {
	reasons := make([]string, 0, len(total.locations))
	for reason := range total.locations {
		reasons = append(reasons, string(reason))
	}
	slices.Sort(reasons)
	for _, reason := range reasons {
		counts := total.locations[domain.RejectionReason(reason)]
		texts := make([]string, 0, len(counts))
		for text := range counts {
			texts = append(texts, text)
		}
		slices.SortFunc(texts, func(a, b string) int {
			if counts[a] != counts[b] {
				return counts[b] - counts[a]
			}
			return strings.Compare(a, b)
		})
		out.line("locations of %s:", reason)
		for _, text := range texts[:min(len(texts), maxLocationsPerReason)] {
			out.line("  %d %q", counts[text], text)
		}
	}
}

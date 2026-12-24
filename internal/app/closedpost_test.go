package app_test

import (
	"errors"
	"strings"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func globexJob(t *testing.T, company string) domain.Job {
	t.Helper()
	return jobWith(t, func(c *domain.JobCandidate) {
		c.Company = company
		c.Language = languageOf(t, "en")
		c.Level, c.Area = domain.LevelSenior, domain.AreaFrontend
		c.Location = domain.RemoteLocation(domain.WorldwideScope())
		c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageTypeScript}
	})
}

func renderClosed(t *testing.T, renderer app.PostRenderer, job domain.Job) app.Post {
	t.Helper()
	post, err := renderer.RenderClosed(job, domain.LanguageEvaluation{})
	if err != nil {
		t.Fatalf("RenderClosed: %v", err)
	}
	return post
}

func TestRenderClosedPutsTheMarkerAndASpaceBeforeTheTitle(t *testing.T) {
	renderer := rendererFor(t, englishMessages())

	post := renderClosed(t, renderer, globexJob(t, "Globex"))

	want := "[Closed] [EN · Worldwide] L-senior · T-frontend · TypeScript | Globex"
	if post.Title != want {
		t.Fatalf("title = %q, want %q", post.Title, want)
	}
}

func TestRenderClosedUsesTheMarkerOfTheBundle(t *testing.T) {
	messages := englishMessages()
	messages[app.MessageTitleClosed] = "[Encerrada]"
	renderer := rendererFor(t, messages)

	post := renderClosed(t, renderer, globexJob(t, "Globex"))

	if !strings.HasPrefix(post.Title, "[Encerrada] [EN · Worldwide]") {
		t.Fatalf("title = %q, want the pt-BR marker first", post.Title)
	}
}

func TestRenderClosedCutsTheCompanyToKeepTheTitleAtOneHundredUnits(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := globexJob(t, "Global Exchange of Industrial Software Engineering Partners")

	post := renderClosed(t, renderer, job)

	want := "[Closed] [EN · Worldwide] L-senior · T-frontend · TypeScript | Global Exchange of Industrial Softwa…"
	if post.Title != want || units(post.Title) != maxTitleUnits {
		t.Fatalf("title = %q (%d units), want %q (100 units)", post.Title, units(post.Title), want)
	}
}

func TestRenderClosedKeepsTheMarkerWholeWhenTheMarkerIsAtTheLimit(t *testing.T) {
	messages := englishMessages()
	messages[app.MessageTitleClosed] = "[Encerradax]"
	renderer := rendererFor(t, messages)
	job := globexJob(t, strings.Repeat("C", domain.MaxCompanyLength))

	post := renderClosed(t, renderer, job)

	if units(post.Title) > maxTitleUnits || !strings.HasPrefix(post.Title, "[Encerradax] [EN · Worldwide] L-senior · T-frontend · TypeScript | ") {
		t.Fatalf("title = %q (%d units), want at most 100 with the marker and the template whole", post.Title, units(post.Title))
	}
}

func TestRenderClosedStartsTheBodyWithTheNoticeAndMentionsNoRole(t *testing.T) {
	renderer := rendererFor(t, englishMessages())

	post := renderClosed(t, renderer, globexJob(t, "Globex"))

	if !strings.HasPrefix(post.Body, "This job is no longer available.\nRole: Backend Developer\nCompany: Globex") {
		t.Fatalf("body = %q, want the notice line, then the first field", post.Body)
	}
	if strings.Contains(post.Body, "<@") {
		t.Fatalf("body = %q, want no role mention", post.Body)
	}
}

func TestRenderClosedKeepsTheBodyInsideTheLimitAndTheApplyLinkWhole(t *testing.T) {
	renderer := rendererFor(t, longestLabels())
	job, evaluation := maximumJob(t)

	post, err := renderer.RenderClosed(job, evaluation)
	if err != nil {
		t.Fatalf("RenderClosed: %v", err)
	}

	if units(post.Body) > maxBodyUnits || units(post.Title) > maxTitleUnits {
		t.Fatalf("title %d units and body %d units, want at most 100 and 4000", units(post.Title), units(post.Body))
	}
	for _, whole := range []string{job.ApplyLink(), job.SourceURL(), job.Summary()} {
		if !strings.Contains(post.Body, whole) {
			t.Fatalf("body = %q, want %q whole", post.Body, whole)
		}
	}
}

func TestRenderClosedClassicKeepsTheBodyInsideTheClassicLimitAndTheLinksWhole(t *testing.T) {
	renderer := rendererFor(t, longestLabels())
	job, evaluation := maximumJob(t)

	post, err := renderer.RenderClosedClassic(job, evaluation)
	if err != nil {
		t.Fatalf("RenderClosedClassic: %v", err)
	}

	if units(post.Body) > maxClassicBodyUnits || units(post.Title) > maxTitleUnits {
		t.Fatalf("title %d units and body %d units, want at most 100 and 2000", units(post.Title), units(post.Body))
	}
	if !strings.HasPrefix(post.Title, "[Closed] ") || !strings.HasPrefix(post.Body, "This job is no longer available.\n") {
		t.Fatalf("post = %+v, want the marker and the notice first", post)
	}
	for _, whole := range []string{job.ApplyLink(), job.SourceURL(), strings.Repeat("w", 69) + "PHP, Ruby"} {
		if !strings.Contains(post.Body, whole) {
			t.Fatalf("body = %q, want %q whole", post.Body, whole)
		}
	}
}

func TestRenderClosedKeepsTheTags(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := globexJob(t, "Globex")

	closed := renderClosed(t, renderer, job)

	open := render(t, renderer, job, domain.LanguageEvaluation{})
	if strings.Join(closed.Tags, ",") != strings.Join(open.Tags, ",") {
		t.Fatalf("closed = %+v, want the tags %v", closed, open.Tags)
	}
}

func TestNewPostRendererRequiresTheMarkerAndTheNotice(t *testing.T) {
	for _, key := range []string{app.MessageTitleClosed, app.MessageNoticeGone} {
		messages := englishMessages()
		delete(messages, key)

		renderer, err := app.NewPostRenderer(messages)
		if !errors.Is(err, app.ErrMissingMessage) {
			t.Fatalf("without %s: renderer %+v, error = %v, want ErrMissingMessage", key, renderer, err)
		}
	}
}

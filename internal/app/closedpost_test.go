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

func renderClosed(t *testing.T, renderer app.PostRenderer, job domain.Job, roleIDs ...string) app.Post {
	t.Helper()
	post, err := renderer.RenderClosed(job, domain.LanguageEvaluation{}, roleIDs)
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

func TestRenderClosedStartsTheBodyWithTheNotice(t *testing.T) {
	renderer := rendererFor(t, englishMessages())

	post := renderClosed(t, renderer, globexJob(t, "Globex"))

	if !strings.HasPrefix(post.Body, "This job is no longer available.\nRole: Backend Developer\nCompany: Globex") {
		t.Fatalf("body = %q, want the notice line, then the first field", post.Body)
	}
}

func TestRenderClosedPutsTheMentionLineBetweenTheNoticeAndTheFirstField(t *testing.T) {
	renderer := rendererFor(t, englishMessages())

	post := renderClosed(t, renderer, globexJob(t, "Globex"), areaRoleID, levelRoleID)

	want := "This job is no longer available.\n" + mentionLine() + "Role: Backend Developer\nCompany: Globex"
	if !strings.HasPrefix(post.Body, want) {
		t.Fatalf("body = %q, want it to start with %q", post.Body, want)
	}
}

func TestRenderClosedKeepsTheBodyInsideTheLimitAndTheApplyLinkWhole(t *testing.T) {
	renderer := rendererFor(t, longestLabels())
	job, evaluation := maximumJob(t)

	post, err := renderer.RenderClosed(job, evaluation, []string{areaRoleID, levelRoleID})
	if err != nil {
		t.Fatalf("RenderClosed: %v", err)
	}

	if units(post.Body) > maxBodyUnits || units(post.Title) > maxTitleUnits {
		t.Fatalf("title %d units and body %d units, want at most 100 and 2000", units(post.Title), units(post.Body))
	}
	if !strings.Contains(post.Body, job.ApplyLink()) {
		t.Fatalf("body = %q, want the whole apply link", post.Body)
	}
}

func TestRenderClosedKeepsTheTagsAndTheRoles(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := globexJob(t, "Globex")

	closed := renderClosed(t, renderer, job, areaRoleID)

	open := render(t, renderer, job, domain.LanguageEvaluation{})
	if strings.Join(closed.Tags, ",") != strings.Join(open.Tags, ",") || len(closed.RoleIDs) != 1 {
		t.Fatalf("closed = %+v, want the tags %v and one role", closed, open.Tags)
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

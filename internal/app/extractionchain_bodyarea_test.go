package app_test

import (
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func mentioningRaw(title, mention string) app.RawJob {
	raw := chainRaw()
	raw.Title = title
	raw.Body = englishBody + " Work model: remote. " + mention
	return raw
}

func TestChainDoesNotAssignDataAIOrDBAFromABodyMention(t *testing.T) {
	for name, mention := range map[string]string{
		"dba":  "You will talk to our DBA.",
		"data": "You will work with the data engineering team.",
		"ai":   "We use AI every day.",
	} {
		t.Run(name, func(t *testing.T) {
			mustReject(t, mentioningRaw("Senior Developer (Java)", mention), domain.ReasonAreaMissing)
		})
	}
}

func TestChainRejectsAPythonBackendJobThatMentionsTheDataTeam(t *testing.T) {
	raw := mentioningRaw(
		"Senior Software Engineer (Python)",
		"Join the backend squad and work with the data engineering team.",
	)

	mustReject(t, raw, domain.ReasonLanguageBanned)
}

func TestChainKeepsTheBodyAreaWhenTheBodyAlsoNamesDataAIOrDBA(t *testing.T) {
	for name, mention := range map[string]string{
		"dba":  "Join the backend squad and pair with our DBA.",
		"data": "Join the backend squad and help the data team.",
		"ai":   "Join the backend squad and use AI tools.",
	} {
		t.Run(name, func(t *testing.T) {
			job := mustAccept(t, mentioningRaw("Senior Developer (Java)", mention)).job

			if job.Area() != domain.AreaBackend {
				t.Fatalf("area = %s, want backend", job.Area())
			}
		})
	}
}

func TestChainTakesDataAIAndDBAFromTheCategoryOrTheTitle(t *testing.T) {
	for name, tc := range map[string]struct {
		title    string
		category string
		want     domain.Area
	}{
		"title":    {title: "Senior DBA (Java)", want: domain.AreaDBA},
		"category": {title: "Senior Developer (Java)", category: "data", want: domain.AreaData},
	} {
		t.Run(name, func(t *testing.T) {
			raw := mentioningRaw(tc.title, "Join the backend squad.")
			raw.Category = tc.category

			job := mustAccept(t, raw).job

			if job.Area() != tc.want {
				t.Fatalf("area = %s, want %s", job.Area(), tc.want)
			}
		})
	}
}

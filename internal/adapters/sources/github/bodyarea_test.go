package github_test

import (
	"testing"

	"vacant/internal/domain"
)

func backendBRBody(team string) string {
	return "### Descri\u00e7\u00e3o da vaga\n\nEstamos buscando uma pessoa para trabalhar em nossa equipe. " +
		team + "\n\n### Local\n\nBrasil"
}

func devOpsBrasilBody(team string) string {
	return "### Cargo\n\nPlatform Engineer\n\n### Empresa\n\nEmpresa Iota\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n" +
		"### Descri\u00e7\u00e3o da Vaga\n\nBuscamos pessoa para atuar em nossa equipe. " + team
}

func dataAIAndDBAMentions() map[string]string {
	return map[string]string{
		"dba":  "O trabalho \u00e9 junto ao nosso DBA.",
		"data": "O trabalho \u00e9 junto ao time de engenharia de dados.",
		"ai":   "O trabalho \u00e9 junto ao nosso AI engineer.",
	}
}

func TestBackendBRExtractorIgnoresDataAIAndDBAMentionsInTheDescription(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	for name, mention := range dataAIAndDBAMentions() {
		t.Run(name, func(t *testing.T) {
			raw := portugueseRaw(
				"[Remoto] Pessoa Desenvolvedora na Empresa Zeta", backendBRBody(mention), "Pleno", "CLT", "Remoto",
			)
			mustRejectReason(t, extractor, raw, domain.ReasonAreaMissing)
		})
	}
}

func TestBackendBRExtractorKeepsBackendWhenTheDescriptionAlsoNamesDataAIOrDBA(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	for name, mention := range dataAIAndDBAMentions() {
		t.Run(name, func(t *testing.T) {
			raw := portugueseRaw(
				"[Remoto] Pessoa Desenvolvedora na Empresa Zeta",
				backendBRBody("A equipe \u00e9 de backend. "+mention), "Pleno", "CLT", "Remoto",
			)
			if job := mustBuildJob(t, extractor, raw); job.Area() != domain.AreaBackend {
				t.Fatalf("area = %q, want backend", job.Area())
			}
		})
	}
}

func TestDevOpsBrasilExtractorIgnoresDataAIAndDBAMentionsInTheDescription(t *testing.T) {
	extractor := newTestDevOpsBrasilExtractor(t)
	for name, mention := range dataAIAndDBAMentions() {
		t.Run(name, func(t *testing.T) {
			raw := devOpsBrasilRaw(
				"[Platform Engineer] Empresa Iota - Remoto", devOpsBrasilBody(mention), "Pleno", "CLT", "Remoto",
			)
			rejectDevOpsReason(t, extractor, raw, domain.ReasonAreaMissing)
		})
	}
}

func TestDevOpsBrasilExtractorKeepsDevOpsWhenTheDescriptionAlsoNamesDataAIOrDBA(t *testing.T) {
	extractor := newTestDevOpsBrasilExtractor(t)
	for name, mention := range dataAIAndDBAMentions() {
		t.Run(name, func(t *testing.T) {
			raw := devOpsBrasilRaw(
				"[Platform Engineer] Empresa Iota - Remoto",
				devOpsBrasilBody("A equipe \u00e9 de DevOps. "+mention), "Pleno", "CLT", "Remoto",
			)
			if job := extractDevOpsJob(t, extractor, raw); job.Area() != domain.AreaDevops {
				t.Fatalf("area = %q, want devops", job.Area())
			}
		})
	}
}

func TestGitHubExtractorsTakeDBAFromALabel(t *testing.T) {
	raw := portugueseRaw(
		"[Remoto] Pessoa Desenvolvedora na Empresa Zeta", backendBRBody("A equipe \u00e9 de backend."),
		"Pleno", "CLT", "Remoto", "DBA",
	)

	if job := mustBuildJob(t, newTestBackendBRExtractor(t), raw); job.Area() != domain.AreaDBA {
		t.Fatalf("area = %q, want dba", job.Area())
	}
}

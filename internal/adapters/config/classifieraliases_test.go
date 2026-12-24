package config_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"vacant/internal/adapters/config"
	"vacant/internal/app"
	"vacant/internal/domain"
)

func classifierFrom(t *testing.T, yamlText string) *app.Classifier {
	t.Helper()
	aliases, err := config.ParseClassifierAliases([]byte(yamlText))
	if err != nil {
		t.Fatalf("ParseClassifierAliases: %v", err)
	}
	classifier, err := app.NewClassifier(aliases)
	if err != nil {
		t.Fatalf("NewClassifier: %v", err)
	}
	return classifier
}

func TestClassifierAliasesFileCoversEveryCatalogValue(t *testing.T) {
	aliases, err := config.LoadClassifierAliases(context.Background(), aliasesPath)
	if err != nil {
		t.Fatalf("LoadClassifierAliases: %v", err)
	}
	for _, area := range domain.Areas() {
		if set := aliases.Areas[area]; len(set.Names)+len(set.Exact) == 0 {
			t.Errorf("area %s has no alias", area)
		}
	}
	for _, level := range domain.Levels() {
		if set := aliases.Levels[level]; len(set.Names)+len(set.Exact) == 0 {
			t.Errorf("level %s has no alias", level)
		}
	}
	for _, contract := range domain.ContractTypes() {
		if set := aliases.ContractTypes[contract]; len(set.Names)+len(set.Exact) == 0 {
			t.Errorf("contract type %s has no alias", contract)
		}
	}
	for _, model := range domain.WorkModels() {
		if set := aliases.WorkModels[model]; len(set.Names)+len(set.Exact) == 0 {
			t.Errorf("work model %s has no alias", model)
		}
	}
	classifier, err := app.NewClassifier(aliases)
	if err != nil || classifier == nil {
		t.Fatalf("NewClassifier = %v, %v", classifier, err)
	}
}

func TestClassifierAliasesFileClassifiesRealisticTitles(t *testing.T) {
	cases := []struct {
		text string
		want app.Classification
	}{
		{
			"Desenvolvedor Backend Pleno CLT remoto",
			app.Classification{Area: domain.AreaBackend, Level: domain.LevelMid, ContractType: domain.ContractEmployee, WorkModel: domain.WorkModelRemote},
		},
		{
			"Senior Software Engineer, Backend (PJ) - Hybrid",
			app.Classification{Area: domain.AreaBackend, Level: domain.LevelSenior, ContractType: domain.ContractContractor, WorkModel: domain.WorkModelHybrid},
		},
		{
			"Engenheiro de Software Senior",
			app.Classification{Area: domain.AreaSoftwareEngineer, Level: domain.LevelSenior},
		},
		{
			"Dev Full Stack Junior CLT presencial",
			app.Classification{Area: domain.AreaFullstack, Level: domain.LevelJunior, ContractType: domain.ContractEmployee, WorkModel: domain.WorkModelOnsite},
		},
		{
			"Est\xc3\xa1gio em QA",
			app.Classification{Area: domain.AreaQA, Level: domain.LevelIntern, ContractType: domain.ContractInternship},
		},
		{
			"Desenvolvedor Mobile Android Jr - Home Office",
			app.Classification{Area: domain.AreaMobile, Level: domain.LevelJunior, WorkModel: domain.WorkModelRemote},
		},
		{
			"SRE Sr. remoto",
			app.Classification{Area: domain.AreaInfraSRE, Level: domain.LevelSenior, WorkModel: domain.WorkModelRemote},
		},
		{
			"Pessoa Desenvolvedora J\xc3\xbanior - H\xc3\xadbrido",
			app.Classification{Level: domain.LevelJunior, WorkModel: domain.WorkModelHybrid},
		},
		{"S\xc3\xaanior Frontend", app.Classification{Area: domain.AreaFrontend, Level: domain.LevelSenior}},
		{"Freelance frontend", app.Classification{Area: domain.AreaFrontend, ContractType: domain.ContractContractor}},
		{"mid-level QA Engineer", app.Classification{Area: domain.AreaQA, Level: domain.LevelMid}},
		{"Trainee Program", app.Classification{Level: domain.LevelTrainee}},
		{"Principal Engineer", app.Classification{Level: domain.LevelSpecialist}},
		{"Embedded Firmware Engineer", app.Classification{Area: domain.AreaLowLevel}},
		{"Blockchain Solidity Developer", app.Classification{Area: domain.AreaCryptoWeb3}},
		{"Cloud Engineer (AWS)", app.Classification{Area: domain.AreaCloud}},
		{"Solutions Architect", app.Classification{Area: domain.AreaArchitect}},
		{"Arquiteto de Software", app.Classification{Area: domain.AreaArchitect}},
		{"Analista de Seguranca", app.Classification{Area: domain.AreaSecurity}},
		{"DevOps Engineer", app.Classification{Area: domain.AreaDevops}},
		{"Game Developer, on-site", app.Classification{Area: domain.AreaGamedev, WorkModel: domain.WorkModelOnsite}},
		{"Backend e Frontend", app.Classification{}},
		{"Pleno ou Senior", app.Classification{}},
		{"CLT ou PJ", app.Classification{}},
		{"Hybrid or remote", app.Classification{}},
		{"Developer", app.Classification{}},
		{"the principal responsibilities of our staff", app.Classification{}},
		{"", app.Classification{}},
	}
	classifier := classifierFrom(t, aliasesFile(t))
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			if got := classifier.Classify(c.text); got != c.want {
				t.Fatalf("Classify(%q) = %+v, want %+v", c.text, got, c.want)
			}
		})
	}
}

func TestClassifierAliasesFileNamesTheContractTypes(t *testing.T) {
	cases := []struct {
		text string
		want domain.ContractType
	}{
		{"CLT", domain.ContractEmployee},
		{"PJ", domain.ContractContractor},
		{"estagio", domain.ContractInternship},
		{"est\xc3\xa1gio", domain.ContractInternship},
		{"full-time employee", domain.ContractEmployee},
		{"contractor", domain.ContractContractor},
		{"B2B", domain.ContractContractor},
		{"vaga efetiva", domain.ContractEmployee},
		{"pessoa juridica", domain.ContractContractor},
		{"Freelancer", domain.ContractContractor},
		{"Internship", domain.ContractInternship},
		{"full-time", ""},
		{"part-time", ""},
		{"no contract in this text", ""},
		{"", ""},
	}
	classifier := classifierFrom(t, aliasesFile(t))
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			if got := classifier.Classify(c.text).ContractType; got != c.want {
				t.Fatalf("Classify(%q).ContractType = %q, want %q", c.text, got, c.want)
			}
		})
	}
}

func TestTheAliasesFileNamesTheDataAIAndDBAAreas(t *testing.T) {
	classifier := classifierFrom(t, aliasesFile(t))
	cases := []struct {
		title string
		want  domain.Area
	}{
		{"Data Engineer", domain.AreaData},
		{"Senior Analytics Engineer", domain.AreaData},
		{"Engenheira de Dados", domain.AreaData},
		{"Desenvolvedor de Dados Pleno", domain.AreaData},
		{"AI Engineer", domain.AreaAI},
		{"Machine Learning Engineer", domain.AreaAI},
		{"Senior AI/ML Developer", domain.AreaAI},
		{"Engenheiro de IA", domain.AreaAI},
		{"Engenheiro de Machine Learning", domain.AreaAI},
		{"Database Administrator (DBA)", domain.AreaDBA},
		{"DBA Oracle", domain.AreaDBA},
		{"Administrador de Banco de Dados", domain.AreaDBA},
		{"Software Engineer at an artificial intelligence company with AI/ML products", domain.AreaSoftwareEngineer},
		{"Backend Engineer, Machine Learning Platform", domain.AreaBackend},
		{"Backend Developer using AI tools", domain.AreaBackend},
		{"Frontend Developer for a data product", domain.AreaFrontend},
		{"Data Center Technician", ""},
	}
	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			if got := classifier.ClassifyTitleArea(c.title); got != c.want {
				t.Fatalf("ClassifyTitleArea(%q) = %q, want %q", c.title, got, c.want)
			}
			if got := classifier.Classify(c.title).Area; got != c.want {
				t.Fatalf("Classify(%q).Area = %q, want %q", c.title, got, c.want)
			}
		})
	}
}

func TestClassifierAliasesAreDataAContributorCanExtend(t *testing.T) {
	original := aliasesFile(t)
	extended := strings.Replace(original, `names: ["trainee"]`, `names: ["trainee", "aprendiz"]`, 1)
	if extended == original {
		t.Fatal("the trainee entry of aliases.yaml changed shape; update this test")
	}
	if got := classifierFrom(t, original).Classify("vaga de aprendiz").Level; got != "" {
		t.Fatalf("original file finds level %q for aprendiz", got)
	}
	if got := classifierFrom(t, extended).Classify("vaga de aprendiz").Level; got != domain.LevelTrainee {
		t.Fatalf("extended file finds level %q, want trainee", got)
	}
}

func TestParseClassifierAliasesRejectsAnAliasForAValueMissingFromTheCatalogs(t *testing.T) {
	cases := map[string]string{
		"area":          "areas:\n  wizardry:\n    names: [wizard]\n",
		"level":         "levels:\n  god:\n    names: [god]\n",
		"contract type": "contract_types:\n  slave:\n    names: [slave]\n",
		"work model":    "work_models:\n  moon:\n    names: [moon]\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			aliases, err := config.ParseClassifierAliases([]byte(text))
			if !errors.Is(err, domain.ErrUnknownCatalogValue) {
				t.Fatalf("error %v, want ErrUnknownCatalogValue", err)
			}
			if len(aliases.Areas)+len(aliases.Levels)+len(aliases.ContractTypes)+len(aliases.WorkModels) != 0 {
				t.Fatal("ParseClassifierAliases returned aliases with an error")
			}
		})
	}
}

func TestParseClassifierAliasesRejectsInvalidFiles(t *testing.T) {
	cases := map[string]string{
		"the same area twice": "areas:\n  backend:\n    names: [backend]\n  Backend:\n    names: [servidor]\n",
		"unknown field":       "areas:\n  backend:\n    names: [backend]\n    nicknames: [be]\n",
		"not yaml":            "areas: [",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			aliases, err := config.ParseClassifierAliases([]byte(text))
			if err == nil || len(aliases.Areas) != 0 {
				t.Fatalf("ParseClassifierAliases = %v, %v, want an error", aliases, err)
			}
		})
	}
}

func TestParseClassifierAliasesFeedsAClassifierThatRejectsAMissingValue(t *testing.T) {
	aliases, err := config.ParseClassifierAliases([]byte("areas:\n  backend:\n    names: [backend]\n"))
	if err != nil {
		t.Fatalf("ParseClassifierAliases: %v", err)
	}
	classifier, err := app.NewClassifier(aliases)
	if !errors.Is(err, app.ErrInvalidClassifierAliases) || classifier != nil {
		t.Fatalf("NewClassifier = %v, %v, want ErrInvalidClassifierAliases", classifier, err)
	}
}

func TestParseClassifierAliasesReadsTheFallbackFlag(t *testing.T) {
	aliases, err := config.LoadClassifierAliases(context.Background(), aliasesPath)
	if err != nil {
		t.Fatalf("LoadClassifierAliases: %v", err)
	}
	if !aliases.Areas[domain.AreaSoftwareEngineer].Fallback {
		t.Fatal("software-engineer is not a fallback")
	}
	if aliases.Areas[domain.AreaBackend].Fallback {
		t.Fatal("backend is a fallback")
	}
}

func TestLoadClassifierAliasesFailsForAMissingFile(t *testing.T) {
	aliases, err := config.LoadClassifierAliases(context.Background(), "no/such/aliases.yaml")
	if !errors.Is(err, fs.ErrNotExist) || len(aliases.Areas) != 0 {
		t.Fatalf("LoadClassifierAliases = %v, %v, want fs.ErrNotExist", aliases, err)
	}
}

func TestLoadClassifierAliasesStopsOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	aliases, err := config.LoadClassifierAliases(ctx, aliasesPath)
	if !errors.Is(err, context.Canceled) || len(aliases.Areas) != 0 {
		t.Fatalf("LoadClassifierAliases = %v, %v, want context.Canceled", aliases, err)
	}
}

func TestLoadClassifierAliasesFailsForABrokenFile(t *testing.T) {
	path := t.TempDir() + "/aliases.yaml"
	if err := os.WriteFile(path, []byte("areas: ["), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	aliases, err := config.LoadClassifierAliases(context.Background(), path)
	if err == nil || len(aliases.Areas) != 0 {
		t.Fatalf("LoadClassifierAliases = %v, %v, want an error", aliases, err)
	}
}

package app_test

import (
	"errors"
	"strings"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func nameSets[K ~string](values []K) map[K]app.AliasSet {
	sets := map[K]app.AliasSet{}
	for _, value := range values {
		sets[value] = app.AliasSet{Names: []string{strings.ToLower(string(value))}}
	}
	return sets
}

func testClassifierAliases() app.ClassifierAliases {
	aliases := app.ClassifierAliases{
		Areas:         nameSets(domain.Areas()),
		Levels:        nameSets(domain.Levels()),
		ContractTypes: nameSets(domain.ContractTypes()),
		WorkModels:    nameSets(domain.WorkModels()),
	}
	aliases.Areas[domain.AreaSoftwareEngineer] = app.AliasSet{Names: []string{"software engineer"}, Fallback: true}
	aliases.Levels[domain.LevelJunior] = app.AliasSet{Names: []string{"junior", "jr"}}
	aliases.Levels[domain.LevelMid] = app.AliasSet{Names: []string{"pleno"}}
	aliases.ContractTypes[domain.ContractEmployee] = app.AliasSet{Names: []string{"clt"}}
	aliases.ContractTypes[domain.ContractContractor] = app.AliasSet{Names: []string{"pj"}, Exact: []string{"B2B"}}
	return aliases
}

func testClassifier(t *testing.T) *app.Classifier {
	t.Helper()
	classifier, err := app.NewClassifier(testClassifierAliases())
	if err != nil {
		t.Fatalf("NewClassifier: %v", err)
	}
	return classifier
}

func TestClassifierFillsEveryFieldItFindsInOneText(t *testing.T) {
	got := testClassifier(t).Classify("Desenvolvedor Backend Pleno CLT remote")
	want := app.Classification{
		Area:         domain.AreaBackend,
		Level:        domain.LevelMid,
		ContractType: domain.ContractEmployee,
		WorkModel:    domain.WorkModelRemote,
	}
	if got != want {
		t.Fatalf("Classify = %+v, want %+v", got, want)
	}
}

func TestClassifierLeavesAFieldUnknownWhenTheTextDoesNotNameIt(t *testing.T) {
	got := testClassifier(t).Classify("Backend developer")
	want := app.Classification{Area: domain.AreaBackend}
	if got != want {
		t.Fatalf("Classify = %+v, want %+v", got, want)
	}
}

func TestClassifierFindsNothingInAnEmptyOrUnrelatedText(t *testing.T) {
	classifier := testClassifier(t)
	for _, text := range []string{"", "   ", "Developer wanted", "Come join the family"} {
		if got := classifier.Classify(text); got != (app.Classification{}) {
			t.Errorf("Classify(%q) = %+v, want nothing", text, got)
		}
	}
}

func TestClassifierNeverGuessesBetweenTwoValuesOfOneField(t *testing.T) {
	cases := []struct {
		name string
		text string
		want app.Classification
	}{
		{"two areas", "backend and frontend", app.Classification{}},
		{"two levels", "Junior or Pleno", app.Classification{}},
		{"two contracts", "CLT or PJ", app.Classification{}},
		{"two work models", "remote or onsite", app.Classification{}},
		{"two values do not block other fields", "backend or frontend, senior", app.Classification{Level: domain.LevelSenior}},
		{"the same value twice is one value", "remote, REMOTE", app.Classification{WorkModel: domain.WorkModelRemote}},
	}
	classifier := testClassifier(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := classifier.Classify(c.text); got != c.want {
				t.Fatalf("Classify(%q) = %+v, want %+v", c.text, got, c.want)
			}
		})
	}
}

func TestClassifierFallbackValueYieldsToASpecificOne(t *testing.T) {
	cases := []struct {
		text string
		want domain.Area
	}{
		{"software engineer", domain.AreaSoftwareEngineer},
		{"Backend Software Engineer", domain.AreaBackend},
		{"Software Engineer, Frontend", domain.AreaFrontend},
		{"Software Engineer, backend or frontend", ""},
	}
	classifier := testClassifier(t)
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			if got := classifier.Classify(c.text).Area; got != c.want {
				t.Fatalf("area %q, want %q", got, c.want)
			}
		})
	}
}

func TestClassifierIgnoresAccentsInTheTextAndMatchesWordsOnly(t *testing.T) {
	cases := []struct {
		text  string
		level domain.Level
	}{
		{"J\xc3\xbanior", domain.LevelJunior},
		{"J\xc3\x9aNIOR", domain.LevelJunior},
		{"junior", domain.LevelJunior},
		{"Jr.", domain.LevelJunior},
		{"juniors", ""},
		{"jrx", ""},
	}
	classifier := testClassifier(t)
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			if got := classifier.Classify(c.text).Level; got != c.level {
				t.Fatalf("level %q, want %q", got, c.level)
			}
		})
	}
}

func TestClassifierKeepsTheCaseOfAnExactAlias(t *testing.T) {
	classifier := testClassifier(t)
	if got := classifier.Classify("B2B contract").ContractType; got != domain.ContractContractor {
		t.Fatalf("contract %q, want contractor", got)
	}
	if got := classifier.Classify("b2b contract").ContractType; got != "" {
		t.Fatalf("contract %q, want none for a different case", got)
	}
}

func TestNewClassifierRejectsInvalidAliases(t *testing.T) {
	cases := []struct {
		name   string
		change func(*app.ClassifierAliases)
	}{
		{"area outside the catalog", func(a *app.ClassifierAliases) {
			a.Areas["wizardry"] = app.AliasSet{Names: []string{"wizard"}}
		}},
		{"level outside the catalog", func(a *app.ClassifierAliases) {
			a.Levels["god"] = app.AliasSet{Names: []string{"god"}}
		}},
		{"contract outside the catalog", func(a *app.ClassifierAliases) {
			a.ContractTypes["slave"] = app.AliasSet{Names: []string{"slave"}}
		}},
		{"work model outside the catalog", func(a *app.ClassifierAliases) {
			a.WorkModels["moon"] = app.AliasSet{Names: []string{"moon"}}
		}},
		{"area without aliases", func(a *app.ClassifierAliases) {
			delete(a.Areas, domain.AreaQA)
		}},
		{"level without aliases", func(a *app.ClassifierAliases) {
			a.Levels[domain.LevelTrainee] = app.AliasSet{}
		}},
		{"contract without aliases", func(a *app.ClassifierAliases) {
			delete(a.ContractTypes, domain.ContractInternship)
		}},
		{"work model without aliases", func(a *app.ClassifierAliases) {
			delete(a.WorkModels, domain.WorkModelHybrid)
		}},
		{"one text for two areas", func(a *app.ClassifierAliases) {
			a.Areas[domain.AreaCloud] = app.AliasSet{Names: []string{"cloud", "backend"}}
		}},
		{"one text for two levels", func(a *app.ClassifierAliases) {
			a.Levels[domain.LevelSenior] = app.AliasSet{Names: []string{"senior", "PLENO"}}
		}},
		{"blank alias", func(a *app.ClassifierAliases) {
			a.WorkModels[domain.WorkModelOnsite] = app.AliasSet{Names: []string{" "}}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			aliases := testClassifierAliases()
			c.change(&aliases)
			classifier, err := app.NewClassifier(aliases)
			if !errors.Is(err, app.ErrInvalidClassifierAliases) {
				t.Fatalf("error %v, want ErrInvalidClassifierAliases", err)
			}
			if classifier != nil {
				t.Fatal("a classifier was built from invalid aliases")
			}
		})
	}
}

func TestClassifierTitleAreaTakesTheFirstMentionedArea(t *testing.T) {
	aliases := testClassifierAliases()
	aliases.Areas[domain.AreaInfraSRE] = app.AliasSet{Names: []string{"sre", "infrastructure engineer"}}
	classifier, err := app.NewClassifier(aliases)
	if err != nil {
		t.Fatalf("NewClassifier: %v", err)
	}

	cases := []struct {
		text string
		want domain.Area
	}{
		{"DevOps / Cloud Infrastructure Engineer", domain.AreaDevops},
		{"Infrastructure Engineer / DevOps", domain.AreaInfraSRE},
		{"Frontend and Backend", domain.AreaFrontend},
		{"Software Engineer, Frontend", domain.AreaFrontend},
		{"Backend Software Engineer", domain.AreaBackend},
		{"Software Engineer", domain.AreaSoftwareEngineer},
		{"Developer wanted", ""},
	}
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			if got := classifier.ClassifyTitleArea(c.text); got != c.want {
				t.Fatalf("ClassifyTitleArea(%q) = %q, want %q", c.text, got, c.want)
			}
		})
	}
}

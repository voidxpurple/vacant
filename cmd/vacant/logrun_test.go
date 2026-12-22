package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"vacant/internal/app"
)

func TestTheRunLogNamesTheFailureOfTheGoneStep(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, nil))
	report := app.CollectReport{Sources: []app.SourceReport{{Source: "himalayas", GoneErr: errDisk}}}

	logRun(t.Context(), log, "himalayas", report, nil)

	for _, want := range []string{"level=WARN", `msg="gone jobs failed"`, "source=himalayas", "error=disk"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("log = %q, want %q", out.String(), want)
		}
	}
}

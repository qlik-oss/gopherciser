package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/qlik-oss/gopherciser/logger"
	"github.com/qlik-oss/gopherciser/statistics"
)

func TestConfigSummary(t *testing.T) {
	log := logger.NewLog(logger.LogSettings{
		Traffic: false,
		Metrics: false,
		Debug:   false,
	})
	log.AddLoggers(logger.CreateStdoutLogger())

	startTime := time.Now().Add(-5 * time.Minute)

	counters := &statistics.ExecutionCounters{}

	// clean summaries

	fmt.Println("simple (clean):")
	summary(log, SummaryTypeSimple, startTime, counters, "")
	fmt.Println()

	fmt.Println("extended (clean):")
	summary(log, SummaryTypeExtended, startTime, counters, "")
	fmt.Println()

	fmt.Println("full (clean):")
	summary(log, SummaryTypeFull, startTime, counters, "")
	fmt.Println()

	// "dirty" summaries

	// make dirty
	counters.StatisticsCollector = statistics.NewCollector()
	if err := counters.StatisticsCollector.SetLevel(statistics.StatsLevelOn); err != nil {
		t.Fatal(err)
	}
	counters.Errors.Add(3)
	counters.Warnings.Add(23)
	counters.Users.Add(6)
	counters.Threads.Add(4)
	counters.Sessions.Add(666)
	counters.StatisticsCollector.IncOpenedApps()
	counters.StatisticsCollector.IncCreatedApps()

	openStats := counters.StatisticsCollector.GetOrAddActionStats("openapp", "open my cool app", "dc2c9170-871d-4093-b4cf-df6c1fcb1c01")
	openStats.RespAvg.AddSample(uint64(time.Millisecond * 10))
	openStats.Received.Add(123)
	openStats.Sent.Add(123)
	openStats.ErrCount.Add(1)
	openStats.WarnCount.Add(1)
	openStats.Requests.Add(123)

	chStats := counters.StatisticsCollector.GetOrAddActionStats("changesheet", "very very very very very very very very very very very very very long label", "dc2c9170-871d-4093-b4cf-df6c1fcb1c01")
	chStats.RespAvg.AddSample(uint64(time.Minute*5 + 4*time.Millisecond))
	chStats.Received.Add(123)
	chStats.Sent.Add(123)
	chStats.ErrCount.Add(1)
	chStats.WarnCount.Add(1)
	chStats.Requests.Add(123)

	fmt.Println("simple (dirty):")
	summary(log, SummaryTypeSimple, startTime, counters, "")
	fmt.Println()

	fmt.Println("extended (dirty):")
	summary(log, SummaryTypeExtended, startTime, counters, "")
	fmt.Println()

	if err := counters.StatisticsCollector.SetLevel(statistics.StatsLevelFull); err != nil {
		t.Fatal(err)
	}
	usersStats := counters.StatisticsCollector.GetOrAddRequestStats("GET", "/api/v1/user/me")
	usersStats.RespAvg.AddSample(uint64(time.Millisecond * 400))
	usersStats.Received.Add(2)
	usersStats.Sent.Add(432)

	fmt.Println("full (dirty):")
	summary(log, SummaryTypeFull, startTime, counters, "")
	fmt.Println()

	// Reset global counter to not effect other tests
	counters.Errors.Reset()
	counters.Warnings.Reset()
	counters.Users.Reset()
	counters.Threads.Reset()
	counters.Sessions.Reset()
}

func TestConfigSummaryFileCustomCounters(t *testing.T) {
	log := logger.NewLog(logger.LogSettings{})
	counters := &statistics.ExecutionCounters{}
	counters.Custom.Counter("TotActions").Add(7) // same name as a built-in row
	visited := counters.Custom.Group("VisitedObjects")
	visited.Add("Sheets", 129)
	visited.Add("Objects", 4350)
	counters.Custom.Group("EmptyGroup") // no labels, should be skipped

	fileName := filepath.Join(t.TempDir(), "summary.json")
	summary(log, SummaryTypeFile, time.Now(), counters, fileName)

	data, err := os.ReadFile(fileName)
	if err != nil {
		t.Fatal(err)
	}
	var entries []SummaryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}

	byShortTitle := make(map[string]SummaryEntry, len(entries))
	for _, entry := range entries {
		if _, exists := byShortTitle[entry.ShortTitle]; exists {
			t.Errorf("duplicate summary short title<%s>", entry.ShortTitle)
		}
		byShortTitle[entry.ShortTitle] = entry
	}

	expected := map[string]SummaryEntry{
		"Custom_TotActions":     {LongTitle: "TotActions", ShortTitle: "Custom_TotActions", Value: "7"},
		"Custom_VisitedObjects": {LongTitle: "VisitedObjects", ShortTitle: "Custom_VisitedObjects", Value: "Objects: 4350, Sheets: 129"},
	}
	for shortTitle, expectedEntry := range expected {
		if entry := byShortTitle[shortTitle]; entry != expectedEntry {
			t.Errorf("summary entry<%s> was<%+v> expected<%+v>", shortTitle, entry, expectedEntry)
		}
	}
	if entry, exists := byShortTitle["Custom_EmptyGroup"]; exists {
		t.Errorf("expected empty group to be skipped, got<%+v>", entry)
	}
	if entry := byShortTitle["TotActions"]; entry.Value != "0" {
		t.Errorf("built-in TotActions was<%s> expected<0>", entry.Value)
	}
}

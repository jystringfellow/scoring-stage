package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type pageScenario struct {
	Hash        string            `json:"hash,omitempty"`
	Clicks      []string          `json:"clicks,omitempty"`
	View        hallView          `json:"view"`
	Views       []hallView        `json:"views,omitempty"`
	Stored      map[string]string `json:"stored,omitempty"`
	DefaultMode string            `json:"default_mode,omitempty"`
}

type pageDialog struct {
	Open         bool     `json:"open"`
	Title        string   `json:"title"`
	Facts        string   `json:"facts"`
	Labels       []string `json:"labels"`
	Picked       string   `json:"picked"`
	Code         []string `json:"code"`
	Tail         string   `json:"tail"`
	Text         string   `json:"text"`
	Link         string   `json:"link"`
	ScrollTop    int      `json:"scroll_top"`
	ScrollHeight int      `json:"scroll_height"`
	SameTerminal bool     `json:"same_terminal"`
	Following    bool     `json:"following"`
	FollowLabel  string   `json:"follow_label"`
}

type pageRunsDialog struct {
	Open   bool     `json:"open"`
	Title  string   `json:"title"`
	Facts  string   `json:"facts"`
	Titles []string `json:"titles"`
	Text   string   `json:"text"`
}

type pageResult struct {
	RunsDialog       pageRunsDialog    `json:"runs_dialog"`
	ScoreboardTitles []string          `json:"scoreboard_titles"`
	Status           string            `json:"status"`
	Code             []string          `json:"code"`
	Theme            string            `json:"theme"`
	Stored           map[string]string `json:"stored"`
	ModeLabel        string            `json:"mode_label"`
	Tiles            [][]string        `json:"tiles"`
	RowsText         string            `json:"rows_text"`
	Scoreboard       string            `json:"scoreboard_text"`
	Activities       []string          `json:"activities"`
	OpenDetails      int               `json:"open_details"`
	Copied           []string          `json:"copied"`
	GuideHidden      bool              `json:"guide_hidden"`
	GuideLabel       string            `json:"guide_label"`
	Where            string            `json:"where"`
	Hash             string            `json:"hash"`
	Dialog           pageDialog        `json:"dialog"`
}

func showPage(t *testing.T, scenario pageScenario) pageResult {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("node is needed to run the page: %v", err)
		}
		t.Skip("node is not installed, so the page cannot be run")
	}
	data, err := json.Marshal(scenario)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "scenario.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "testdata/hallpage-dom.js", "hallpage/hall.js", path).CombinedOutput()
	if err != nil {
		t.Fatalf("the page failed: %v\n%s", err, output)
	}
	var result pageResult
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("the page printed %q: %v", output, err)
	}
	return result
}

func pageView(stages ...stageRecord) hallView {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	view := hallView{Format: "stage-hall/1", ReadAt: now.Format(time.RFC3339), Stages: []hallStage{}, Scoreboard: []scoreRow{}}
	for _, record := range stages {
		view.Stages = append(view.Stages, describeForHall(record, now))
	}
	return view
}

func pageStage(slug string, jobs int) stageRecord {
	record := graphRecord()
	record.Slug, record.RunningJobs = slug, jobs
	return record
}

func stoppedStage(slug string) stageRecord {
	record := pageStage(slug, 0)
	record.State = "stopped"
	record.Activities = []activityRecord{}
	record.Sessions = sessionsRecord{Status: "not_read", Items: []sessionRecord{}}
	return record
}

func TestTheSummaryCountsWhatRunsWhatNeedsYouItsSessionsAndFinishedRuns(t *testing.T) {
	view := pageView(pageStage("fix", 1), stoppedStage("old"))
	view.Scoreboard = []scoreRow{{Repository: "acme/web", Runs: 6, Succeeded: 5, Failed: 1}, {Repository: "acme/api", Runs: 3, Succeeded: 3}}
	page := showPage(t, pageScenario{View: view})
	want := [][]string{
		{"Running", "1", "of 2 stages"},
		{"Needs you", "1", "fix: waiting"},
		{"Sessions", "3", "2 working · 1 idle"},
		{"Finished runs", "9", "8 succeeded · 1 failed"},
	}
	if len(page.Tiles) != len(want) {
		t.Fatalf("tiles %q, want %q", page.Tiles, want)
	}
	for i := range want {
		if !slices.Equal(page.Tiles[i], want[i]) {
			t.Errorf("tile %d is %q, want %q", i, page.Tiles[i], want[i])
		}
	}
	if page.Where != "read-only · 127.0.0.1:7420 · 2 stages" {
		t.Errorf("header says %q", page.Where)
	}
}

func TestStagesStartCollapsedAndOpenToWhatYouCanRunFromYourTerminal(t *testing.T) {
	page := showPage(t, pageScenario{View: pageView(pageStage("fix", 0))})
	if page.OpenDetails != 0 || len(page.Code) != 0 {
		t.Errorf("collapsed page shows %d details and commands %q", page.OpenDetails, page.Code)
	}
	page = showPage(t, pageScenario{Hash: "open=fix", View: pageView(pageStage("fix", 0))})
	if page.OpenDetails != 1 {
		t.Errorf("open details %d, want 1", page.OpenDetails)
	}
	for _, want := range []string{"stage attach fix 1a2b3c4d", "stage shell fix", "stage ship fix"} {
		if !slices.Contains(page.Code, want) {
			t.Errorf("commands %q lack %q", page.Code, want)
		}
	}
}

func TestACopyButtonCopiesItsCommandAndNothingElse(t *testing.T) {
	page := showPage(t, pageScenario{Hash: "open=fix", Clicks: []string{"copy stage ship fix"}, View: pageView(pageStage("fix", 0))})
	if !slices.Equal(page.Copied, []string{"stage ship fix"}) {
		t.Errorf("copied %q", page.Copied)
	}
}

func TestWithNoStagesThePageSaysHowToStartOne(t *testing.T) {
	page := showPage(t, pageScenario{View: pageView()})
	for _, want := range []string{"No stages yet", "stage up <repo> <slug>"} {
		if !strings.Contains(page.RowsText, want) {
			t.Errorf("page says %q, want %q", page.RowsText, want)
		}
	}
	if len(page.Tiles) != 0 {
		t.Errorf("tiles %q with no stages", page.Tiles)
	}
}

func TestTheGuideCanBeHiddenAndStaysHiddenInThisBrowser(t *testing.T) {
	page := showPage(t, pageScenario{View: pageView(pageStage("fix", 0))})
	if page.GuideHidden || page.GuideLabel != "Hide guide" {
		t.Errorf("first visit: hidden %v, label %q", page.GuideHidden, page.GuideLabel)
	}
	page = showPage(t, pageScenario{Clicks: []string{"guide"}, View: pageView(pageStage("fix", 0))})
	if !page.GuideHidden || page.GuideLabel != "Guide" || page.Stored["stage-hall-guide"] != "hidden" {
		t.Errorf("after hiding: hidden %v, label %q, stored %v", page.GuideHidden, page.GuideLabel, page.Stored)
	}
	page = showPage(t, pageScenario{Stored: map[string]string{"stage-hall-guide": "hidden"}, View: pageView(pageStage("fix", 0))})
	if !page.GuideHidden {
		t.Errorf("a hidden guide came back")
	}
}

func TestTheModeSwitchFlipsTheThemeAndRemembersItInThisBrowser(t *testing.T) {
	page := showPage(t, pageScenario{Clicks: []string{"mode"}, DefaultMode: "dark", View: pageView(pageStage("fix", 0))})
	if page.Theme != "light" || page.Stored["stage-hall-mode"] != "light" || page.ModeLabel != "Switch to dark mode" {
		t.Errorf("theme %q, stored %v, label %q; want light, remembered, and a switch back to dark", page.Theme, page.Stored, page.ModeLabel)
	}
	page = showPage(t, pageScenario{DefaultMode: "light", View: pageView(pageStage("fix", 0))})
	if page.Theme != "" || page.ModeLabel != "Switch to dark mode" {
		t.Errorf("unclicked: theme %q, label %q; want the configured mode left alone", page.Theme, page.ModeLabel)
	}
}

func TestAModeChosenBeforeIsKeptOnTheNextVisit(t *testing.T) {
	page := showPage(t, pageScenario{DefaultMode: "dark", Stored: map[string]string{"stage-hall-mode": "light"}, View: pageView(pageStage("fix", 0))})
	if page.Theme != "light" || page.ModeLabel != "Switch to dark mode" {
		t.Errorf("theme %q, label %q", page.Theme, page.ModeLabel)
	}
	page = showPage(t, pageScenario{DefaultMode: "dark", Stored: map[string]string{"stage-hall-mode": "neon"}, View: pageView(pageStage("fix", 0))})
	if page.Theme != "" {
		t.Errorf("an unknown stored mode was applied: %q", page.Theme)
	}
}

func TestAnExpandedRunningStageShowsHowToAttachToEachCAOTerminal(t *testing.T) {
	page := showPage(t, pageScenario{Hash: "open=fix", View: pageView(pageStage("fix", 0))})
	var attach []string
	for _, command := range page.Code {
		if strings.HasPrefix(command, "stage attach ") {
			attach = append(attach, command)
		}
	}
	want := []string{"stage attach fix 1a2b3c4d", "stage attach fix 5e6f7a8b"}
	if !slices.Equal(attach, want) {
		t.Errorf("attach commands %q, want %q", attach, want)
	}
}

func TestAStoppedStageOffersOnlyStageDown(t *testing.T) {
	stopped := pageStage("fix", 0)
	stopped.State = "stopped"
	page := showPage(t, pageScenario{Hash: "open=fix", View: pageView(stopped)})
	if want := []string{"stage down fix"}; !slices.Equal(page.Code, want) {
		t.Errorf("commands %q on a stopped stage, want only %q: attach, shell and ship would start it", page.Code, want)
	}
}

func TestAGoneStageOffersNoCommandAndSaysWhenTheHallForgetsIt(t *testing.T) {
	view := pageView(goneStage("past"))
	page := showPage(t, pageScenario{Hash: "open=past", View: view})
	if len(page.Code) != 0 {
		t.Errorf("commands %q on a gone stage", page.Code)
	}
	if !strings.Contains(page.RowsText, "[hall] keep") {
		t.Errorf("page says %q, want when the hall forgets a gone stage", page.RowsText)
	}
}

func goneStage(slug string) stageRecord {
	record := stoppedStage(slug)
	record.State = "gone"
	return record
}

func remember(view hallView, slugs ...string) hallView {
	for i := range view.Stages {
		if slices.Contains(slugs, view.Stages[i].Slug) {
			view.Stages[i].Remembered = "2026-11-20T11:00:00Z"
		}
	}
	return view
}

func TestStagesThatAreNotRunningFoldIntoOneClosedLineThatCountsThem(t *testing.T) {
	view := remember(pageView(pageStage("fix", 0), stoppedStage("quiet-one"), stoppedStage("seen-stopping"), goneStage("long-gone")), "seen-stopping", "long-gone")
	page := showPage(t, pageScenario{View: view})
	if !strings.Contains(page.RowsText, "fix") {
		t.Errorf("rows %q lack the running stage", page.RowsText)
	}
	for _, slug := range []string{"quiet-one", "seen-stopping", "long-gone"} {
		if strings.Contains(page.RowsText, slug) {
			t.Errorf("rows %q show %s before the fold is opened", page.RowsText, slug)
		}
	}
	if !strings.Contains(page.RowsText, "3 not running · 2 stopped · 1 gone") {
		t.Errorf("rows %q, want the fold to count what it holds", page.RowsText)
	}
	page = showPage(t, pageScenario{Clicks: []string{"fold"}, View: view})
	for _, slug := range []string{"quiet-one", "seen-stopping", "long-gone"} {
		if !strings.Contains(page.RowsText, slug) {
			t.Errorf("rows %q lack %s once the fold is opened", page.RowsText, slug)
		}
	}
	page = showPage(t, pageScenario{Clicks: []string{"fold", "fold"}, View: view})
	if strings.Contains(page.RowsText, "long-gone") {
		t.Errorf("rows %q still show long-gone after the fold is closed again", page.RowsText)
	}
}

func TestALinkThatOpensAStageInTheFoldOpensTheFold(t *testing.T) {
	view := remember(pageView(pageStage("fix", 0), goneStage("long-gone")), "long-gone")
	page := showPage(t, pageScenario{Hash: "open=long-gone", View: view})
	if page.OpenDetails != 1 || !strings.Contains(page.RowsText, "long-gone") {
		t.Errorf("open details %d, rows %q; want long-gone shown open", page.OpenDetails, page.RowsText)
	}
}

func finishedRunsView() hallView {
	view := pageView()
	view.Scoreboard = []scoreRow{{
		Repository: "acme/a-repository-with-a-long-name", Runs: 2, Succeeded: 1, Failed: 1, Tokens: 1412000, TokensAtLeast: true,
		Finished: []finishedRun{
			{Stage: "fix", LastSeenAt: "2026-11-20T11:30:00Z", Activity: activityRecord{
				Provider: "loop", ID: "b", Title: "Retry the flaky upload", Status: "failed", RawStatus: "crashed", Reason: "the tests timed out",
				Round: &activityRound{Current: 3}, StartedAt: "2026-11-20T10:00:00Z", UpdatedAt: "2026-11-20T11:29:00Z",
				Counters: &activityCounters{Tokens: &counter{Value: 412000, AtLeast: true}, ElapsedSeconds: &counter{Value: 5340}},
			}},
			{Stage: "docs", LastSeenAt: "2026-11-20T09:00:00Z", Activity: activityRecord{
				Provider: "loop", ID: "a", Title: "Fix the login redirect", Status: "succeeded",
				Steps:    []activityStep{{Name: "plan", State: "done"}, {Name: "review", State: "done"}},
				Counters: &activityCounters{Tokens: &counter{Value: 1000000}, Cost: &counter{Value: 3.5, Currency: "USD"}, ElapsedSeconds: &counter{Value: 1920}},
			}},
		},
	}}
	return view
}

func TestAFinishedRunsRowOpensItsRunsInADialogNewestFirst(t *testing.T) {
	page := showPage(t, pageScenario{Clicks: []string{"runs acme/a-repository-with-a-long-name"}, View: finishedRunsView()})
	runs := page.RunsDialog
	if !runs.Open || runs.Title != "acme/a-repository-with-a-long-name" || page.Hash != "#runs=acme%2Fa-repository-with-a-long-name" {
		t.Fatalf("runs dialog %+v, hash %q; want it open on the repository and linked", runs, page.Hash)
	}
	if runs.Facts != "2 runs · 1 succeeded · 1 failed · 0 stopped · ≥1.4M tokens" {
		t.Errorf("facts %q", runs.Facts)
	}
	if !slices.Equal(runs.Titles, []string{"Retry the flaky upload", "Fix the login redirect"}) {
		t.Errorf("runs %q, want the newest first", runs.Titles)
	}
	for _, want := range []string{"failed (crashed)", "the tests timed out", "fix", "loop", "round 3", "≥412k tokens", "1h 29m",
		"started 2026-11-20T10:00:00Z", "updated 2026-11-20T11:29:00Z", "last seen 2026-11-20T11:30:00Z",
		"succeeded", "stage docs", "1.0M tokens", "3.50 USD", "plan ✓", "review ✓"} {
		if !strings.Contains(runs.Text, want) {
			t.Errorf("runs dialog says %q, want %q", runs.Text, want)
		}
	}
	if !strings.Contains(runs.Text, "3.50 USD · 32m") || strings.Contains(runs.Text, "32m 0s") {
		t.Errorf("runs dialog says %q, want a whole number of minutes without 0s", runs.Text)
	}
}

func TestClosingTheRunsDialogClearsItsLinkAndALinkOpensIt(t *testing.T) {
	for _, closing := range []string{"close-runs", "escape-runs"} {
		page := showPage(t, pageScenario{Clicks: []string{"runs acme/a-repository-with-a-long-name", closing}, View: finishedRunsView()})
		if page.RunsDialog.Open || page.Hash != "" {
			t.Errorf("%s: open %v, hash %q", closing, page.RunsDialog.Open, page.Hash)
		}
	}
	page := showPage(t, pageScenario{Hash: "runs=acme%2Fa-repository-with-a-long-name", View: finishedRunsView()})
	if !page.RunsDialog.Open || page.RunsDialog.Title != "acme/a-repository-with-a-long-name" {
		t.Errorf("runs dialog %+v from a link", page.RunsDialog)
	}
	page = showPage(t, pageScenario{Hash: "runs=acme%2Fnone", View: finishedRunsView()})
	if page.RunsDialog.Open {
		t.Errorf("a link to a repository with no finished runs opened %+v", page.RunsDialog)
	}
}

func TestAFinishedRunsRowShowsTheWholeRepositoryNameOnHover(t *testing.T) {
	page := showPage(t, pageScenario{View: finishedRunsView()})
	if !slices.Contains(page.ScoreboardTitles, "acme/a-repository-with-a-long-name") {
		t.Errorf("titles %q, want the full name for a name the row shortens", page.ScoreboardTitles)
	}
}

func waitingOnSecurity(slug string) stageRecord {
	record := pageStage(slug, 0)
	members := record.Activities[0].Groups[1].Members
	members[0].State, members[1].State = "waiting", "idle"
	return record
}

func TestEachStageOpensItsOwnGraphInADialog(t *testing.T) {
	page := showPage(t, pageScenario{Clicks: []string{"graph fix"}, View: pageView(pageStage("docs", 0), pageStage("fix", 0))})
	if !page.Dialog.Open || page.Dialog.Title != "fix" || page.Hash != "#graph=fix" {
		t.Fatalf("dialog %+v, hash %q; want fix's graph open and linked", page.Dialog, page.Hash)
	}
	for _, want := range []string{"fix", "Fix the login redirect", "builders", "lead", "reviewers", "security", "style", "sessions", "go test ./..."} {
		if !slices.Contains(page.Dialog.Labels, want) {
			t.Errorf("graph %q lacks %q", page.Dialog.Labels, want)
		}
	}
	if slices.Contains(page.Dialog.Labels, "docs") {
		t.Errorf("fix's graph draws another stage: %q", page.Dialog.Labels)
	}
	if page.Dialog.Link != "#graph=fix" {
		t.Errorf("link %q, want only the part that names the stage, so the token stays out of screen shares", page.Dialog.Link)
	}
}

func TestAStageWithNoActivitySaysSoInsteadOfShowingADash(t *testing.T) {
	quiet := pageStage("docs", 0)
	quiet.Activities = []activityRecord{}
	page := showPage(t, pageScenario{Clicks: []string{"graph docs"}, View: pageView(quiet)})
	if !slices.Equal(page.Activities, []string{"No activity reported"}) {
		t.Errorf("activity line %q", page.Activities)
	}
	if page.Dialog.Facts != "live" {
		t.Errorf("dialog facts %q, want no dash", page.Dialog.Facts)
	}
}

func TestAnOpenedStageCountsTokensTheWayItsSummaryDoes(t *testing.T) {
	record := pageStage("fix", 0)
	record.Activities[0].Counters = &activityCounters{Tokens: &counter{Value: 412000, AtLeast: true}}
	page := showPage(t, pageScenario{Hash: "open=fix", View: pageView(record)})
	text := strings.Join(page.Activities, " | ")
	if !strings.Contains(page.RowsText, "· ≥412k tokens") || strings.Contains(page.RowsText, "412000") {
		t.Errorf("page says %q (activities %q), want ≥412k tokens in the summary and the detail alike", page.RowsText, text)
	}
}

func TestFinishedRunsCountTokensTheWayTheStagesDo(t *testing.T) {
	view := pageView()
	view.Scoreboard = []scoreRow{{Repository: "acme/web", Runs: 4, Succeeded: 4, Tokens: 3480000, TokensAtLeast: true}}
	page := showPage(t, pageScenario{View: view})
	if !strings.Contains(page.Scoreboard, "≥3.5M tokens") || strings.Contains(page.Scoreboard, "3,480,000") {
		t.Errorf("finished runs say %q, want ≥3.5M tokens", page.Scoreboard)
	}
}

func TestTheGraphDialogStartsOnTheAgentThatNeedsYou(t *testing.T) {
	page := showPage(t, pageScenario{Clicks: []string{"graph fix", "copy stage attach fix 5e6f7a8b"}, View: pageView(waitingOnSecurity("fix"))})
	if page.Dialog.Picked != "security" {
		t.Fatalf("picked %q, want the waiting security agent", page.Dialog.Picked)
	}
	if want := []string{"stage attach fix 5e6f7a8b", "stage attach fix 5e6f7a8b --watch"}; !slices.Equal(page.Dialog.Code, want) {
		t.Errorf("commands %q, want %q", page.Dialog.Code, want)
	}
	if !slices.Equal(page.Copied, []string{"stage attach fix 5e6f7a8b"}) {
		t.Errorf("copied %q", page.Copied)
	}
}

func TestClickingAnAgentInTheGraphShowsItsTerminalLinesAndHowToReachIt(t *testing.T) {
	page := showPage(t, pageScenario{Clicks: []string{"graph fix", "agent go test ./..."}, View: pageView(pageStage("fix", 0))})
	if page.Dialog.Picked != "go test ./..." || page.Dialog.Tail != "ok" {
		t.Errorf("picked %q with terminal %q, want the job and its last line", page.Dialog.Picked, page.Dialog.Tail)
	}
	if want := []string{"stage job output fix 1 --follow"}; !slices.Equal(page.Dialog.Code, want) {
		t.Errorf("commands %q, want %q", page.Dialog.Code, want)
	}
	page = showPage(t, pageScenario{Clicks: []string{"graph fix", "agent lead"}, View: pageView(pageStage("fix", 0))})
	if want := []string{"stage attach fix 1a2b3c4d", "stage attach fix 1a2b3c4d --watch"}; page.Dialog.Picked != "lead" || !slices.Equal(page.Dialog.Code, want) {
		t.Errorf("picked %q with commands %q, want lead and %q", page.Dialog.Picked, page.Dialog.Code, want)
	}
}

func TestClosingTheGraphDialogClearsItsLink(t *testing.T) {
	for _, closing := range []string{"close", "escape"} {
		page := showPage(t, pageScenario{Clicks: []string{"graph fix", closing}, View: pageView(pageStage("fix", 0))})
		if page.Dialog.Open || page.Hash != "" {
			t.Errorf("%s: open %v, hash %q", closing, page.Dialog.Open, page.Hash)
		}
	}
}

func TestALinkOpensAStagesGraphDialog(t *testing.T) {
	page := showPage(t, pageScenario{Hash: "graph=fix", View: pageView(pageStage("fix", 0))})
	if !page.Dialog.Open || page.Dialog.Title != "fix" {
		t.Errorf("dialog %+v, want fix's graph", page.Dialog)
	}
	page = showPage(t, pageScenario{Hash: "graph=gone", View: pageView(pageStage("fix", 0))})
	if page.Dialog.Open {
		t.Errorf("a link to a stage the hall does not have opened %+v", page.Dialog)
	}
}

func TestAStoppedStagesGraphOffersNothingToAttachTo(t *testing.T) {
	stopped := pageStage("fix", 0)
	stopped.State = "stopped"
	page := showPage(t, pageScenario{Clicks: []string{"graph fix", "agent lead"}, View: pageView(stopped)})
	if len(page.Dialog.Code) != 0 || !strings.Contains(page.Dialog.Text, "not running") {
		t.Errorf("commands %q, text %q; want none, and that the stage is not running", page.Dialog.Code, page.Dialog.Text)
	}
}

func numberedLines(from, to int) []string {
	lines := make([]string, 0, to-from+1)
	for i := from; i <= to; i++ {
		lines = append(lines, fmt.Sprintf("line %03d", i))
	}
	return lines
}

func stageWithLeadTail(slug string, tail []string) stageRecord {
	record := pageStage(slug, 1)
	record.Activities[0].Groups[1].Members[1].State = "idle"
	record.Sessions.Items[0].Tail = tail
	return record
}

func TestTheGraphTerminalStartsAtTheBottomAndFollowsNewLinesAcrossPolls(t *testing.T) {
	first := pageView(stageWithLeadTail("fix", numberedLines(1, 20)))
	second := pageView(stageWithLeadTail("fix", numberedLines(6, 25)))
	page := showPage(t, pageScenario{
		Views:  []hallView{first, second},
		Clicks: []string{"graph fix", "remember-terminal", "poll"},
	})
	if !page.Dialog.SameTerminal {
		t.Errorf("poll replaced the terminal element instead of updating it in place")
	}
	if !page.Dialog.Following {
		t.Errorf("terminal stopped following new output: label %q", page.Dialog.FollowLabel)
	}
	if page.Dialog.ScrollTop != page.Dialog.ScrollHeight || page.Dialog.ScrollHeight != 25*20 {
		t.Errorf("scrollTop %d, scrollHeight %d; want pinned to bottom of 25 stitched lines", page.Dialog.ScrollTop, page.Dialog.ScrollHeight)
	}
	if got := strings.Split(page.Dialog.Tail, "\n"); !slices.Equal(got, numberedLines(1, 25)) {
		t.Errorf("stitched tail has %d lines (%q..%q), want lines 1..25", len(got), got[0], got[len(got)-1])
	}
}

func TestScrollingUpInTheGraphTerminalPausesFollowingAndKeepsPositionAcrossPolls(t *testing.T) {
	first := pageView(stageWithLeadTail("fix", numberedLines(1, 20)))
	second := pageView(stageWithLeadTail("fix", numberedLines(6, 25)))
	second.Stages[0].Summary.Age = "2m"
	page := showPage(t, pageScenario{
		Views:  []hallView{first, second},
		Clicks: []string{"graph fix", "remember-terminal", "scroll-terminal 40", "poll"},
	})
	if !page.Dialog.SameTerminal {
		t.Errorf("poll replaced the terminal element while the user was scrolled up")
	}
	if page.Dialog.Following {
		t.Errorf("scrolling up left following enabled")
	}
	if page.Dialog.ScrollTop != 40 {
		t.Errorf("scrollTop jumped to %d, want 40", page.Dialog.ScrollTop)
	}
	if !strings.Contains(page.Dialog.FollowLabel, "5 new") {
		t.Errorf("follow button says %q, want it to note 5 new lines", page.Dialog.FollowLabel)
	}
	resumed := showPage(t, pageScenario{
		Views:  []hallView{first, second},
		Clicks: []string{"graph fix", "scroll-terminal 40", "poll", "follow"},
	})
	if !resumed.Dialog.Following || resumed.Dialog.ScrollTop != resumed.Dialog.ScrollHeight {
		t.Errorf("after clicking jump to latest: following %v, scrollTop %d/%d", resumed.Dialog.Following, resumed.Dialog.ScrollTop, resumed.Dialog.ScrollHeight)
	}
	scrolledBack := showPage(t, pageScenario{
		Views:  []hallView{first, second},
		Clicks: []string{"graph fix", "scroll-terminal 40", "poll", "scroll-terminal 400"},
	})
	if !scrolledBack.Dialog.Following || scrolledBack.Dialog.FollowLabel != "Following" {
		t.Errorf("scrolling back to the bottom did not resume following: following %v, label %q", scrolledBack.Dialog.Following, scrolledBack.Dialog.FollowLabel)
	}
}

func TestTheGraphTerminalStitchesOverlappingOutputWhenAStatusLineRedraws(t *testing.T) {
	first := append(numberedLines(1, 10), "⠋ working 10s")
	second := append(numberedLines(4, 10), "line 011", "line 012", "⠙ working 20s")
	page := showPage(t, pageScenario{
		Views:  []hallView{pageView(stageWithLeadTail("fix", first)), pageView(stageWithLeadTail("fix", second))},
		Clicks: []string{"graph fix", "remember-terminal", "poll"},
	})
	want := append(numberedLines(1, 12), "⠙ working 20s")
	if got := strings.Split(page.Dialog.Tail, "\n"); !slices.Equal(got, want) {
		t.Errorf("tail %q, want %q", got, want)
	}
	if !page.Dialog.SameTerminal {
		t.Errorf("redrawing a status line replaced the terminal element")
	}
}

func TestTheGraphTerminalHistoryIsBoundedAndSwitchingAgentsResumesFollowing(t *testing.T) {
	var views []hallView
	for step := 0; step < 8; step++ {
		start := step*150 + 1
		views = append(views, pageView(stageWithLeadTail("fix", numberedLines(start, start+199))))
	}
	clicks := []string{"graph fix", "scroll-terminal 60", "poll", "poll", "poll", "poll", "poll", "poll", "poll"}
	page := showPage(t, pageScenario{Views: views, Clicks: clicks})
	lines := strings.Split(page.Dialog.Tail, "\n")
	if len(lines) != 1000 {
		t.Fatalf("bounded tail has %d lines, want 1000", len(lines))
	}
	if lines[0] != "line 251" || lines[len(lines)-1] != "line 1250" {
		t.Errorf("bounded tail spans %q..%q, want line 251..line 1250", lines[0], lines[len(lines)-1])
	}
	switched := showPage(t, pageScenario{
		Views:  views[:2],
		Clicks: []string{"graph fix", "scroll-terminal 40", "agent go test ./..."},
	})
	if switched.Dialog.Picked != "go test ./..." || !switched.Dialog.Following || switched.Dialog.ScrollTop != switched.Dialog.ScrollHeight {
		t.Errorf("after switching agents: picked %q, following %v, scrollTop %d/%d", switched.Dialog.Picked, switched.Dialog.Following, switched.Dialog.ScrollTop, switched.Dialog.ScrollHeight)
	}
}

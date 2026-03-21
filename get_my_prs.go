package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	githubAPIBaseURL = "https://api.github.com"
	colorReset       = "\033[0m"
	colorBlue        = "\033[34m"
	colorGreen       = "\033[32m"
	colorYellow      = "\033[33m"
	colorRed         = "\033[31m"
)

type GitHubSearchResponse struct {
	TotalCount int           `json:"total_count"`
	Items      []GitHubIssue `json:"items"`
}

type GitHubIssue struct {
	Number   int        `json:"number"`
	Title    string     `json:"title"`
	HTMLURL  string     `json:"html_url"`
	State    string     `json:"state"`
	ClosedAt time.Time  `json:"closed_at"`
	User     GitHubUser `json:"user"`
}

type GitHubUser struct {
	Login string `json:"login"`
}

// Config holds the application configuration
type Config struct {
	Token        string
	Organization string
	Username     string
	Limit        int
	Since        string
	JoinedDate   time.Time
	ShowWeekly   bool
}

// WeeklyStats holds PR counts for a specific week
type WeeklyStats struct {
	WeekNumber int
	StartDate  time.Time
	EndDate    time.Time
	Authored   []GitHubIssue
	Reviewed   []GitHubIssue
}

func main() {
	// Parse command-line flags
	org := flag.String("org", "deliveroo", "GitHub organization")
	limit := flag.Int("limit", 500, "Maximum PRs per category")
	since := flag.String("since", "", "Only PRs merged since date (YYYY-MM-DD)")
	joined := flag.String("joined", "", "Date you joined the org (YYYY-MM-DD) - will auto-detect if not provided")
	weekly := flag.Bool("weekly", true, "Show week-by-week breakdown")
	flag.Parse()

	// Get GitHub token
	token, err := getGitHubToken()
	if err != nil {
		fmt.Printf("%sError: %v%s\n", colorRed, err, colorReset)
		fmt.Println("Set GITHUB_TOKEN environment variable or authenticate with 'gh auth login'")
		os.Exit(1)
	}

	// Get current user
	username, err := getCurrentUser(token)
	if err != nil {
		fmt.Printf("%sError getting current user: %v%s\n", colorRed, err, colorReset)
		os.Exit(1)
	}

	// Fetch authored and reviewed PRs first
	fmt.Printf("%sGitHub User: %s%s\n", colorBlue, username, colorReset)
	fmt.Println("Fetching PRs...")

	tempConfig := Config{
		Token:        token,
		Organization: *org,
		Username:     username,
		Limit:        *limit,
		Since:        *since,
	}

	authoredPRs, err := searchPRs(tempConfig, "author")
	if err != nil {
		fmt.Printf("%sError fetching authored PRs: %v%s\n", colorRed, err, colorReset)
		os.Exit(1)
	}

	reviewedPRs, err := searchPRs(tempConfig, "reviewed-by")
	if err != nil {
		fmt.Printf("%sError fetching reviewed PRs: %v%s\n", colorRed, err, colorReset)
		os.Exit(1)
	}

	// Determine join date
	var joinDate time.Time
	if *joined != "" {
		joinDate, err = time.Parse("2006-01-02", *joined)
		if err != nil {
			fmt.Printf("%sError parsing joined date: %v%s\n", colorRed, err, colorReset)
			os.Exit(1)
		}
	} else {
		// Auto-detect from first PR
		joinDate = findEarliestPRDate(authoredPRs, reviewedPRs)
		if joinDate.IsZero() {
			fmt.Printf("%sWarning: Could not auto-detect join date. Use --joined flag.%s\n", colorYellow, colorReset)
			*weekly = false
		} else {
			fmt.Printf("%sAuto-detected first contribution: %s%s\n", colorYellow, joinDate.Format("2006-01-02"), colorReset)
		}
	}

	config := Config{
		Token:        token,
		Organization: *org,
		Username:     username,
		Limit:        *limit,
		Since:        *since,
		JoinedDate:   joinDate,
		ShowWeekly:   *weekly,
	}

	fmt.Println()

	if config.ShowWeekly && !joinDate.IsZero() {
		// Show weekly breakdown
		showWeeklyBreakdown(config, authoredPRs, reviewedPRs)
	} else {
		// Show simple list
		fmt.Printf("%s=== Pull Requests You've Authored (Merged) ===%s\n\n", colorBlue, colorReset)
		printPRs(authoredPRs)

		fmt.Printf("\n%s=== Pull Requests You've Reviewed (Merged) ===%s\n\n", colorBlue, colorReset)
		printPRs(reviewedPRs)

		// Summary
		fmt.Printf("\n%s=== Summary ===%s\n", colorBlue, colorReset)
		fmt.Printf("  %sAuthored & Merged:%s %d PRs\n", colorGreen, colorReset, len(authoredPRs))
		fmt.Printf("  %sReviewed & Merged:%s %d PRs\n", colorGreen, colorReset, len(reviewedPRs))
		fmt.Printf("  %sTotal Contribution:%s %d PRs\n", colorGreen, colorReset, len(authoredPRs)+len(reviewedPRs))
	}
}

// getGitHubToken retrieves the GitHub token from environment or gh CLI config
func getGitHubToken() (string, error) {
	// Try environment variable first
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		return token, nil
	}

	// Try gh CLI config
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not get home directory: %w", err)
	}

	ghConfigPath := filepath.Join(homeDir, ".config", "gh", "hosts.yml")
	data, err := os.ReadFile(ghConfigPath)
	if err != nil {
		return "", fmt.Errorf("no GITHUB_TOKEN found and could not read gh config: %w", err)
	}

	// Parse simple YAML to extract token
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "oauth_token:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1]), nil
			}
		}
	}

	return "", fmt.Errorf("no GitHub token found")
}

// getCurrentUser gets the authenticated user's username
func getCurrentUser(token string) (string, error) {
	req, err := http.NewRequest("GET", githubAPIBaseURL+"/user", nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("GitHub API error: %s - %s", resp.Status, string(body))
	}

	var user GitHubUser
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return "", err
	}

	return user.Login, nil
}

// searchPRs searches for PRs based on the search type (author or reviewed-by)
func searchPRs(config Config, searchType string) ([]GitHubIssue, error) {
	// Build search query
	query := fmt.Sprintf("org:%s type:pr is:merged base:main base:master", config.Organization)

	switch searchType {
	case "author":
		query += fmt.Sprintf(" author:%s", config.Username)
	case "reviewed-by":
		query += fmt.Sprintf(" reviewed-by:%s -author:%s", config.Username, config.Username)
	}

	if config.Since != "" {
		query += fmt.Sprintf(" merged:>=%s", config.Since)
	}

	// Build URL with proper encoding
	apiURL := fmt.Sprintf("%s/search/issues", githubAPIBaseURL)
	params := url.Values{}
	params.Add("q", query)
	params.Add("per_page", fmt.Sprintf("%d", config.Limit))
	params.Add("sort", "updated")
	params.Add("order", "desc")

	fullURL := fmt.Sprintf("%s?%s", apiURL, params.Encode())

	// Make request
	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+config.Token)
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("GitHub API error: %s - %s", resp.Status, string(body))
	}

	var searchResp GitHubSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, err
	}

	return searchResp.Items, nil
}

// printPRs prints PRs in the simple format: "TITLE: URL"
func printPRs(prs []GitHubIssue) {
	if len(prs) == 0 {
		fmt.Printf("  %sNo PRs found%s\n", colorYellow, colorReset)
		return
	}

	for _, pr := range prs {
		fmt.Printf("%s: %s\n", pr.Title, pr.HTMLURL)
	}
}

// findEarliestPRDate finds the earliest PR date from all PRs
func findEarliestPRDate(authoredPRs, reviewedPRs []GitHubIssue) time.Time {
	var earliest time.Time

	for _, pr := range authoredPRs {
		if earliest.IsZero() || pr.ClosedAt.Before(earliest) {
			earliest = pr.ClosedAt
		}
	}

	for _, pr := range reviewedPRs {
		if earliest.IsZero() || pr.ClosedAt.Before(earliest) {
			earliest = pr.ClosedAt
		}
	}

	return earliest
}

// getCalendarWeek returns the calendar week number for a given date relative to join date
// Week 1 starts on the Monday of the week containing the join date
func getCalendarWeek(joinDate, prDate time.Time) (int, time.Time, time.Time) {
	// Find the Monday of the week containing join date (Week 1 start)
	joinWeekday := int(joinDate.Weekday())
	if joinWeekday == 0 { // Sunday
		joinWeekday = 7
	}
	daysToMonday := joinWeekday - 1
	week1Start := joinDate.AddDate(0, 0, -daysToMonday).Truncate(24 * time.Hour)

	// Calculate which week this PR falls into
	daysSinceWeek1 := int(prDate.Sub(week1Start).Hours() / 24)
	weekNumber := (daysSinceWeek1 / 7) + 1

	// Calculate week boundaries
	weekStart := week1Start.AddDate(0, 0, (weekNumber-1)*7)
	weekEnd := weekStart.AddDate(0, 0, 6)

	return weekNumber, weekStart, weekEnd
}

// showWeeklyBreakdown displays PRs grouped by calendar week
func showWeeklyBreakdown(config Config, authoredPRs, reviewedPRs []GitHubIssue) {
	// Group PRs by week
	weeklyData := make(map[int]*WeeklyStats)

	// Process authored PRs
	for _, pr := range authoredPRs {
		weekNum, weekStart, weekEnd := getCalendarWeek(config.JoinedDate, pr.ClosedAt)

		if _, exists := weeklyData[weekNum]; !exists {
			weeklyData[weekNum] = &WeeklyStats{
				WeekNumber: weekNum,
				StartDate:  weekStart,
				EndDate:    weekEnd,
				Authored:   []GitHubIssue{},
				Reviewed:   []GitHubIssue{},
			}
		}
		weeklyData[weekNum].Authored = append(weeklyData[weekNum].Authored, pr)
	}

	// Process reviewed PRs
	for _, pr := range reviewedPRs {
		weekNum, weekStart, weekEnd := getCalendarWeek(config.JoinedDate, pr.ClosedAt)

		if _, exists := weeklyData[weekNum]; !exists {
			weeklyData[weekNum] = &WeeklyStats{
				WeekNumber: weekNum,
				StartDate:  weekStart,
				EndDate:    weekEnd,
				Authored:   []GitHubIssue{},
				Reviewed:   []GitHubIssue{},
			}
		}
		weeklyData[weekNum].Reviewed = append(weeklyData[weekNum].Reviewed, pr)
	}

	// Sort weeks
	var weeks []int
	for week := range weeklyData {
		weeks = append(weeks, week)
	}

	// Simple bubble sort
	for i := 0; i < len(weeks); i++ {
		for j := i + 1; j < len(weeks); j++ {
			if weeks[i] > weeks[j] {
				weeks[i], weeks[j] = weeks[j], weeks[i]
			}
		}
	}

	// Display week by week
	fmt.Printf("%s=== Weekly Breakdown ===%s\n", colorBlue, colorReset)
	fmt.Printf("%sJoined: %s (Week 1 starts %s)%s\n\n",
		colorYellow,
		config.JoinedDate.Format("2006-01-02"),
		weeklyData[1].StartDate.Format("Mon, Jan 2"),
		colorReset)

	totalAuthored := 0
	totalReviewed := 0
	fmt.Printf("%s=== Authored ===%s\n", colorBlue, colorReset)
	for _, weekNum := range weeks {
		week := weeklyData[weekNum]
		authoredCount := len(week.Authored)
		totalAuthored += authoredCount

		fmt.Printf("Week %d (%s - %s)\n",
			weekNum,
			week.StartDate.Format("Jan 2"),
			week.EndDate.Format("Jan 2, 2006"))

		if authoredCount > 0 {
			for _, pr := range week.Authored {
				fmt.Printf("%s #%s %s\n", pr.Title, path.Base(pr.HTMLURL), pr.HTMLURL)
			}
		}

		if authoredCount == 0 {
			fmt.Printf("  %sNo authored PRs this week%s\n", colorYellow, colorReset)
		}

		fmt.Println()
	}
	fmt.Printf("%s=== Reviewed ===%s\n", colorBlue, colorReset)

	for _, weekNum := range weeks {
		week := weeklyData[weekNum]
		reviewedCount := len(week.Reviewed)
		totalReviewed += reviewedCount

		fmt.Printf("Week %d (%s - %s)\n",
			weekNum,
			week.StartDate.Format("Jan 2"),
			week.EndDate.Format("Jan 2, 2006"))

		if reviewedCount > 0 {
			for _, pr := range week.Reviewed {
				fmt.Printf("%s #%s %s\n", pr.Title, path.Base(pr.HTMLURL), pr.HTMLURL)
			}
		}

		if reviewedCount == 0 {
			fmt.Printf("  %sNo reviewed PRs this week%s\n", colorYellow, colorReset)
		}

		fmt.Println()
	}

	// Final summary
	fmt.Printf("%s=== Total Summary ===%s\n", colorBlue, colorReset)
	fmt.Printf("  %sTotal Weeks:%s %d\n", colorGreen, colorReset, len(weeks))
	fmt.Printf("  %sAuthored & Merged:%s %d PRs\n", colorGreen, colorReset, totalAuthored)
	fmt.Printf("  %sReviewed & Merged:%s %d PRs\n", colorGreen, colorReset, totalReviewed)
	fmt.Printf("  %sTotal Contribution:%s %d PRs\n", colorGreen, colorReset, totalAuthored+totalReviewed)
	fmt.Printf("  %sAverage authored per week:%s %.1f PRs\n", colorGreen, colorReset, float64(totalAuthored)/float64(len(weeks)))
	fmt.Printf("  %sAverage reviewed per week:%s %.1f PRs\n", colorGreen, colorReset, float64(totalReviewed)/float64(len(weeks)))
}

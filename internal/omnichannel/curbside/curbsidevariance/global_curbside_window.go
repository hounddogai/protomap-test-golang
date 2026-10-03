package curbsidevariance

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalCurbsideWindowStatus where a global curbside window is in its life cycle.
type GlobalCurbsideWindowStatus string

const (
	GlobalCurbsideWindowStatusDraft     GlobalCurbsideWindowStatus = "draft"
	GlobalCurbsideWindowStatusPending   GlobalCurbsideWindowStatus = "pending"
	GlobalCurbsideWindowStatusActive    GlobalCurbsideWindowStatus = "active"
	GlobalCurbsideWindowStatusSuspended GlobalCurbsideWindowStatus = "suspended"
	GlobalCurbsideWindowStatusClosed    GlobalCurbsideWindowStatus = "closed"
)

// GlobalCurbsideWindow is one global curbside window, with what the planners need to act on it.
type GlobalCurbsideWindow struct {
	Code       string
	Name       string
	UpdatedAt  int
	BasketSize int
	Summary    string
	Score      float64
	BatchSize  int
	Status     GlobalCurbsideWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCurbsideWindow) IsTerminal() bool {
	switch g.Status {
	case GlobalCurbsideWindowStatusClosed:
		return true
	}
	return false
}

func (g *GlobalCurbsideWindow) CanMoveTo(next GlobalCurbsideWindowStatus) bool {
	switch g.Status {
	case GlobalCurbsideWindowStatusDraft:
		switch next {
		case GlobalCurbsideWindowStatusPending:
			return true
		}
		return false
	case GlobalCurbsideWindowStatusPending:
		return next == GlobalCurbsideWindowStatusSuspended || next == GlobalCurbsideWindowStatusClosed
	case GlobalCurbsideWindowStatusActive:
		switch next {
		case GlobalCurbsideWindowStatusClosed:
			return true
		}
		return false
	case GlobalCurbsideWindowStatusSuspended:
		return next == GlobalCurbsideWindowStatusClosed
	}
	return false
}

func (g *GlobalCurbsideWindow) MoveTo(next GlobalCurbsideWindowStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global curbside window %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalCurbsideWindow) Label() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Name)
}

func (g *GlobalCurbsideWindow) AdjustedExposure() float64 {
	return math.Round(float64(g.UpdatedAt)*float64(g.BatchSize)*100) / 100
}

func (g *GlobalCurbsideWindow) Copy() *GlobalCurbsideWindow {
	return &GlobalCurbsideWindow{
		Code:       g.Code,
		Name:       g.Name,
		UpdatedAt:  g.UpdatedAt,
		BasketSize: g.BasketSize,
		Summary:    g.Summary,
		Score:      g.Score,
		BatchSize:  g.BatchSize,
		Status:     g.Status,
	}
}

func (g *GlobalCurbsideWindow) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalCurbsideWindow starts a global curbside window in status draft.
func NewGlobalCurbsideWindow(code string, name string) *GlobalCurbsideWindow {
	return &GlobalCurbsideWindow{
		Code:       code,
		Name:       name,
		UpdatedAt:  0,
		BasketSize: 0,
		Summary:    "",
		Score:      0.0,
		BatchSize:  0,
		Status:     GlobalCurbsideWindowStatusDraft,
	}
}

// GlobalCurbsideWindowRule is a rule a global curbside window must pass. Check returns its problems, or none.
type GlobalCurbsideWindowRule interface {
	Check(item *GlobalCurbsideWindow) []string
}

type GlobalCurbsideWindowScoreRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalCurbsideWindowRule = (*GlobalCurbsideWindowScoreRangeRule)(nil)

func (g *GlobalCurbsideWindowScoreRangeRule) Check(item *GlobalCurbsideWindow) []string {
	value := item.Score
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalCurbsideWindowCodeLengthRule struct {
	MaxLength int
}

var _ GlobalCurbsideWindowRule = (*GlobalCurbsideWindowCodeLengthRule)(nil)

func (g *GlobalCurbsideWindowCodeLengthRule) Check(item *GlobalCurbsideWindow) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCurbsideWindowNameLengthRule struct {
	MaxLength int
}

var _ GlobalCurbsideWindowRule = (*GlobalCurbsideWindowNameLengthRule)(nil)

func (g *GlobalCurbsideWindowNameLengthRule) Check(item *GlobalCurbsideWindow) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCurbsideWindowBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ GlobalCurbsideWindowRule = (*GlobalCurbsideWindowBasketSizeRangeRule)(nil)

func (g *GlobalCurbsideWindowBasketSizeRangeRule) Check(item *GlobalCurbsideWindow) []string {
	value := item.BasketSize
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalCurbsideWindowAllowedNameRule struct {
	Allowed []string
}

var _ GlobalCurbsideWindowRule = (*GlobalCurbsideWindowAllowedNameRule)(nil)

func (g *GlobalCurbsideWindowAllowedNameRule) Check(item *GlobalCurbsideWindow) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type GlobalCurbsideWindowRequiredSummaryRule struct {
	Message string
}

var _ GlobalCurbsideWindowRule = (*GlobalCurbsideWindowRequiredSummaryRule)(nil)

func (g *GlobalCurbsideWindowRequiredSummaryRule) Check(item *GlobalCurbsideWindow) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalCurbsideWindowValidator runs every rule of a global curbside window.
type GlobalCurbsideWindowValidator struct {
	Rules []GlobalCurbsideWindowRule
}

func (g *GlobalCurbsideWindowValidator) Validate(item *GlobalCurbsideWindow) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalCurbsideWindowValidator) RequireValid(item *GlobalCurbsideWindow) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCurbsideWindowValidator) ValidateAll(items []*GlobalCurbsideWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCurbsideWindowValidator() *GlobalCurbsideWindowValidator {
	return &GlobalCurbsideWindowValidator{
		Rules: []GlobalCurbsideWindowRule{
			&GlobalCurbsideWindowScoreRangeRule{Min: 3.4, Max: 3665.6},
			&GlobalCurbsideWindowCodeLengthRule{MaxLength: 1000},
			&GlobalCurbsideWindowNameLengthRule{MaxLength: 16},
			&GlobalCurbsideWindowBasketSizeRangeRule{Min: 3600, Max: 3600},
			&GlobalCurbsideWindowAllowedNameRule{Allowed: []string{"legacy", "pending", "legacy"}},
			&GlobalCurbsideWindowRequiredSummaryRule{Message: "global curbside window needs a value"},
		},
	}
}

// GlobalCurbsideWindowView how screens and exports show a global curbside window.
type GlobalCurbsideWindowView struct {
	CodeText    string
	Name        string
	UpdatedAt   string
	BasketSize  string
	SummaryText string
	ScoreText   string
	BatchSize   string
	StatusLabel string
}

func ToGlobalCurbsideWindowView(item *GlobalCurbsideWindow) *GlobalCurbsideWindowView {
	return &GlobalCurbsideWindowView{
		CodeText:    item.Code,
		Name:        item.Name,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		BasketSize:  strconv.Itoa(item.BasketSize),
		SummaryText: item.Summary,
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCurbsideWindowViews(items []*GlobalCurbsideWindow) []*GlobalCurbsideWindowView {
	views := []*GlobalCurbsideWindowView{}
	for _, item := range items {
		views = append(views, ToGlobalCurbsideWindowView(item))
	}
	return views
}

func SumGlobalCurbsideWindowView(view *GlobalCurbsideWindowView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedBasketSize) + parsedScore, nil
}

// GlobalCurbsideWindowReport totals of global curbside windows by name.
type GlobalCurbsideWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalCurbsideWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalCurbsideWindowReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalCurbsideWindowReport(title string, items []*GlobalCurbsideWindow, clockValue clock.Clock) *GlobalCurbsideWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &GlobalCurbsideWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func GlobalCurbsideWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// GlobalCurbsideWindowBudgetFit counts how many amounts fit in a budget of 16768.0, in order.
func GlobalCurbsideWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16768.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeGlobalCurbsideWindow runs the default retry policy against a probe that succeeds late.
func ProbeGlobalCurbsideWindow() int {
	policy := retry.DefaultPolicy("global-curbside-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

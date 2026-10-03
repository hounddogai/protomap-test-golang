package policy

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreRollupStatus where a ship from store rollup is in its life cycle.
type ShipFromStoreRollupStatus string

const (
	ShipFromStoreRollupStatusDraft     ShipFromStoreRollupStatus = "draft"
	ShipFromStoreRollupStatusPending   ShipFromStoreRollupStatus = "pending"
	ShipFromStoreRollupStatusActive    ShipFromStoreRollupStatus = "active"
	ShipFromStoreRollupStatusSuspended ShipFromStoreRollupStatus = "suspended"
	ShipFromStoreRollupStatusClosed    ShipFromStoreRollupStatus = "closed"
)

// ShipFromStoreRollup is the record of a ship from store rollup and its current status.
type ShipFromStoreRollup struct {
	Code       string
	Title      string
	MarginRate float64
	Visible    bool
	StoreID    string
	Status     ShipFromStoreRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreRollup) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreRollupStatusClosed:
		return true
	}
	return false
}

func (s *ShipFromStoreRollup) CanMoveTo(next ShipFromStoreRollupStatus) bool {
	switch s.Status {
	case ShipFromStoreRollupStatusDraft:
		return next == ShipFromStoreRollupStatusActive
	case ShipFromStoreRollupStatusPending:
		switch next {
		case ShipFromStoreRollupStatusActive, ShipFromStoreRollupStatusClosed:
			return true
		}
		return false
	case ShipFromStoreRollupStatusActive:
		return next == ShipFromStoreRollupStatusSuspended || next == ShipFromStoreRollupStatusClosed
	case ShipFromStoreRollupStatusSuspended:
		switch next {
		case ShipFromStoreRollupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShipFromStoreRollup) MoveTo(next ShipFromStoreRollupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store rollup %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreRollup) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ShipFromStoreRollup) MeasuredValue() float64 {
	return s.MarginRate
}

func (s *ShipFromStoreRollup) Copy() *ShipFromStoreRollup {
	return &ShipFromStoreRollup{
		Code:       s.Code,
		Title:      s.Title,
		MarginRate: s.MarginRate,
		Visible:    s.Visible,
		StoreID:    s.StoreID,
		Status:     s.Status,
	}
}

func (s *ShipFromStoreRollup) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShipFromStoreRollup starts a ship from store rollup in status draft.
func NewShipFromStoreRollup(code string, title string) *ShipFromStoreRollup {
	return &ShipFromStoreRollup{
		Code:       code,
		Title:      title,
		MarginRate: 0.0,
		Visible:    false,
		StoreID:    "",
		Status:     ShipFromStoreRollupStatusDraft,
	}
}

// ShipFromStoreRollupRule is a rule a ship from store rollup must pass. Check returns its problems, or none.
type ShipFromStoreRollupRule interface {
	Check(item *ShipFromStoreRollup) []string
}

type ShipFromStoreRollupTitleLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreRollupRule = (*ShipFromStoreRollupTitleLengthRule)(nil)

func (s *ShipFromStoreRollupTitleLengthRule) Check(item *ShipFromStoreRollup) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreRollupCodePrefixRule struct {
	Prefix string
}

var _ ShipFromStoreRollupRule = (*ShipFromStoreRollupCodePrefixRule)(nil)

func (s *ShipFromStoreRollupCodePrefixRule) Check(item *ShipFromStoreRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShipFromStoreRollupMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreRollupRule = (*ShipFromStoreRollupMarginRateRangeRule)(nil)

func (s *ShipFromStoreRollupMarginRateRangeRule) Check(item *ShipFromStoreRollup) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShipFromStoreRollupRequiredTitleRule struct {
	Message string
}

var _ ShipFromStoreRollupRule = (*ShipFromStoreRollupRequiredTitleRule)(nil)

func (s *ShipFromStoreRollupRequiredTitleRule) Check(item *ShipFromStoreRollup) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreRollupRequiredStoreIDRule struct {
	Message string
}

var _ ShipFromStoreRollupRule = (*ShipFromStoreRollupRequiredStoreIDRule)(nil)

func (s *ShipFromStoreRollupRequiredStoreIDRule) Check(item *ShipFromStoreRollup) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShipFromStoreRollupValidator runs every rule of a ship from store rollup.
type ShipFromStoreRollupValidator struct {
	Rules []ShipFromStoreRollupRule
}

func (s *ShipFromStoreRollupValidator) Validate(item *ShipFromStoreRollup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (s *ShipFromStoreRollupValidator) RequireValid(item *ShipFromStoreRollup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreRollupValidator) ValidateAll(items []*ShipFromStoreRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreRollupValidator() *ShipFromStoreRollupValidator {
	return &ShipFromStoreRollupValidator{
		Rules: []ShipFromStoreRollupRule{
			&ShipFromStoreRollupTitleLengthRule{MaxLength: 86400},
			&ShipFromStoreRollupCodePrefixRule{Prefix: "X"},
			&ShipFromStoreRollupMarginRateRangeRule{Min: 9.2, Max: 2822.1},
			&ShipFromStoreRollupRequiredTitleRule{Message: "ship from store rollup needs a value"},
			&ShipFromStoreRollupRequiredStoreIDRule{Message: "ship from store rollup needs a value"},
		},
	}
}

// ShipFromStoreRollupView how screens and exports show a ship from store rollup.
type ShipFromStoreRollupView struct {
	Code           string
	Title          string
	MarginRateText string
	VisibleText    string
	StoreIDText    string
	StatusLabel    string
}

func ToShipFromStoreRollupView(item *ShipFromStoreRollup) *ShipFromStoreRollupView {
	return &ShipFromStoreRollupView{
		Code:           item.Code,
		Title:          item.Title,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		VisibleText:    fmt.Sprintf("%v", item.Visible),
		StoreIDText:    text.Truncate(item.StoreID, 40),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreRollupViews(items []*ShipFromStoreRollup) []*ShipFromStoreRollupView {
	views := []*ShipFromStoreRollupView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreRollupView(item))
	}
	return views
}

func SumShipFromStoreRollupView(view *ShipFromStoreRollupView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedMarginRate, nil
}

// ShipFromStoreRollupReport totals of ship from store rollups by title.
type ShipFromStoreRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreRollupReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShipFromStoreRollupReport(title string, items []*ShipFromStoreRollup, clockValue clock.Clock) *ShipFromStoreRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ShipFromStoreRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ShipFromStoreRollupBudgetFit counts how many amounts fit in a budget of 19429.0, in order.
func ShipFromStoreRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19429.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ShipFromStoreRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ShipFromStoreRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

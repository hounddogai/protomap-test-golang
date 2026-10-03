// Package draft holds the ship from store draft records of omnichannel's ship from store work, and the rules,
// stores, and calculations around them.
package draft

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

// ShipFromStoreDraftStatus where a ship from store draft is in its life cycle.
type ShipFromStoreDraftStatus string

const (
	ShipFromStoreDraftStatusDraft     ShipFromStoreDraftStatus = "draft"
	ShipFromStoreDraftStatusPending   ShipFromStoreDraftStatus = "pending"
	ShipFromStoreDraftStatusActive    ShipFromStoreDraftStatus = "active"
	ShipFromStoreDraftStatusSuspended ShipFromStoreDraftStatus = "suspended"
	ShipFromStoreDraftStatusClosed    ShipFromStoreDraftStatus = "closed"
)

// ShipFromStoreDraft is a ship from store draft as the ship from store team keeps it.
type ShipFromStoreDraft struct {
	Code     string
	Name     string
	Quantity int
	Title    string
	Ceiling  float64
	Minimum  float64
	Region   string
	Limit    int
	Status   ShipFromStoreDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreDraft) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreDraftStatusClosed:
		return true
	}
	return false
}

func (s *ShipFromStoreDraft) CanMoveTo(next ShipFromStoreDraftStatus) bool {
	switch s.Status {
	case ShipFromStoreDraftStatusDraft:
		switch next {
		case ShipFromStoreDraftStatusSuspended:
			return true
		}
		return false
	case ShipFromStoreDraftStatusPending:
		return next == ShipFromStoreDraftStatusActive
	case ShipFromStoreDraftStatusActive:
		switch next {
		case ShipFromStoreDraftStatusClosed:
			return true
		}
		return false
	case ShipFromStoreDraftStatusSuspended:
		return next == ShipFromStoreDraftStatusClosed
	}
	return false
}

func (s *ShipFromStoreDraft) MoveTo(next ShipFromStoreDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreDraft) Label() string {
	return fmt.Sprintf("%v %v", "ship from store draft", s.Code)
}

func (s *ShipFromStoreDraft) WeightedValue() float64 {
	return math.Round(float64(s.Limit)*float64(s.Quantity)*100) / 100
}

func (s *ShipFromStoreDraft) Copy() *ShipFromStoreDraft {
	return &ShipFromStoreDraft{
		Code:     s.Code,
		Name:     s.Name,
		Quantity: s.Quantity,
		Title:    s.Title,
		Ceiling:  s.Ceiling,
		Minimum:  s.Minimum,
		Region:   s.Region,
		Limit:    s.Limit,
		Status:   s.Status,
	}
}

func (s *ShipFromStoreDraft) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewShipFromStoreDraft starts a ship from store draft in status draft.
func NewShipFromStoreDraft(code string, name string) *ShipFromStoreDraft {
	return &ShipFromStoreDraft{
		Code:     code,
		Name:     name,
		Quantity: 0,
		Title:    "",
		Ceiling:  0.0,
		Minimum:  0.0,
		Region:   "",
		Limit:    0,
		Status:   ShipFromStoreDraftStatusDraft,
	}
}

// ShipFromStoreDraftRule is a rule a ship from store draft must pass. Check returns its problems, or none.
type ShipFromStoreDraftRule interface {
	Check(item *ShipFromStoreDraft) []string
}

type ShipFromStoreDraftQuantityRangeRule struct {
	Min int
	Max int
}

var _ ShipFromStoreDraftRule = (*ShipFromStoreDraftQuantityRangeRule)(nil)

func (s *ShipFromStoreDraftQuantityRangeRule) Check(item *ShipFromStoreDraft) []string {
	value := item.Quantity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, s.Max))
	}
	return problems
}

type ShipFromStoreDraftCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreDraftRule = (*ShipFromStoreDraftCeilingRangeRule)(nil)

func (s *ShipFromStoreDraftCeilingRangeRule) Check(item *ShipFromStoreDraft) []string {
	value := item.Ceiling
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShipFromStoreDraftRequiredRegionRule struct {
	Message string
}

var _ ShipFromStoreDraftRule = (*ShipFromStoreDraftRequiredRegionRule)(nil)

func (s *ShipFromStoreDraftRequiredRegionRule) Check(item *ShipFromStoreDraft) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreDraftRequiredTitleRule struct {
	Message string
}

var _ ShipFromStoreDraftRule = (*ShipFromStoreDraftRequiredTitleRule)(nil)

func (s *ShipFromStoreDraftRequiredTitleRule) Check(item *ShipFromStoreDraft) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreDraftRegionLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreDraftRule = (*ShipFromStoreDraftRegionLengthRule)(nil)

func (s *ShipFromStoreDraftRegionLengthRule) Check(item *ShipFromStoreDraft) []string {
	size := len(item.Region)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreDraftCodePrefixRule struct {
	Prefix string
}

var _ ShipFromStoreDraftRule = (*ShipFromStoreDraftCodePrefixRule)(nil)

func (s *ShipFromStoreDraftCodePrefixRule) Check(item *ShipFromStoreDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ShipFromStoreDraftValidator runs every rule of a ship from store draft.
type ShipFromStoreDraftValidator struct {
	Rules []ShipFromStoreDraftRule
}

func (s *ShipFromStoreDraftValidator) Validate(item *ShipFromStoreDraft) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreDraftValidator) RequireValid(item *ShipFromStoreDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreDraftValidator) ValidateAll(items []*ShipFromStoreDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreDraftValidator() *ShipFromStoreDraftValidator {
	return &ShipFromStoreDraftValidator{
		Rules: []ShipFromStoreDraftRule{
			&ShipFromStoreDraftQuantityRangeRule{Min: 32, Max: 86400},
			&ShipFromStoreDraftCeilingRangeRule{Min: 0.4, Max: 4476.9},
			&ShipFromStoreDraftRequiredRegionRule{Message: "ship from store draft needs a value"},
			&ShipFromStoreDraftRequiredTitleRule{Message: "ship from store draft needs an entry"},
			&ShipFromStoreDraftRegionLengthRule{MaxLength: 255},
			&ShipFromStoreDraftCodePrefixRule{Prefix: "X"},
		},
	}
}

// ShipFromStoreDraftView how screens and exports show a ship from store draft.
type ShipFromStoreDraftView struct {
	Code        string
	Name        string
	Quantity    string
	Title       string
	CeilingText string
	Minimum     string
	RegionText  string
	Limit       string
	StatusLabel string
}

func ToShipFromStoreDraftView(item *ShipFromStoreDraft) *ShipFromStoreDraftView {
	return &ShipFromStoreDraftView{
		Code:        text.Truncate(item.Code, 40),
		Name:        item.Name,
		Quantity:    strconv.Itoa(item.Quantity),
		Title:       item.Title,
		CeilingText: strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		RegionText:  text.Truncate(item.Region, 80),
		Limit:       strconv.Itoa(item.Limit),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreDraftViews(items []*ShipFromStoreDraft) []*ShipFromStoreDraftView {
	views := []*ShipFromStoreDraftView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreDraftView(item))
	}
	return views
}

func SumShipFromStoreDraftView(view *ShipFromStoreDraftView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedQuantity) + parsedCeiling + parsedMinimum, nil
}

// ShipFromStoreDraftReport totals of ship from store drafts by region.
type ShipFromStoreDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreDraftReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"region", "count", "total", "share"})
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

func BuildShipFromStoreDraftReport(title string, items []*ShipFromStoreDraft, clockValue clock.Clock) *ShipFromStoreDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &ShipFromStoreDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ShipFromStoreDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ShipFromStoreDraftBudgetFit counts how many amounts fit in a budget of 41746.0, in order.
func ShipFromStoreDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41746.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeShipFromStoreDraftCode puts a ship from store draft code in its canonical SFSD- form.
func NormalizeShipFromStoreDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFSD-") {
		return clean
	}
	return fmt.Sprintf("SFSD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ShipFromStoreDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockGroupStatus where a safety stock group is in its life cycle.
type SafetyStockGroupStatus string

const (
	SafetyStockGroupStatusDraft     SafetyStockGroupStatus = "draft"
	SafetyStockGroupStatusPending   SafetyStockGroupStatus = "pending"
	SafetyStockGroupStatusActive    SafetyStockGroupStatus = "active"
	SafetyStockGroupStatusSuspended SafetyStockGroupStatus = "suspended"
	SafetyStockGroupStatusClosed    SafetyStockGroupStatus = "closed"
)

// SafetyStockGroup is a safety stock group. Its code is unique within a tenant.
type SafetyStockGroup struct {
	Code         string
	Name         string
	TaxCode      string
	VendorID     string
	Score        float64
	MarginRate   float64
	ReorderPoint int
	Country      string
	ListPrice    float64
	Status       SafetyStockGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockGroup) IsTerminal() bool {
	switch s.Status {
	case SafetyStockGroupStatusClosed:
		return true
	}
	return false
}

func (s *SafetyStockGroup) CanMoveTo(next SafetyStockGroupStatus) bool {
	switch s.Status {
	case SafetyStockGroupStatusDraft:
		return next == SafetyStockGroupStatusActive
	case SafetyStockGroupStatusPending:
		return next == SafetyStockGroupStatusActive
	case SafetyStockGroupStatusActive:
		switch next {
		case SafetyStockGroupStatusClosed:
			return true
		}
		return false
	case SafetyStockGroupStatusSuspended:
		return next == SafetyStockGroupStatusClosed
	}
	return false
}

func (s *SafetyStockGroup) MoveTo(next SafetyStockGroupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock group %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockGroup) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *SafetyStockGroup) NetTotal() float64 {
	return math.Round((float64(s.ReorderPoint)+s.Score)*100) / 100
}

func (s *SafetyStockGroup) Copy() *SafetyStockGroup {
	return &SafetyStockGroup{
		Code:         s.Code,
		Name:         s.Name,
		TaxCode:      s.TaxCode,
		VendorID:     s.VendorID,
		Score:        s.Score,
		MarginRate:   s.MarginRate,
		ReorderPoint: s.ReorderPoint,
		Country:      s.Country,
		ListPrice:    s.ListPrice,
		Status:       s.Status,
	}
}

func (s *SafetyStockGroup) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSafetyStockGroup starts a safety stock group in status draft.
func NewSafetyStockGroup(code string, name string) *SafetyStockGroup {
	return &SafetyStockGroup{
		Code:         code,
		Name:         name,
		TaxCode:      "",
		VendorID:     "",
		Score:        0.0,
		MarginRate:   0.0,
		ReorderPoint: 0,
		Country:      "",
		ListPrice:    0.0,
		Status:       SafetyStockGroupStatusDraft,
	}
}

// SafetyStockGroupRule is a rule a safety stock group must pass. Check returns its problems, or none.
type SafetyStockGroupRule interface {
	Check(item *SafetyStockGroup) []string
}

type SafetyStockGroupRequiredNameRule struct {
	Message string
}

var _ SafetyStockGroupRule = (*SafetyStockGroupRequiredNameRule)(nil)

func (s *SafetyStockGroupRequiredNameRule) Check(item *SafetyStockGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockGroupAllowedCodeRule struct {
	Allowed []string
}

var _ SafetyStockGroupRule = (*SafetyStockGroupAllowedCodeRule)(nil)

func (s *SafetyStockGroupAllowedCodeRule) Check(item *SafetyStockGroup) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type SafetyStockGroupRequiredTaxCodeRule struct {
	Message string
}

var _ SafetyStockGroupRule = (*SafetyStockGroupRequiredTaxCodeRule)(nil)

func (s *SafetyStockGroupRequiredTaxCodeRule) Check(item *SafetyStockGroup) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockGroupValidator runs every rule of a safety stock group.
type SafetyStockGroupValidator struct {
	Rules []SafetyStockGroupRule
}

func (s *SafetyStockGroupValidator) Validate(item *SafetyStockGroup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockGroupValidator) RequireValid(item *SafetyStockGroup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockGroupValidator) ValidateAll(items []*SafetyStockGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockGroupValidator() *SafetyStockGroupValidator {
	return &SafetyStockGroupValidator{
		Rules: []SafetyStockGroupRule{
			&SafetyStockGroupRequiredNameRule{Message: "safety stock group needs a value"},
			&SafetyStockGroupAllowedCodeRule{Allowed: []string{}},
			&SafetyStockGroupRequiredTaxCodeRule{Message: "safety stock group needs a value"},
		},
	}
}

// SafetyStockGroupAdjuster is one step of the safety stock group calculation.
type SafetyStockGroupAdjuster interface {
	Describe() string
	Adjust(item *SafetyStockGroup, value float64) float64
}

type CapSafetyStockGroupAdjuster struct {
	Cap float64
}

var _ SafetyStockGroupAdjuster = (*CapSafetyStockGroupAdjuster)(nil)

func (c *CapSafetyStockGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockGroupAdjuster) Adjust(item *SafetyStockGroup, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedSafetyStockGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockGroupAdjuster = (*FlaggedSafetyStockGroupAdjuster)(nil)

func (f *FlaggedSafetyStockGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockGroupAdjuster) Adjust(item *SafetyStockGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SafetyStockGroupScoreOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockGroupAdjuster = (*SafetyStockGroupScoreOffsetAdjuster)(nil)

func (s *SafetyStockGroupScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *SafetyStockGroupScoreOffsetAdjuster) Adjust(item *SafetyStockGroup, value float64) float64 {
	return value + item.Score*s.Weight
}

// SafetyStockGroupEngine runs the safety stock group steps in order and keeps a trace of each.
type SafetyStockGroupEngine struct {
	Steps   []SafetyStockGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockGroupEngine) Run(item *SafetyStockGroup) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SafetyStockGroupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockGroupEngine) EvaluateAll(items []*SafetyStockGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSafetyStockGroupEngine(flagsValue *flags.Registry) *SafetyStockGroupEngine {
	return &SafetyStockGroupEngine{
		Steps: []SafetyStockGroupAdjuster{
			&CapSafetyStockGroupAdjuster{Cap: 9914.0},
			&FlaggedSafetyStockGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-group-tiered",
				Percent: -3.0,
			},
			&SafetyStockGroupScoreOffsetAdjuster{Weight: 0.27},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 33093.5,
	}
}

// SafetyStockGroupView how screens and exports show a safety stock group.
type SafetyStockGroupView struct {
	Code         string
	Name         string
	TaxCodeText  string
	VendorID     string
	Score        string
	MarginRate   string
	ReorderPoint string
	CountryText  string
	ListPrice    string
	StatusLabel  string
}

func ToSafetyStockGroupView(item *SafetyStockGroup) *SafetyStockGroupView {
	return &SafetyStockGroupView{
		Code:         item.Code,
		Name:         item.Name,
		TaxCodeText:  item.TaxCode,
		VendorID:     text.Truncate(item.VendorID, 40),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		CountryText:  item.Country,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockGroupViews(items []*SafetyStockGroup) []*SafetyStockGroupView {
	views := []*SafetyStockGroupView{}
	for _, item := range items {
		views = append(views, ToSafetyStockGroupView(item))
	}
	return views
}

func SumSafetyStockGroupView(view *SafetyStockGroupView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedScore + parsedMarginRate + float64(parsedReorderPoint), nil
}

func SafetyStockGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifySafetyStockGroup names the band a safety stock group score falls in.
func ClassifySafetyStockGroup(score float64) string {
	if score < 14.9 {
		return "minimal"
	}
	if score < 44.3 {
		return "medium"
	}
	if score < 49.5 {
		return "elevated"
	}
	return "low"
}

// NormalizeSafetyStockGroupCode puts a safety stock group code in its canonical SSG- form.
func NormalizeSafetyStockGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSG-") {
		return clean
	}
	return fmt.Sprintf("SSG-%v", strings.ReplaceAll(clean, " ", "-"))
}

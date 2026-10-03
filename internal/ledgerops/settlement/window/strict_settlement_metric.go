package window

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictSettlementMetricStatus where a strict settlement metric is in its life cycle.
type StrictSettlementMetricStatus string

const (
	StrictSettlementMetricStatusRequested StrictSettlementMetricStatus = "requested"
	StrictSettlementMetricStatusGranted   StrictSettlementMetricStatus = "granted"
	StrictSettlementMetricStatusRevoked   StrictSettlementMetricStatus = "revoked"
	StrictSettlementMetricStatusExpired   StrictSettlementMetricStatus = "expired"
)

// StrictSettlementMetric is a strict settlement metric. Its code is unique within a tenant.
type StrictSettlementMetric struct {
	Code         string
	Title        string
	Pinned       bool
	TaxCode      string
	LeadTimeDays int
	UpdatedAt    int
	ExternalRef  string
	Quantity     int
	FloorValue   float64
	Limit        int
	Status       StrictSettlementMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictSettlementMetric) IsTerminal() bool {
	switch s.Status {
	case StrictSettlementMetricStatusExpired:
		return true
	}
	return false
}

func (s *StrictSettlementMetric) CanMoveTo(next StrictSettlementMetricStatus) bool {
	switch s.Status {
	case StrictSettlementMetricStatusRequested:
		return next == StrictSettlementMetricStatusRevoked || next == StrictSettlementMetricStatusExpired
	case StrictSettlementMetricStatusGranted:
		switch next {
		case StrictSettlementMetricStatusRevoked:
			return true
		}
		return false
	case StrictSettlementMetricStatusRevoked:
		switch next {
		case StrictSettlementMetricStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *StrictSettlementMetric) MoveTo(next StrictSettlementMetricStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict settlement metric %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *StrictSettlementMetric) Label() string {
	return fmt.Sprintf("%v %v", "strict settlement metric", s.Code)
}

func (s *StrictSettlementMetric) NetVolume() float64 {
	return math.Round((float64(s.Limit)+s.FloorValue)*100) / 100
}

func (s *StrictSettlementMetric) Copy() *StrictSettlementMetric {
	return &StrictSettlementMetric{
		Code:         s.Code,
		Title:        s.Title,
		Pinned:       s.Pinned,
		TaxCode:      s.TaxCode,
		LeadTimeDays: s.LeadTimeDays,
		UpdatedAt:    s.UpdatedAt,
		ExternalRef:  s.ExternalRef,
		Quantity:     s.Quantity,
		FloorValue:   s.FloorValue,
		Limit:        s.Limit,
		Status:       s.Status,
	}
}

func (s *StrictSettlementMetric) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictSettlementMetric starts a strict settlement metric in status requested.
func NewStrictSettlementMetric(code string, title string) *StrictSettlementMetric {
	return &StrictSettlementMetric{
		Code:         code,
		Title:        title,
		Pinned:       false,
		TaxCode:      "",
		LeadTimeDays: 0,
		UpdatedAt:    0,
		ExternalRef:  "",
		Quantity:     0,
		FloorValue:   0.0,
		Limit:        0,
		Status:       StrictSettlementMetricStatusRequested,
	}
}

// StrictSettlementMetricRule is a rule a strict settlement metric must pass. Check returns its problems, or
// none.
type StrictSettlementMetricRule interface {
	Check(item *StrictSettlementMetric) []string
}

type StrictSettlementMetricRequiredCodeRule struct {
	Message string
}

var _ StrictSettlementMetricRule = (*StrictSettlementMetricRequiredCodeRule)(nil)

func (s *StrictSettlementMetricRequiredCodeRule) Check(item *StrictSettlementMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictSettlementMetricCodePrefixRule struct {
	Prefix string
}

var _ StrictSettlementMetricRule = (*StrictSettlementMetricCodePrefixRule)(nil)

func (s *StrictSettlementMetricCodePrefixRule) Check(item *StrictSettlementMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictSettlementMetricExternalRefLengthRule struct {
	MaxLength int
}

var _ StrictSettlementMetricRule = (*StrictSettlementMetricExternalRefLengthRule)(nil)

func (s *StrictSettlementMetricExternalRefLengthRule) Check(item *StrictSettlementMetric) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictSettlementMetricValidator runs every rule of a strict settlement metric.
type StrictSettlementMetricValidator struct {
	Rules []StrictSettlementMetricRule
}

func (s *StrictSettlementMetricValidator) Validate(item *StrictSettlementMetric) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictSettlementMetricValidator) RequireValid(item *StrictSettlementMetric) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictSettlementMetricValidator) ValidateAll(items []*StrictSettlementMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictSettlementMetricValidator() *StrictSettlementMetricValidator {
	return &StrictSettlementMetricValidator{
		Rules: []StrictSettlementMetricRule{
			&StrictSettlementMetricRequiredCodeRule{Message: "strict settlement metric needs an entry"},
			&StrictSettlementMetricCodePrefixRule{Prefix: "OPS"},
			&StrictSettlementMetricExternalRefLengthRule{MaxLength: 255},
		},
	}
}

// StrictSettlementMetricView how screens and exports show a strict settlement metric.
type StrictSettlementMetricView struct {
	CodeText         string
	Title            string
	Pinned           string
	TaxCode          string
	LeadTimeDaysText string
	UpdatedAt        string
	ExternalRef      string
	Quantity         string
	FloorValue       string
	LimitText        string
	StatusLabel      string
}

func ToStrictSettlementMetricView(item *StrictSettlementMetric) *StrictSettlementMetricView {
	return &StrictSettlementMetricView{
		CodeText:         item.Code,
		Title:            item.Title,
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		TaxCode:          item.TaxCode,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		ExternalRef:      item.ExternalRef,
		Quantity:         strconv.Itoa(item.Quantity),
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		LimitText:        strconv.Itoa(item.Limit),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToStrictSettlementMetricViews(items []*StrictSettlementMetric) []*StrictSettlementMetricView {
	views := []*StrictSettlementMetricView{}
	for _, item := range items {
		views = append(views, ToStrictSettlementMetricView(item))
	}
	return views
}

func SumStrictSettlementMetricView(view *StrictSettlementMetricView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedUpdatedAt) + float64(parsedQuantity), nil
}

// NormalizeStrictSettlementMetricCode puts a strict settlement metric code in its canonical SSM- form.
func NormalizeStrictSettlementMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSM-") {
		return clean
	}
	return fmt.Sprintf("SSM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StrictSettlementMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeStrictSettlementMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

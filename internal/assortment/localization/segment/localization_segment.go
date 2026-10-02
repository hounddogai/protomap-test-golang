// Package segment holds the localization segment records of assortment's localization work, and the rules,
// stores, and calculations around them.
package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationSegmentStatus where a localization segment is in its life cycle.
type LocalizationSegmentStatus string

const (
	LocalizationSegmentStatusDraft     LocalizationSegmentStatus = "draft"
	LocalizationSegmentStatusPending   LocalizationSegmentStatus = "pending"
	LocalizationSegmentStatusActive    LocalizationSegmentStatus = "active"
	LocalizationSegmentStatusSuspended LocalizationSegmentStatus = "suspended"
	LocalizationSegmentStatusClosed    LocalizationSegmentStatus = "closed"
)

// LocalizationSegment is one localization segment, with what the planners need to act on it.
type LocalizationSegment struct {
	Code         string
	Name         string
	Ceiling      float64
	DiscountRate float64
	EndsAt       int
	StartsAt     int
	Label        string
	Brand        string
	Checksum     string
	Budget       float64
	ListPrice    float64
	Status       LocalizationSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationSegment) IsTerminal() bool {
	switch l.Status {
	case LocalizationSegmentStatusClosed:
		return true
	}
	return false
}

func (l *LocalizationSegment) CanMoveTo(next LocalizationSegmentStatus) bool {
	switch l.Status {
	case LocalizationSegmentStatusDraft:
		return next == LocalizationSegmentStatusActive || next == LocalizationSegmentStatusClosed
	case LocalizationSegmentStatusPending:
		return next == LocalizationSegmentStatusActive || next == LocalizationSegmentStatusClosed
	case LocalizationSegmentStatusActive:
		return next == LocalizationSegmentStatusClosed
	case LocalizationSegmentStatusSuspended:
		switch next {
		case LocalizationSegmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationSegment) MoveTo(next LocalizationSegmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization segment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *LocalizationSegment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LocalizationSegment) WeightedValue() float64 {
	return math.Round((float64(l.EndsAt)+l.DiscountRate)*100) / 100
}

func (l *LocalizationSegment) Copy() *LocalizationSegment {
	return &LocalizationSegment{
		Code:         l.Code,
		Name:         l.Name,
		Ceiling:      l.Ceiling,
		DiscountRate: l.DiscountRate,
		EndsAt:       l.EndsAt,
		StartsAt:     l.StartsAt,
		Label:        l.Label,
		Brand:        l.Brand,
		Checksum:     l.Checksum,
		Budget:       l.Budget,
		ListPrice:    l.ListPrice,
		Status:       l.Status,
	}
}

func (l *LocalizationSegment) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLocalizationSegment starts a localization segment in status draft.
func NewLocalizationSegment(code string, name string) *LocalizationSegment {
	return &LocalizationSegment{
		Code:         code,
		Name:         name,
		Ceiling:      0.0,
		DiscountRate: 0.0,
		EndsAt:       0,
		StartsAt:     0,
		Label:        "",
		Brand:        "",
		Checksum:     "",
		Budget:       0.0,
		ListPrice:    0.0,
		Status:       LocalizationSegmentStatusDraft,
	}
}

// LocalizationSegmentRule is a rule a localization segment must pass. Check returns its problems, or none.
type LocalizationSegmentRule interface {
	Check(item *LocalizationSegment) []string
}

type LocalizationSegmentNameLengthRule struct {
	MaxLength int
}

var _ LocalizationSegmentRule = (*LocalizationSegmentNameLengthRule)(nil)

func (l *LocalizationSegmentNameLengthRule) Check(item *LocalizationSegment) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationSegmentAllowedCodeRule struct {
	Allowed []string
}

var _ LocalizationSegmentRule = (*LocalizationSegmentAllowedCodeRule)(nil)

func (l *LocalizationSegmentAllowedCodeRule) Check(item *LocalizationSegment) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type LocalizationSegmentRequiredLabelRule struct {
	Message string
}

var _ LocalizationSegmentRule = (*LocalizationSegmentRequiredLabelRule)(nil)

func (l *LocalizationSegmentRequiredLabelRule) Check(item *LocalizationSegment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LocalizationSegmentValidator runs every rule of a localization segment.
type LocalizationSegmentValidator struct {
	Rules []LocalizationSegmentRule
}

func (l *LocalizationSegmentValidator) Validate(item *LocalizationSegment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationSegmentValidator) RequireValid(item *LocalizationSegment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationSegmentValidator) ValidateAll(items []*LocalizationSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationSegmentValidator() *LocalizationSegmentValidator {
	return &LocalizationSegmentValidator{
		Rules: []LocalizationSegmentRule{
			&LocalizationSegmentNameLengthRule{MaxLength: 120},
			&LocalizationSegmentAllowedCodeRule{Allowed: []string{"lenient", "fallback", "tiered"}},
			&LocalizationSegmentRequiredLabelRule{Message: "localization segment needs a value"},
		},
	}
}

// LocalizationSegmentView how screens and exports show a localization segment.
type LocalizationSegmentView struct {
	Code             string
	NameText         string
	Ceiling          string
	DiscountRateText string
	EndsAt           string
	StartsAt         string
	Label            string
	Brand            string
	Checksum         string
	Budget           string
	ListPrice        string
	StatusLabel      string
}

func ToLocalizationSegmentView(item *LocalizationSegment) *LocalizationSegmentView {
	return &LocalizationSegmentView{
		Code:             item.Code,
		NameText:         text.Truncate(item.Name, 120),
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		EndsAt:           strconv.Itoa(item.EndsAt),
		StartsAt:         strconv.Itoa(item.StartsAt),
		Label:            item.Label,
		Brand:            item.Brand,
		Checksum:         item.Checksum,
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationSegmentViews(items []*LocalizationSegment) []*LocalizationSegmentView {
	views := []*LocalizationSegmentView{}
	for _, item := range items {
		views = append(views, ToLocalizationSegmentView(item))
	}
	return views
}

func SumLocalizationSegmentView(view *LocalizationSegmentView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedCeiling + parsedDiscountRate + float64(parsedEndsAt), nil
}

// LocalizationSegmentReport totals of localization segments by name.
type LocalizationSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationSegmentReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLocalizationSegmentReport(title string, items []*LocalizationSegment, clockValue clock.Clock) *LocalizationSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &LocalizationSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeLocalizationSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLocalizationSegmentCode puts a localization segment code in its canonical LS- form.
func NormalizeLocalizationSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LS-") {
		return clean
	}
	return fmt.Sprintf("LS-%v", strings.ReplaceAll(clean, " ", "-"))
}

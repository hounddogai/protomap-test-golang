package ledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualPriceZoneMappingStatus where a manual price zone mapping is in its life cycle.
type ManualPriceZoneMappingStatus string

const (
	ManualPriceZoneMappingStatusDraft     ManualPriceZoneMappingStatus = "draft"
	ManualPriceZoneMappingStatusPending   ManualPriceZoneMappingStatus = "pending"
	ManualPriceZoneMappingStatusActive    ManualPriceZoneMappingStatus = "active"
	ManualPriceZoneMappingStatusSuspended ManualPriceZoneMappingStatus = "suspended"
	ManualPriceZoneMappingStatusClosed    ManualPriceZoneMappingStatus = "closed"
)

// ManualPriceZoneMapping is one manual price zone mapping, with what the planners need to act on it.
type ManualPriceZoneMapping struct {
	Code            string
	Label           string
	Region          string
	WindowDays      int
	Pinned          bool
	StartsAt        int
	DurationMinutes int
	Country         string
	DiscountRate    float64
	Checksum        string
	Status          ManualPriceZoneMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualPriceZoneMapping) IsTerminal() bool {
	switch m.Status {
	case ManualPriceZoneMappingStatusClosed:
		return true
	}
	return false
}

func (m *ManualPriceZoneMapping) CanMoveTo(next ManualPriceZoneMappingStatus) bool {
	switch m.Status {
	case ManualPriceZoneMappingStatusDraft:
		switch next {
		case ManualPriceZoneMappingStatusSuspended:
			return true
		}
		return false
	case ManualPriceZoneMappingStatusPending:
		return next == ManualPriceZoneMappingStatusClosed
	case ManualPriceZoneMappingStatusActive:
		return next == ManualPriceZoneMappingStatusSuspended || next == ManualPriceZoneMappingStatusClosed
	case ManualPriceZoneMappingStatusSuspended:
		switch next {
		case ManualPriceZoneMappingStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (m *ManualPriceZoneMapping) MoveTo(next ManualPriceZoneMappingStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual price zone mapping %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.StartsAt = int(time.Now().Unix())
	return nil
}

func (m *ManualPriceZoneMapping) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Label)
}

func (m *ManualPriceZoneMapping) AdjustedTotal() float64 {
	return math.Round((float64(m.WindowDays)+m.DiscountRate)*100) / 100
}

func (m *ManualPriceZoneMapping) Copy() *ManualPriceZoneMapping {
	return &ManualPriceZoneMapping{
		Code:            m.Code,
		Label:           m.Label,
		Region:          m.Region,
		WindowDays:      m.WindowDays,
		Pinned:          m.Pinned,
		StartsAt:        m.StartsAt,
		DurationMinutes: m.DurationMinutes,
		Country:         m.Country,
		DiscountRate:    m.DiscountRate,
		Checksum:        m.Checksum,
		Status:          m.Status,
	}
}

func (m *ManualPriceZoneMapping) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewManualPriceZoneMapping starts a manual price zone mapping in status draft.
func NewManualPriceZoneMapping(code string, label string) *ManualPriceZoneMapping {
	return &ManualPriceZoneMapping{
		Code:            code,
		Label:           label,
		Region:          "",
		WindowDays:      0,
		Pinned:          false,
		StartsAt:        0,
		DurationMinutes: 0,
		Country:         "",
		DiscountRate:    0.0,
		Checksum:        "",
		Status:          ManualPriceZoneMappingStatusDraft,
	}
}

// ManualPriceZoneMappingRule is a rule a manual price zone mapping must pass. Check returns its problems, or
// none.
type ManualPriceZoneMappingRule interface {
	Check(item *ManualPriceZoneMapping) []string
}

type ManualPriceZoneMappingAllowedLabelRule struct {
	Allowed []string
}

var _ ManualPriceZoneMappingRule = (*ManualPriceZoneMappingAllowedLabelRule)(nil)

func (m *ManualPriceZoneMappingAllowedLabelRule) Check(item *ManualPriceZoneMapping) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

type ManualPriceZoneMappingRequiredCodeRule struct {
	Message string
}

var _ ManualPriceZoneMappingRule = (*ManualPriceZoneMappingRequiredCodeRule)(nil)

func (m *ManualPriceZoneMappingRequiredCodeRule) Check(item *ManualPriceZoneMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPriceZoneMappingRequiredLabelRule struct {
	Message string
}

var _ ManualPriceZoneMappingRule = (*ManualPriceZoneMappingRequiredLabelRule)(nil)

func (m *ManualPriceZoneMappingRequiredLabelRule) Check(item *ManualPriceZoneMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPriceZoneMappingStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ManualPriceZoneMappingRule = (*ManualPriceZoneMappingStartsAtRangeRule)(nil)

func (m *ManualPriceZoneMappingStartsAtRangeRule) Check(item *ManualPriceZoneMapping) []string {
	value := item.StartsAt
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualPriceZoneMappingPinnedGuardRule struct {
	Limit int
}

var _ ManualPriceZoneMappingRule = (*ManualPriceZoneMappingPinnedGuardRule)(nil)

func (m *ManualPriceZoneMappingPinnedGuardRule) Check(item *ManualPriceZoneMapping) []string {
	if item.Pinned && item.WindowDays > m.Limit {
		return []string{fmt.Sprintf("window days %v exceeds %v while pinned", item.WindowDays, m.Limit)}
	}
	return []string{}
}

// ManualPriceZoneMappingValidator runs every rule of a manual price zone mapping.
type ManualPriceZoneMappingValidator struct {
	Rules []ManualPriceZoneMappingRule
}

func (m *ManualPriceZoneMappingValidator) Validate(item *ManualPriceZoneMapping) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualPriceZoneMappingValidator) RequireValid(item *ManualPriceZoneMapping) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualPriceZoneMappingValidator) ValidateAll(items []*ManualPriceZoneMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualPriceZoneMappingValidator() *ManualPriceZoneMappingValidator {
	return &ManualPriceZoneMappingValidator{
		Rules: []ManualPriceZoneMappingRule{
			&ManualPriceZoneMappingAllowedLabelRule{Allowed: []string{}},
			&ManualPriceZoneMappingRequiredCodeRule{Message: "manual price zone mapping needs a value"},
			&ManualPriceZoneMappingRequiredLabelRule{Message: "manual price zone mapping needs an entry"},
			&ManualPriceZoneMappingStartsAtRangeRule{Min: 80, Max: 255},
			&ManualPriceZoneMappingPinnedGuardRule{Limit: 32},
		},
	}
}

// ManualPriceZoneMappingFactor is one step of the manual price zone mapping calculation.
type ManualPriceZoneMappingFactor interface {
	Describe() string
	Adjust(item *ManualPriceZoneMapping, value float64) float64
}

type RegionManualPriceZoneMappingAdjuster struct {
	Factors map[string]float64
}

var _ ManualPriceZoneMappingFactor = (*RegionManualPriceZoneMappingAdjuster)(nil)

func (r *RegionManualPriceZoneMappingAdjuster) Describe() string {
	return "by region"
}

func (r *RegionManualPriceZoneMappingAdjuster) Adjust(item *ManualPriceZoneMapping, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedManualPriceZoneMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualPriceZoneMappingFactor = (*FlaggedManualPriceZoneMappingAdjuster)(nil)

func (f *FlaggedManualPriceZoneMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualPriceZoneMappingAdjuster) Adjust(item *ManualPriceZoneMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ManualPriceZoneMappingDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ ManualPriceZoneMappingFactor = (*ManualPriceZoneMappingDiscountRateOffsetAdjuster)(nil)

func (m *ManualPriceZoneMappingDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", m.Weight)
}

func (m *ManualPriceZoneMappingDiscountRateOffsetAdjuster) Adjust(item *ManualPriceZoneMapping, value float64) float64 {
	return value + item.DiscountRate*m.Weight
}

type TieredManualPriceZoneMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualPriceZoneMappingFactor = (*TieredManualPriceZoneMappingAdjuster)(nil)

func (tmpzma *TieredManualPriceZoneMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmpzma.Bounds))
}

func (tmpzma *TieredManualPriceZoneMappingAdjuster) Adjust(item *ManualPriceZoneMapping, value float64) float64 {
	for index := range len(tmpzma.Bounds) {
		if value <= tmpzma.Bounds[index] && index < len(tmpzma.Rates) {
			return value * tmpzma.Rates[index]
		}
	}
	return value
}

type RoundingManualPriceZoneMappingAdjuster struct {
	Step float64
}

var _ ManualPriceZoneMappingFactor = (*RoundingManualPriceZoneMappingAdjuster)(nil)

func (r *RoundingManualPriceZoneMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualPriceZoneMappingAdjuster) Adjust(item *ManualPriceZoneMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentManualPriceZoneMappingAdjuster struct {
	Percent float64
}

var _ ManualPriceZoneMappingFactor = (*PercentManualPriceZoneMappingAdjuster)(nil)

func (p *PercentManualPriceZoneMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualPriceZoneMappingAdjuster) Adjust(item *ManualPriceZoneMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ManualPriceZoneMappingEngine runs the manual price zone mapping steps in order and keeps a trace of each.
type ManualPriceZoneMappingEngine struct {
	Steps   []ManualPriceZoneMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualPriceZoneMappingEngine) Run(item *ManualPriceZoneMapping) float64 {
	current := item.AdjustedTotal()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualPriceZoneMappingEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualPriceZoneMappingEngine) EvaluateAll(items []*ManualPriceZoneMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualPriceZoneMappingEngine(flagsValue *flags.Registry) *ManualPriceZoneMappingEngine {
	return &ManualPriceZoneMappingEngine{
		Steps: []ManualPriceZoneMappingFactor{
			&RegionManualPriceZoneMappingAdjuster{
				Factors: map[string]float64{"south": 0.97, "east": 1.07, "central": 0.93},
			},
			&FlaggedManualPriceZoneMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-price-zone-mapping-legacy",
				Percent: -5.3,
			},
			&ManualPriceZoneMappingDiscountRateOffsetAdjuster{Weight: 0.83},
			&TieredManualPriceZoneMappingAdjuster{
				Bounds: []float64{989.0, 1728.0, 8085.0},
				Rates:  []float64{1.08, 1.05, 1.17},
			},
			&RoundingManualPriceZoneMappingAdjuster{Step: 0.1},
			&PercentManualPriceZoneMappingAdjuster{Percent: -11.3},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 33182.7,
	}
}

// ManualPriceZoneMappingView how screens and exports show a manual price zone mapping.
type ManualPriceZoneMappingView struct {
	CodeText         string
	Label            string
	Region           string
	WindowDays       string
	Pinned           string
	StartsAtText     string
	DurationMinutes  string
	Country          string
	DiscountRateText string
	ChecksumText     string
	StatusLabel      string
}

func ToManualPriceZoneMappingView(item *ManualPriceZoneMapping) *ManualPriceZoneMappingView {
	return &ManualPriceZoneMappingView{
		CodeText:         item.Code,
		Label:            text.Truncate(item.Label, 120),
		Region:           item.Region,
		WindowDays:       strconv.Itoa(item.WindowDays),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		StartsAtText:     strconv.Itoa(item.StartsAt),
		DurationMinutes:  strconv.Itoa(item.DurationMinutes),
		Country:          text.Truncate(item.Country, 40),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ChecksumText:     text.Truncate(item.Checksum, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToManualPriceZoneMappingViews(items []*ManualPriceZoneMapping) []*ManualPriceZoneMappingView {
	views := []*ManualPriceZoneMappingView{}
	for _, item := range items {
		views = append(views, ToManualPriceZoneMappingView(item))
	}
	return views
}

func SumManualPriceZoneMappingView(view *ManualPriceZoneMappingView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedStartsAt) + float64(parsedDurationMinutes), nil
}

// ManualPriceZoneMappingBudgetFit counts how many amounts fit in a budget of 56182.0, in order.
func ManualPriceZoneMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 56182.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ManualPriceZoneMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeManualPriceZoneMappingCode puts a manual price zone mapping code in its canonical MPZM- form.
func NormalizeManualPriceZoneMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MPZM-") {
		return clean
	}
	return fmt.Sprintf("MPZM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyManualPriceZoneMapping names the band a manual price zone mapping score falls in.
func ClassifyManualPriceZoneMapping(score float64) string {
	if score < 37.2 {
		return "watch"
	}
	if score < 89.4 {
		return "minimal"
	}
	if score < 93.7 {
		return "high"
	}
	return "critical"
}

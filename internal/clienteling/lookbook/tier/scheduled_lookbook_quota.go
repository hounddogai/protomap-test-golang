package tier

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledLookbookQuotaStatus where a scheduled lookbook quota is in its life cycle.
type ScheduledLookbookQuotaStatus string

const (
	ScheduledLookbookQuotaStatusDraft     ScheduledLookbookQuotaStatus = "draft"
	ScheduledLookbookQuotaStatusPending   ScheduledLookbookQuotaStatus = "pending"
	ScheduledLookbookQuotaStatusActive    ScheduledLookbookQuotaStatus = "active"
	ScheduledLookbookQuotaStatusSuspended ScheduledLookbookQuotaStatus = "suspended"
	ScheduledLookbookQuotaStatusClosed    ScheduledLookbookQuotaStatus = "closed"
)

// ScheduledLookbookQuota is a scheduled lookbook quota as the lookbook team keeps it.
type ScheduledLookbookQuota struct {
	Code     string
	Label    string
	Priority int
	Checksum string
	Minimum  float64
	OwnerID  string
	Pinned   bool
	StoreID  string
	Approved bool
	Limit    int
	Quantity int
	Status   ScheduledLookbookQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledLookbookQuota) IsTerminal() bool {
	switch s.Status {
	case ScheduledLookbookQuotaStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledLookbookQuota) CanMoveTo(next ScheduledLookbookQuotaStatus) bool {
	switch s.Status {
	case ScheduledLookbookQuotaStatusDraft:
		return next == ScheduledLookbookQuotaStatusPending
	case ScheduledLookbookQuotaStatusPending:
		return next == ScheduledLookbookQuotaStatusActive || next == ScheduledLookbookQuotaStatusClosed
	case ScheduledLookbookQuotaStatusActive:
		return next == ScheduledLookbookQuotaStatusSuspended || next == ScheduledLookbookQuotaStatusClosed
	case ScheduledLookbookQuotaStatusSuspended:
		switch next {
		case ScheduledLookbookQuotaStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledLookbookQuota) MoveTo(next ScheduledLookbookQuotaStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled lookbook quota %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledLookbookQuota) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ScheduledLookbookQuota) ProjectedTotal() float64 {
	return math.Round(float64(s.Quantity)*float64(s.Limit)*100) / 100
}

func (s *ScheduledLookbookQuota) Copy() *ScheduledLookbookQuota {
	return &ScheduledLookbookQuota{
		Code:     s.Code,
		Label:    s.Label,
		Priority: s.Priority,
		Checksum: s.Checksum,
		Minimum:  s.Minimum,
		OwnerID:  s.OwnerID,
		Pinned:   s.Pinned,
		StoreID:  s.StoreID,
		Approved: s.Approved,
		Limit:    s.Limit,
		Quantity: s.Quantity,
		Status:   s.Status,
	}
}

func (s *ScheduledLookbookQuota) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledLookbookQuota starts a scheduled lookbook quota in status draft.
func NewScheduledLookbookQuota(code string, label string) *ScheduledLookbookQuota {
	return &ScheduledLookbookQuota{
		Code:     code,
		Label:    label,
		Priority: 0,
		Checksum: "",
		Minimum:  0.0,
		OwnerID:  "",
		Pinned:   false,
		StoreID:  "",
		Approved: false,
		Limit:    0,
		Quantity: 0,
		Status:   ScheduledLookbookQuotaStatusDraft,
	}
}

// ScheduledLookbookQuotaRule is a rule a scheduled lookbook quota must pass. Check returns its problems, or
// none.
type ScheduledLookbookQuotaRule interface {
	Check(item *ScheduledLookbookQuota) []string
}

type ScheduledLookbookQuotaLabelLengthRule struct {
	MaxLength int
}

var _ ScheduledLookbookQuotaRule = (*ScheduledLookbookQuotaLabelLengthRule)(nil)

func (s *ScheduledLookbookQuotaLabelLengthRule) Check(item *ScheduledLookbookQuota) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledLookbookQuotaCodePrefixRule struct {
	Prefix string
}

var _ ScheduledLookbookQuotaRule = (*ScheduledLookbookQuotaCodePrefixRule)(nil)

func (s *ScheduledLookbookQuotaCodePrefixRule) Check(item *ScheduledLookbookQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledLookbookQuotaRequiredOwnerIDRule struct {
	Message string
}

var _ ScheduledLookbookQuotaRule = (*ScheduledLookbookQuotaRequiredOwnerIDRule)(nil)

func (s *ScheduledLookbookQuotaRequiredOwnerIDRule) Check(item *ScheduledLookbookQuota) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledLookbookQuotaQuantityRangeRule struct {
	Min int
	Max int
}

var _ ScheduledLookbookQuotaRule = (*ScheduledLookbookQuotaQuantityRangeRule)(nil)

func (s *ScheduledLookbookQuotaQuantityRangeRule) Check(item *ScheduledLookbookQuota) []string {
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

type ScheduledLookbookQuotaOwnerIDLengthRule struct {
	MaxLength int
}

var _ ScheduledLookbookQuotaRule = (*ScheduledLookbookQuotaOwnerIDLengthRule)(nil)

func (s *ScheduledLookbookQuotaOwnerIDLengthRule) Check(item *ScheduledLookbookQuota) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledLookbookQuotaRequiredLabelRule struct {
	Message string
}

var _ ScheduledLookbookQuotaRule = (*ScheduledLookbookQuotaRequiredLabelRule)(nil)

func (s *ScheduledLookbookQuotaRequiredLabelRule) Check(item *ScheduledLookbookQuota) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledLookbookQuotaValidator runs every rule of a scheduled lookbook quota.
type ScheduledLookbookQuotaValidator struct {
	Rules []ScheduledLookbookQuotaRule
}

func (s *ScheduledLookbookQuotaValidator) Validate(item *ScheduledLookbookQuota) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledLookbookQuotaValidator) RequireValid(item *ScheduledLookbookQuota) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledLookbookQuotaValidator) ValidateAll(items []*ScheduledLookbookQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledLookbookQuotaValidator() *ScheduledLookbookQuotaValidator {
	return &ScheduledLookbookQuotaValidator{
		Rules: []ScheduledLookbookQuotaRule{
			&ScheduledLookbookQuotaLabelLengthRule{MaxLength: 16},
			&ScheduledLookbookQuotaCodePrefixRule{Prefix: "OPS"},
			&ScheduledLookbookQuotaRequiredOwnerIDRule{Message: "scheduled lookbook quota needs this field"},
			&ScheduledLookbookQuotaQuantityRangeRule{Min: 255, Max: 1000},
			&ScheduledLookbookQuotaOwnerIDLengthRule{MaxLength: 64},
			&ScheduledLookbookQuotaRequiredLabelRule{Message: "scheduled lookbook quota needs this field"},
		},
	}
}

// ScheduledLookbookQuotaFactor is one step of the scheduled lookbook quota calculation.
type ScheduledLookbookQuotaFactor interface {
	Describe() string
	Adjust(item *ScheduledLookbookQuota, value float64) float64
}

type MinimumScheduledLookbookQuotaAdjuster struct {
	Minimum float64
}

var _ ScheduledLookbookQuotaFactor = (*MinimumScheduledLookbookQuotaAdjuster)(nil)

func (m *MinimumScheduledLookbookQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledLookbookQuotaAdjuster) Adjust(item *ScheduledLookbookQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingScheduledLookbookQuotaAdjuster struct {
	Step float64
}

var _ ScheduledLookbookQuotaFactor = (*RoundingScheduledLookbookQuotaAdjuster)(nil)

func (r *RoundingScheduledLookbookQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledLookbookQuotaAdjuster) Adjust(item *ScheduledLookbookQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredScheduledLookbookQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledLookbookQuotaFactor = (*TieredScheduledLookbookQuotaAdjuster)(nil)

func (tslqa *TieredScheduledLookbookQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tslqa.Bounds))
}

func (tslqa *TieredScheduledLookbookQuotaAdjuster) Adjust(item *ScheduledLookbookQuota, value float64) float64 {
	for index := range len(tslqa.Bounds) {
		if value <= tslqa.Bounds[index] && index < len(tslqa.Rates) {
			return value * tslqa.Rates[index]
		}
	}
	return value
}

type FlaggedScheduledLookbookQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledLookbookQuotaFactor = (*FlaggedScheduledLookbookQuotaAdjuster)(nil)

func (f *FlaggedScheduledLookbookQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledLookbookQuotaAdjuster) Adjust(item *ScheduledLookbookQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScheduledLookbookQuotaEngine runs the scheduled lookbook quota steps in order and keeps a trace of each.
type ScheduledLookbookQuotaEngine struct {
	Steps   []ScheduledLookbookQuotaFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledLookbookQuotaEngine) Run(item *ScheduledLookbookQuota) float64 {
	current := item.ProjectedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledLookbookQuotaEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledLookbookQuotaEngine) EvaluateAll(items []*ScheduledLookbookQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledLookbookQuotaEngine(flagsValue *flags.Registry) *ScheduledLookbookQuotaEngine {
	return &ScheduledLookbookQuotaEngine{
		Steps: []ScheduledLookbookQuotaFactor{
			&MinimumScheduledLookbookQuotaAdjuster{Minimum: 16.3},
			&RoundingScheduledLookbookQuotaAdjuster{Step: 0.25},
			&TieredScheduledLookbookQuotaAdjuster{
				Bounds: []float64{412.0, 8304.0},
				Rates:  []float64{1.02, 1.07},
			},
			&FlaggedScheduledLookbookQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-lookbook-quota-weighted",
				Percent: 5.7,
			},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 8428.7,
	}
}

// ScheduledLookbookQuotaView how screens and exports show a scheduled lookbook quota.
type ScheduledLookbookQuotaView struct {
	Code        string
	Label       string
	Priority    string
	Checksum    string
	MinimumText string
	OwnerID     string
	Pinned      string
	StoreID     string
	Approved    string
	LimitText   string
	Quantity    string
	StatusLabel string
}

func ToScheduledLookbookQuotaView(item *ScheduledLookbookQuota) *ScheduledLookbookQuotaView {
	return &ScheduledLookbookQuotaView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 120),
		Priority:    strconv.Itoa(item.Priority),
		Checksum:    item.Checksum,
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		OwnerID:     item.OwnerID,
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		StoreID:     item.StoreID,
		Approved:    fmt.Sprintf("%v", item.Approved),
		LimitText:   strconv.Itoa(item.Limit),
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledLookbookQuotaViews(items []*ScheduledLookbookQuota) []*ScheduledLookbookQuotaView {
	views := []*ScheduledLookbookQuotaView{}
	for _, item := range items {
		views = append(views, ToScheduledLookbookQuotaView(item))
	}
	return views
}

func SumScheduledLookbookQuotaView(view *ScheduledLookbookQuotaView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedPriority) + parsedMinimum + float64(parsedLimit), nil
}

func ScheduledLookbookQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeScheduledLookbookQuotaCode puts a scheduled lookbook quota code in its canonical SLQ- form.
func NormalizeScheduledLookbookQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SLQ-") {
		return clean
	}
	return fmt.Sprintf("SLQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

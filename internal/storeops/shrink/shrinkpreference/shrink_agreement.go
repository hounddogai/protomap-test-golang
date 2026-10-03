package shrinkpreference

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkAgreementStatus where a shrink agreement is in its life cycle.
type ShrinkAgreementStatus string

const (
	ShrinkAgreementStatusCreated   ShrinkAgreementStatus = "created"
	ShrinkAgreementStatusValidated ShrinkAgreementStatus = "validated"
	ShrinkAgreementStatusPublished ShrinkAgreementStatus = "published"
	ShrinkAgreementStatusRetired   ShrinkAgreementStatus = "retired"
)

// ShrinkAgreement is a shrink agreement. Its code is unique within a tenant.
type ShrinkAgreement struct {
	Code        string
	Label       string
	Phone       string
	Cost        float64
	Description string
	Pinned      bool
	Attributes  map[string]string
	UpdatedAt   int
	Status      ShrinkAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkAgreement) IsTerminal() bool {
	switch s.Status {
	case ShrinkAgreementStatusRetired:
		return true
	}
	return false
}

func (s *ShrinkAgreement) CanMoveTo(next ShrinkAgreementStatus) bool {
	switch s.Status {
	case ShrinkAgreementStatusCreated:
		return next == ShrinkAgreementStatusValidated || next == ShrinkAgreementStatusPublished
	case ShrinkAgreementStatusValidated:
		return next == ShrinkAgreementStatusPublished || next == ShrinkAgreementStatusRetired
	case ShrinkAgreementStatusPublished:
		switch next {
		case ShrinkAgreementStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkAgreement) MoveTo(next ShrinkAgreementStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink agreement %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ShrinkAgreement) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *ShrinkAgreement) WeightedLoad() float64 {
	return math.Round((float64(s.UpdatedAt)-s.Cost)*100) / 100
}

func (s *ShrinkAgreement) Copy() *ShrinkAgreement {
	return &ShrinkAgreement{
		Code:        s.Code,
		Label:       s.Label,
		Phone:       s.Phone,
		Cost:        s.Cost,
		Description: s.Description,
		Pinned:      s.Pinned,
		Attributes:  s.Attributes,
		UpdatedAt:   s.UpdatedAt,
		Status:      s.Status,
	}
}

func (s *ShrinkAgreement) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShrinkAgreement starts a shrink agreement in status created.
func NewShrinkAgreement(code string, label string) *ShrinkAgreement {
	return &ShrinkAgreement{
		Code:        code,
		Label:       label,
		Phone:       "",
		Cost:        0.0,
		Description: "",
		Pinned:      false,
		Attributes:  map[string]string{},
		UpdatedAt:   0,
		Status:      ShrinkAgreementStatusCreated,
	}
}

// ShrinkAgreementStep is one step of the shrink agreement calculation.
type ShrinkAgreementStep interface {
	Describe() string
	Adjust(item *ShrinkAgreement, value float64) float64
}

type RoundingShrinkAgreementAdjuster struct {
	Step float64
}

var _ ShrinkAgreementStep = (*RoundingShrinkAgreementAdjuster)(nil)

func (r *RoundingShrinkAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkAgreementAdjuster) Adjust(item *ShrinkAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumShrinkAgreementAdjuster struct {
	Minimum float64
}

var _ ShrinkAgreementStep = (*MinimumShrinkAgreementAdjuster)(nil)

func (m *MinimumShrinkAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShrinkAgreementAdjuster) Adjust(item *ShrinkAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ShrinkAgreementUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ShrinkAgreementStep = (*ShrinkAgreementUpdatedAtOffsetAdjuster)(nil)

func (s *ShrinkAgreementUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", s.Weight)
}

func (s *ShrinkAgreementUpdatedAtOffsetAdjuster) Adjust(item *ShrinkAgreement, value float64) float64 {
	return value + float64(item.UpdatedAt)*s.Weight
}

type LabelShrinkAgreementAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkAgreementStep = (*LabelShrinkAgreementAdjuster)(nil)

func (l *LabelShrinkAgreementAdjuster) Describe() string {
	return "by label"
}

func (l *LabelShrinkAgreementAdjuster) Adjust(item *ShrinkAgreement, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShrinkAgreementEngine runs the shrink agreement steps in order and keeps a trace of each.
type ShrinkAgreementEngine struct {
	Steps   []ShrinkAgreementStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkAgreementEngine) Price(item *ShrinkAgreement) float64 {
	current := item.WeightedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkAgreementEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkAgreementEngine) EvaluateAll(items []*ShrinkAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShrinkAgreementEngine() *ShrinkAgreementEngine {
	return &ShrinkAgreementEngine{
		Steps: []ShrinkAgreementStep{
			&RoundingShrinkAgreementAdjuster{Step: 0.25},
			&MinimumShrinkAgreementAdjuster{Minimum: 19.8},
			&ShrinkAgreementUpdatedAtOffsetAdjuster{Weight: 1.44},
			&LabelShrinkAgreementAdjuster{Factors: map[string]float64{"west": 0.8}},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 63442.8,
	}
}

// ShrinkAgreementView how screens and exports show a shrink agreement.
type ShrinkAgreementView struct {
	CodeText      string
	Label         string
	Phone         string
	CostText      string
	Description   string
	Pinned        string
	UpdatedAtText string
	StatusLabel   string
}

func ToShrinkAgreementView(item *ShrinkAgreement) *ShrinkAgreementView {
	return &ShrinkAgreementView{
		CodeText:      item.Code,
		Label:         item.Label,
		Phone:         text.Truncate(item.Phone, 120),
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Description:   text.Truncate(item.Description, 120),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkAgreementViews(items []*ShrinkAgreement) []*ShrinkAgreementView {
	views := []*ShrinkAgreementView{}
	for _, item := range items {
		views = append(views, ToShrinkAgreementView(item))
	}
	return views
}

func SumShrinkAgreementView(view *ShrinkAgreementView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedCost + float64(parsedUpdatedAt), nil
}

// NormalizeShrinkAgreementCode puts a shrink agreement code in its canonical SA- form.
func NormalizeShrinkAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SA-") {
		return clean
	}
	return fmt.Sprintf("SA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ShrinkAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ShrinkAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ClassifyShrinkAgreement names the band a shrink agreement score falls in.
func ClassifyShrinkAgreement(score float64) string {
	if score < 17.2 {
		return "minimal"
	}
	if score < 76.2 {
		return "low"
	}
	if score < 84.0 {
		return "ok"
	}
	if score < 94.7 {
		return "high"
	}
	return "medium"
}

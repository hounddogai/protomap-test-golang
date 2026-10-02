package draft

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

// AccrualAgreementStatus where a accrual agreement is in its life cycle.
type AccrualAgreementStatus string

const (
	AccrualAgreementStatusProposed  AccrualAgreementStatus = "proposed"
	AccrualAgreementStatusApproved  AccrualAgreementStatus = "approved"
	AccrualAgreementStatusRejected  AccrualAgreementStatus = "rejected"
	AccrualAgreementStatusWithdrawn AccrualAgreementStatus = "withdrawn"
)

// AccrualAgreement is a accrual agreement. Its code is unique within a tenant.
type AccrualAgreement struct {
	Code         string
	Name         string
	UpdatedAt    int
	Ratio        float64
	Quantity     int
	GraceDays    int
	ContactEmail string
	Source       string
	Tags         []string
	ReorderPoint int
	Status       AccrualAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualAgreement) IsTerminal() bool {
	switch a.Status {
	case AccrualAgreementStatusWithdrawn:
		return true
	}
	return false
}

func (a *AccrualAgreement) CanMoveTo(next AccrualAgreementStatus) bool {
	switch a.Status {
	case AccrualAgreementStatusProposed:
		return next == AccrualAgreementStatusRejected || next == AccrualAgreementStatusWithdrawn
	case AccrualAgreementStatusApproved:
		return next == AccrualAgreementStatusRejected || next == AccrualAgreementStatusWithdrawn
	case AccrualAgreementStatusRejected:
		return next == AccrualAgreementStatusWithdrawn
	}
	return false
}

func (a *AccrualAgreement) MoveTo(next AccrualAgreementStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual agreement %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (a *AccrualAgreement) Label() string {
	return fmt.Sprintf("%v %v", "accrual agreement", a.Code)
}

func (a *AccrualAgreement) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AccrualAgreement) WeightedValue() float64 {
	return math.Round(float64(a.Quantity)*float64(a.ReorderPoint)*100) / 100
}

func (a *AccrualAgreement) Copy() *AccrualAgreement {
	return &AccrualAgreement{
		Code:         a.Code,
		Name:         a.Name,
		UpdatedAt:    a.UpdatedAt,
		Ratio:        a.Ratio,
		Quantity:     a.Quantity,
		GraceDays:    a.GraceDays,
		ContactEmail: a.ContactEmail,
		Source:       a.Source,
		Tags:         a.Tags,
		ReorderPoint: a.ReorderPoint,
		Status:       a.Status,
	}
}

func (a *AccrualAgreement) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAccrualAgreement starts a accrual agreement in status proposed.
func NewAccrualAgreement(code string, name string) *AccrualAgreement {
	return &AccrualAgreement{
		Code:         code,
		Name:         name,
		UpdatedAt:    0,
		Ratio:        0.0,
		Quantity:     0,
		GraceDays:    0,
		ContactEmail: "",
		Source:       "",
		Tags:         []string{},
		ReorderPoint: 0,
		Status:       AccrualAgreementStatusProposed,
	}
}

// AccrualAgreementRule is a rule a accrual agreement must pass. Check returns its problems, or none.
type AccrualAgreementRule interface {
	Check(item *AccrualAgreement) []string
}

type AccrualAgreementContactEmailLengthRule struct {
	MaxLength int
}

var _ AccrualAgreementRule = (*AccrualAgreementContactEmailLengthRule)(nil)

func (a *AccrualAgreementContactEmailLengthRule) Check(item *AccrualAgreement) []string {
	size := len(item.ContactEmail)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualAgreementTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ AccrualAgreementRule = (*AccrualAgreementTagsLimitRule)(nil)

func (a *AccrualAgreementTagsLimitRule) Check(item *AccrualAgreement) []string {
	problems := []string{}
	if len(item.Tags) > a.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), a.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(a.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type AccrualAgreementAllowedNameRule struct {
	Allowed []string
}

var _ AccrualAgreementRule = (*AccrualAgreementAllowedNameRule)(nil)

func (a *AccrualAgreementAllowedNameRule) Check(item *AccrualAgreement) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

// AccrualAgreementValidator runs every rule of a accrual agreement.
type AccrualAgreementValidator struct {
	Rules []AccrualAgreementRule
}

func (a *AccrualAgreementValidator) Validate(item *AccrualAgreement) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualAgreementValidator) RequireValid(item *AccrualAgreement) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualAgreementValidator) ValidateAll(items []*AccrualAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualAgreementValidator() *AccrualAgreementValidator {
	return &AccrualAgreementValidator{
		Rules: []AccrualAgreementRule{
			&AccrualAgreementContactEmailLengthRule{MaxLength: 16},
			&AccrualAgreementTagsLimitRule{MaxCount: 32, Banned: []string{"legacy"}},
			&AccrualAgreementAllowedNameRule{Allowed: []string{"scheduled", "weighted"}},
		},
	}
}

// AccrualAgreementModifier is one step of the accrual agreement calculation.
type AccrualAgreementModifier interface {
	Describe() string
	Adjust(item *AccrualAgreement, value float64) float64
}

type SourceAccrualAgreementAdjuster struct {
	Factors map[string]float64
}

var _ AccrualAgreementModifier = (*SourceAccrualAgreementAdjuster)(nil)

func (s *SourceAccrualAgreementAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAccrualAgreementAdjuster) Adjust(item *AccrualAgreement, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type AccrualAgreementRatioOffsetAdjuster struct {
	Weight float64
}

var _ AccrualAgreementModifier = (*AccrualAgreementRatioOffsetAdjuster)(nil)

func (a *AccrualAgreementRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", a.Weight)
}

func (a *AccrualAgreementRatioOffsetAdjuster) Adjust(item *AccrualAgreement, value float64) float64 {
	return value + item.Ratio*a.Weight
}

type CapAccrualAgreementAdjuster struct {
	Cap float64
}

var _ AccrualAgreementModifier = (*CapAccrualAgreementAdjuster)(nil)

func (c *CapAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualAgreementAdjuster) Adjust(item *AccrualAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAccrualAgreementAdjuster struct {
	Minimum float64
}

var _ AccrualAgreementModifier = (*MinimumAccrualAgreementAdjuster)(nil)

func (m *MinimumAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAccrualAgreementAdjuster) Adjust(item *AccrualAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AccrualAgreementEngine runs the accrual agreement steps in order and keeps a trace of each.
type AccrualAgreementEngine struct {
	Steps   []AccrualAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualAgreementEngine) Evaluate(item *AccrualAgreement) float64 {
	current := item.WeightedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualAgreementEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualAgreementEngine) EvaluateAll(items []*AccrualAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAccrualAgreementEngine() *AccrualAgreementEngine {
	return &AccrualAgreementEngine{
		Steps: []AccrualAgreementModifier{
			&SourceAccrualAgreementAdjuster{Factors: map[string]float64{"retail": 1.16, "central": 1.24}},
			&AccrualAgreementRatioOffsetAdjuster{Weight: 0.11},
			&CapAccrualAgreementAdjuster{Cap: 39412.0},
			&MinimumAccrualAgreementAdjuster{Minimum: 10.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 53030.2,
	}
}

// AccrualAgreementView how screens and exports show a accrual agreement.
type AccrualAgreementView struct {
	CodeText     string
	Name         string
	UpdatedAt    string
	Ratio        string
	QuantityText string
	GraceDays    string
	ContactEmail string
	Source       string
	ReorderPoint string
	StatusLabel  string
}

func ToAccrualAgreementView(item *AccrualAgreement) *AccrualAgreementView {
	return &AccrualAgreementView{
		CodeText:     text.Truncate(item.Code, 120),
		Name:         item.Name,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		GraceDays:    strconv.Itoa(item.GraceDays),
		ContactEmail: text.Truncate(item.ContactEmail, 120),
		Source:       item.Source,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualAgreementViews(items []*AccrualAgreement) []*AccrualAgreementView {
	views := []*AccrualAgreementView{}
	for _, item := range items {
		views = append(views, ToAccrualAgreementView(item))
	}
	return views
}

func SumAccrualAgreementView(view *AccrualAgreementView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedRatio + float64(parsedQuantity), nil
}

// NormalizeAccrualAgreementCode puts a accrual agreement code in its canonical AA- form.
func NormalizeAccrualAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AA-") {
		return clean
	}
	return fmt.Sprintf("AA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAccrualAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AccrualAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyAccrualAgreement names the band a accrual agreement score falls in.
func ClassifyAccrualAgreement(score float64) string {
	if score < 15.3 {
		return "watch"
	}
	if score < 78.0 {
		return "medium"
	}
	if score < 79.2 {
		return "low"
	}
	return "elevated"
}

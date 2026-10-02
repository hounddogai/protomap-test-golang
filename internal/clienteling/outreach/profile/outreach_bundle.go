package profile

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachBundleStatus where a outreach bundle is in its life cycle.
type OutreachBundleStatus string

const (
	OutreachBundleStatusOpen     OutreachBundleStatus = "open"
	OutreachBundleStatusInReview OutreachBundleStatus = "in_review"
	OutreachBundleStatusResolved OutreachBundleStatus = "resolved"
	OutreachBundleStatusReopened OutreachBundleStatus = "reopened"
	OutreachBundleStatusArchived OutreachBundleStatus = "archived"
)

// OutreachBundle is a outreach bundle. Its code is unique within a tenant.
type OutreachBundle struct {
	Code      string
	Name      string
	Attempts  int
	Sequence  int
	Quantity  int
	Active    bool
	CreatedAt int
	Status    OutreachBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachBundle) IsTerminal() bool {
	switch o.Status {
	case OutreachBundleStatusArchived:
		return true
	}
	return false
}

func (o *OutreachBundle) CanMoveTo(next OutreachBundleStatus) bool {
	switch o.Status {
	case OutreachBundleStatusOpen:
		switch next {
		case OutreachBundleStatusInReview:
			return true
		}
		return false
	case OutreachBundleStatusInReview:
		return next == OutreachBundleStatusReopened || next == OutreachBundleStatusArchived
	case OutreachBundleStatusResolved:
		switch next {
		case OutreachBundleStatusReopened, OutreachBundleStatusArchived:
			return true
		}
		return false
	case OutreachBundleStatusReopened:
		switch next {
		case OutreachBundleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachBundle) MoveTo(next OutreachBundleStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach bundle %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachBundle) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Name)
}

func (o *OutreachBundle) NetLoad() float64 {
	return math.Round((float64(o.CreatedAt)+float64(o.Quantity))*100) / 100
}

func (o *OutreachBundle) Copy() *OutreachBundle {
	return &OutreachBundle{
		Code:      o.Code,
		Name:      o.Name,
		Attempts:  o.Attempts,
		Sequence:  o.Sequence,
		Quantity:  o.Quantity,
		Active:    o.Active,
		CreatedAt: o.CreatedAt,
		Status:    o.Status,
	}
}

func (o *OutreachBundle) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOutreachBundle starts a outreach bundle in status open.
func NewOutreachBundle(code string, name string) *OutreachBundle {
	return &OutreachBundle{
		Code:      code,
		Name:      name,
		Attempts:  0,
		Sequence:  0,
		Quantity:  0,
		Active:    false,
		CreatedAt: 0,
		Status:    OutreachBundleStatusOpen,
	}
}

// OutreachBundleRule is a rule a outreach bundle must pass. Check returns its problems, or none.
type OutreachBundleRule interface {
	Check(item *OutreachBundle) []string
}

type OutreachBundleCodeLengthRule struct {
	MaxLength int
}

var _ OutreachBundleRule = (*OutreachBundleCodeLengthRule)(nil)

func (o *OutreachBundleCodeLengthRule) Check(item *OutreachBundle) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachBundleRequiredCodeRule struct {
	Message string
}

var _ OutreachBundleRule = (*OutreachBundleRequiredCodeRule)(nil)

func (o *OutreachBundleRequiredCodeRule) Check(item *OutreachBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachBundleRequiredNameRule struct {
	Message string
}

var _ OutreachBundleRule = (*OutreachBundleRequiredNameRule)(nil)

func (o *OutreachBundleRequiredNameRule) Check(item *OutreachBundle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachBundleSequenceRangeRule struct {
	Min int
	Max int
}

var _ OutreachBundleRule = (*OutreachBundleSequenceRangeRule)(nil)

func (o *OutreachBundleSequenceRangeRule) Check(item *OutreachBundle) []string {
	value := item.Sequence
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachBundleAllowedCodeRule struct {
	Allowed []string
}

var _ OutreachBundleRule = (*OutreachBundleAllowedCodeRule)(nil)

func (o *OutreachBundleAllowedCodeRule) Check(item *OutreachBundle) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

// OutreachBundleValidator runs every rule of a outreach bundle.
type OutreachBundleValidator struct {
	Rules []OutreachBundleRule
}

func (o *OutreachBundleValidator) Validate(item *OutreachBundle) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachBundleValidator) RequireValid(item *OutreachBundle) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachBundleValidator) ValidateAll(items []*OutreachBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachBundleValidator() *OutreachBundleValidator {
	return &OutreachBundleValidator{
		Rules: []OutreachBundleRule{
			&OutreachBundleCodeLengthRule{MaxLength: 32},
			&OutreachBundleRequiredCodeRule{Message: "outreach bundle needs this field"},
			&OutreachBundleRequiredNameRule{Message: "outreach bundle needs a value"},
			&OutreachBundleSequenceRangeRule{Min: 32, Max: 255},
			&OutreachBundleAllowedCodeRule{Allowed: []string{"tiered", "legacy"}},
		},
	}
}

// OutreachBundleView how screens and exports show a outreach bundle.
type OutreachBundleView struct {
	Code         string
	Name         string
	AttemptsText string
	Sequence     string
	Quantity     string
	Active       string
	CreatedAt    string
	StatusLabel  string
}

func ToOutreachBundleView(item *OutreachBundle) *OutreachBundleView {
	return &OutreachBundleView{
		Code:         item.Code,
		Name:         item.Name,
		AttemptsText: strconv.Itoa(item.Attempts),
		Sequence:     strconv.Itoa(item.Sequence),
		Quantity:     strconv.Itoa(item.Quantity),
		Active:       fmt.Sprintf("%v", item.Active),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachBundleViews(items []*OutreachBundle) []*OutreachBundleView {
	views := []*OutreachBundleView{}
	for _, item := range items {
		views = append(views, ToOutreachBundleView(item))
	}
	return views
}

func SumOutreachBundleView(view *OutreachBundleView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedSequence) + float64(parsedQuantity), nil
}

// ProbeOutreachBundle runs the default retry policy against a probe that succeeds late.
func ProbeOutreachBundle() int {
	policy := retry.DefaultPolicy("outreach-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func OutreachBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizeOutreachBundleCode puts a outreach bundle code in its canonical OB- form.
func NormalizeOutreachBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OB-") {
		return clean
	}
	return fmt.Sprintf("OB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyOutreachBundle names the band a outreach bundle score falls in.
func ClassifyOutreachBundle(score float64) string {
	if score < 53.7 {
		return "elevated"
	}
	if score < 71.1 {
		return "watch"
	}
	return "low"
}

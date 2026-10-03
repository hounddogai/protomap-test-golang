package mapping

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationTemplateStatus where a localization template is in its life cycle.
type LocalizationTemplateStatus string

const (
	LocalizationTemplateStatusRequested LocalizationTemplateStatus = "requested"
	LocalizationTemplateStatusGranted   LocalizationTemplateStatus = "granted"
	LocalizationTemplateStatusRevoked   LocalizationTemplateStatus = "revoked"
	LocalizationTemplateStatusExpired   LocalizationTemplateStatus = "expired"
)

// LocalizationTemplate is one localization template, with what the planners need to act on it.
type LocalizationTemplate struct {
	Code    string
	Label   string
	Cost    float64
	Segment string
	Pinned  bool
	Tags    []string
	Source  string
	Unit    string
	Status  LocalizationTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationTemplate) IsTerminal() bool {
	switch l.Status {
	case LocalizationTemplateStatusExpired:
		return true
	}
	return false
}

func (l *LocalizationTemplate) CanMoveTo(next LocalizationTemplateStatus) bool {
	switch l.Status {
	case LocalizationTemplateStatusRequested:
		switch next {
		case LocalizationTemplateStatusExpired:
			return true
		}
		return false
	case LocalizationTemplateStatusGranted:
		switch next {
		case LocalizationTemplateStatusExpired:
			return true
		}
		return false
	case LocalizationTemplateStatusRevoked:
		switch next {
		case LocalizationTemplateStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationTemplate) MoveTo(next LocalizationTemplateStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization template %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "localization template", l.Code)
}

func (l *LocalizationTemplate) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LocalizationTemplate) MeasuredValue() float64 {
	return l.Cost
}

func (l *LocalizationTemplate) Copy() *LocalizationTemplate {
	return &LocalizationTemplate{
		Code:    l.Code,
		Label:   l.Label,
		Cost:    l.Cost,
		Segment: l.Segment,
		Pinned:  l.Pinned,
		Tags:    l.Tags,
		Source:  l.Source,
		Unit:    l.Unit,
		Status:  l.Status,
	}
}

func (l *LocalizationTemplate) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLocalizationTemplate starts a localization template in status requested.
func NewLocalizationTemplate(code string, label string) *LocalizationTemplate {
	return &LocalizationTemplate{
		Code:    code,
		Label:   label,
		Cost:    0.0,
		Segment: "",
		Pinned:  false,
		Tags:    []string{},
		Source:  "",
		Unit:    "",
		Status:  LocalizationTemplateStatusRequested,
	}
}

// LocalizationTemplateRule is a rule a localization template must pass. Check returns its problems, or none.
type LocalizationTemplateRule interface {
	Check(item *LocalizationTemplate) []string
}

type LocalizationTemplateRequiredLabelRule struct {
	Message string
}

var _ LocalizationTemplateRule = (*LocalizationTemplateRequiredLabelRule)(nil)

func (l *LocalizationTemplateRequiredLabelRule) Check(item *LocalizationTemplate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationTemplateAllowedSourceRule struct {
	Allowed []string
}

var _ LocalizationTemplateRule = (*LocalizationTemplateAllowedSourceRule)(nil)

func (l *LocalizationTemplateAllowedSourceRule) Check(item *LocalizationTemplate) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is stale", item.Source)}
	}
	return []string{}
}

type LocalizationTemplateSourceLengthRule struct {
	MaxLength int
}

var _ LocalizationTemplateRule = (*LocalizationTemplateSourceLengthRule)(nil)

func (l *LocalizationTemplateSourceLengthRule) Check(item *LocalizationTemplate) []string {
	size := len(item.Source)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationTemplatePinnedGuardRule struct {
	Limit float64
}

var _ LocalizationTemplateRule = (*LocalizationTemplatePinnedGuardRule)(nil)

func (l *LocalizationTemplatePinnedGuardRule) Check(item *LocalizationTemplate) []string {
	if item.Pinned && item.Cost > l.Limit {
		return []string{fmt.Sprintf("cost %v exceeds %v while pinned", item.Cost, l.Limit)}
	}
	return []string{}
}

// LocalizationTemplateValidator runs every rule of a localization template.
type LocalizationTemplateValidator struct {
	Rules []LocalizationTemplateRule
}

func (l *LocalizationTemplateValidator) Validate(item *LocalizationTemplate) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationTemplateValidator) RequireValid(item *LocalizationTemplate) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationTemplateValidator) ValidateAll(items []*LocalizationTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationTemplateValidator() *LocalizationTemplateValidator {
	return &LocalizationTemplateValidator{
		Rules: []LocalizationTemplateRule{
			&LocalizationTemplateRequiredLabelRule{Message: "localization template needs an entry"},
			&LocalizationTemplateAllowedSourceRule{Allowed: []string{"strict", "primary"}},
			&LocalizationTemplateSourceLengthRule{MaxLength: 1000},
			&LocalizationTemplatePinnedGuardRule{Limit: 4.7},
		},
	}
}

// ClassifyLocalizationTemplate names the band a localization template score falls in.
func ClassifyLocalizationTemplate(score float64) string {
	if score < 3.3 {
		return "elevated"
	}
	if score < 23.6 {
		return "watch"
	}
	if score < 56.9 {
		return "low"
	}
	if score < 66.7 {
		return "ok"
	}
	return "medium"
}

// NormalizeLocalizationTemplateCode puts a localization template code in its canonical LT- form.
func NormalizeLocalizationTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LT-") {
		return clean
	}
	return fmt.Sprintf("LT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LocalizationTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.78
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeLocalizationTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

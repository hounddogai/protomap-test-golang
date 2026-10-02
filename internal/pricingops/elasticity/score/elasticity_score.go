// Package score holds the elasticity score records of pricingops's elasticity work, and the rules, stores,
// and calculations around them.
package score

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityScoreStatus where a elasticity score is in its life cycle.
type ElasticityScoreStatus string

const (
	ElasticityScoreStatusCreated   ElasticityScoreStatus = "created"
	ElasticityScoreStatusValidated ElasticityScoreStatus = "validated"
	ElasticityScoreStatusPublished ElasticityScoreStatus = "published"
	ElasticityScoreStatusRetired   ElasticityScoreStatus = "retired"
)

// ElasticityScore is a elasticity score. Its code is unique within a tenant.
type ElasticityScore struct {
	Code      string
	Label     string
	SKU       string
	Score     float64
	Ratio     float64
	PromoCode string
	Summary   string
	Maximum   float64
	Discount  float64
	Status    ElasticityScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityScore) IsTerminal() bool {
	switch e.Status {
	case ElasticityScoreStatusRetired:
		return true
	}
	return false
}

func (e *ElasticityScore) CanMoveTo(next ElasticityScoreStatus) bool {
	switch e.Status {
	case ElasticityScoreStatusCreated:
		switch next {
		case ElasticityScoreStatusValidated:
			return true
		}
		return false
	case ElasticityScoreStatusValidated:
		return next == ElasticityScoreStatusRetired
	case ElasticityScoreStatusPublished:
		switch next {
		case ElasticityScoreStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityScore) MoveTo(next ElasticityScoreStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity score %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityScore) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Label)
}

func (e *ElasticityScore) EffectiveLoad() float64 {
	return math.Round((e.Maximum-e.Score)*100) / 100
}

func (e *ElasticityScore) Copy() *ElasticityScore {
	return &ElasticityScore{
		Code:      e.Code,
		Label:     e.Label,
		SKU:       e.SKU,
		Score:     e.Score,
		Ratio:     e.Ratio,
		PromoCode: e.PromoCode,
		Summary:   e.Summary,
		Maximum:   e.Maximum,
		Discount:  e.Discount,
		Status:    e.Status,
	}
}

func (e *ElasticityScore) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewElasticityScore starts a elasticity score in status created.
func NewElasticityScore(code string, label string) *ElasticityScore {
	return &ElasticityScore{
		Code:      code,
		Label:     label,
		SKU:       "",
		Score:     0.0,
		Ratio:     0.0,
		PromoCode: "",
		Summary:   "",
		Maximum:   0.0,
		Discount:  0.0,
		Status:    ElasticityScoreStatusCreated,
	}
}

// ElasticityScoreRule is a rule a elasticity score must pass. Check returns its problems, or none.
type ElasticityScoreRule interface {
	Check(item *ElasticityScore) []string
}

type ElasticityScoreCodePrefixRule struct {
	Prefix string
}

var _ ElasticityScoreRule = (*ElasticityScoreCodePrefixRule)(nil)

func (e *ElasticityScoreCodePrefixRule) Check(item *ElasticityScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type ElasticityScoreScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityScoreRule = (*ElasticityScoreScoreRangeRule)(nil)

func (e *ElasticityScoreScoreRangeRule) Check(item *ElasticityScore) []string {
	value := item.Score
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, e.Max))
	}
	return problems
}

type ElasticityScoreRequiredCodeRule struct {
	Message string
}

var _ ElasticityScoreRule = (*ElasticityScoreRequiredCodeRule)(nil)

func (e *ElasticityScoreRequiredCodeRule) Check(item *ElasticityScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityScoreLabelLengthRule struct {
	MaxLength int
}

var _ ElasticityScoreRule = (*ElasticityScoreLabelLengthRule)(nil)

func (e *ElasticityScoreLabelLengthRule) Check(item *ElasticityScore) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityScoreValidator runs every rule of a elasticity score.
type ElasticityScoreValidator struct {
	Rules []ElasticityScoreRule
}

func (e *ElasticityScoreValidator) Validate(item *ElasticityScore) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *ElasticityScoreValidator) RequireValid(item *ElasticityScore) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityScoreValidator) ValidateAll(items []*ElasticityScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityScoreValidator() *ElasticityScoreValidator {
	return &ElasticityScoreValidator{
		Rules: []ElasticityScoreRule{
			&ElasticityScoreCodePrefixRule{Prefix: "OPS"},
			&ElasticityScoreScoreRangeRule{Min: 7.9, Max: 1977.5},
			&ElasticityScoreRequiredCodeRule{Message: "elasticity score needs this field"},
			&ElasticityScoreLabelLengthRule{MaxLength: 120},
		},
	}
}

// ElasticityScoreView how screens and exports show a elasticity score.
type ElasticityScoreView struct {
	Code          string
	Label         string
	SKUText       string
	ScoreText     string
	Ratio         string
	PromoCodeText string
	Summary       string
	Maximum       string
	DiscountText  string
	StatusLabel   string
}

func ToElasticityScoreView(item *ElasticityScore) *ElasticityScoreView {
	return &ElasticityScoreView{
		Code:          item.Code,
		Label:         item.Label,
		SKUText:       text.Truncate(item.SKU, 64),
		ScoreText:     strconv.FormatFloat(item.Score, 'f', 2, 64),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		PromoCodeText: item.PromoCode,
		Summary:       text.Truncate(item.Summary, 120),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DiscountText:  strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityScoreViews(items []*ElasticityScore) []*ElasticityScoreView {
	views := []*ElasticityScoreView{}
	for _, item := range items {
		views = append(views, ToElasticityScoreView(item))
	}
	return views
}

func SumElasticityScoreView(view *ElasticityScoreView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedScore + parsedRatio + parsedMaximum, nil
}

func MergeElasticityScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ElasticityScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeElasticityScoreCode puts a elasticity score code in its canonical ES- form.
func NormalizeElasticityScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ES-") {
		return clean
	}
	return fmt.Sprintf("ES-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ElasticityScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

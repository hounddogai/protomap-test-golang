package slot

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandScoreStatus where a demand score is in its life cycle.
type DemandScoreStatus string

const (
	DemandScoreStatusRequested DemandScoreStatus = "requested"
	DemandScoreStatusGranted   DemandScoreStatus = "granted"
	DemandScoreStatusRevoked   DemandScoreStatus = "revoked"
	DemandScoreStatusExpired   DemandScoreStatus = "expired"
)

// DemandScore is the record of a demand score and its current status.
type DemandScore struct {
	Code        string
	Label       string
	Segment     string
	Description string
	SKU         string
	Timezone    string
	BasketSize  int
	Status      DemandScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandScore) IsTerminal() bool {
	switch d.Status {
	case DemandScoreStatusExpired:
		return true
	}
	return false
}

func (d *DemandScore) CanMoveTo(next DemandScoreStatus) bool {
	switch d.Status {
	case DemandScoreStatusRequested:
		switch next {
		case DemandScoreStatusGranted, DemandScoreStatusRevoked:
			return true
		}
		return false
	case DemandScoreStatusGranted:
		return next == DemandScoreStatusExpired
	case DemandScoreStatusRevoked:
		switch next {
		case DemandScoreStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DemandScore) MoveTo(next DemandScoreStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand score %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandScore) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DemandScore) MeasuredValue() float64 {
	return float64(d.BasketSize)
}

func (d *DemandScore) Copy() *DemandScore {
	return &DemandScore{
		Code:        d.Code,
		Label:       d.Label,
		Segment:     d.Segment,
		Description: d.Description,
		SKU:         d.SKU,
		Timezone:    d.Timezone,
		BasketSize:  d.BasketSize,
		Status:      d.Status,
	}
}

func (d *DemandScore) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDemandScore starts a demand score in status requested.
func NewDemandScore(code string, label string) *DemandScore {
	return &DemandScore{
		Code:        code,
		Label:       label,
		Segment:     "",
		Description: "",
		SKU:         "",
		Timezone:    "",
		BasketSize:  0,
		Status:      DemandScoreStatusRequested,
	}
}

// DemandScoreRule is a rule a demand score must pass. Check returns its problems, or none.
type DemandScoreRule interface {
	Check(item *DemandScore) []string
}

type DemandScoreRequiredSegmentRule struct {
	Message string
}

var _ DemandScoreRule = (*DemandScoreRequiredSegmentRule)(nil)

func (d *DemandScoreRequiredSegmentRule) Check(item *DemandScore) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandScoreRequiredDescriptionRule struct {
	Message string
}

var _ DemandScoreRule = (*DemandScoreRequiredDescriptionRule)(nil)

func (d *DemandScoreRequiredDescriptionRule) Check(item *DemandScore) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandScoreCodePrefixRule struct {
	Prefix string
}

var _ DemandScoreRule = (*DemandScoreCodePrefixRule)(nil)

func (d *DemandScoreCodePrefixRule) Check(item *DemandScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DemandScoreSegmentLengthRule struct {
	MaxLength int
}

var _ DemandScoreRule = (*DemandScoreSegmentLengthRule)(nil)

func (d *DemandScoreSegmentLengthRule) Check(item *DemandScore) []string {
	size := len(item.Segment)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DemandScoreValidator runs every rule of a demand score.
type DemandScoreValidator struct {
	Rules []DemandScoreRule
}

func (d *DemandScoreValidator) Validate(item *DemandScore) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandScoreValidator) RequireValid(item *DemandScore) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandScoreValidator) ValidateAll(items []*DemandScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandScoreValidator() *DemandScoreValidator {
	return &DemandScoreValidator{
		Rules: []DemandScoreRule{
			&DemandScoreRequiredSegmentRule{Message: "demand score needs an entry"},
			&DemandScoreRequiredDescriptionRule{Message: "demand score needs this field"},
			&DemandScoreCodePrefixRule{Prefix: "OPS"},
			&DemandScoreSegmentLengthRule{MaxLength: 86400},
		},
	}
}

// DemandScoreView how screens and exports show a demand score.
type DemandScoreView struct {
	CodeText       string
	Label          string
	Segment        string
	Description    string
	SKUText        string
	TimezoneText   string
	BasketSizeText string
	StatusLabel    string
}

func ToDemandScoreView(item *DemandScore) *DemandScoreView {
	return &DemandScoreView{
		CodeText:       item.Code,
		Label:          item.Label,
		Segment:        text.Truncate(item.Segment, 64),
		Description:    item.Description,
		SKUText:        text.Truncate(item.SKU, 80),
		TimezoneText:   text.Truncate(item.Timezone, 120),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToDemandScoreViews(items []*DemandScore) []*DemandScoreView {
	views := []*DemandScoreView{}
	for _, item := range items {
		views = append(views, ToDemandScoreView(item))
	}
	return views
}

func SumDemandScoreView(view *DemandScoreView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBasketSize), nil
}

// ClassifyDemandScore names the band a demand score score falls in.
func ClassifyDemandScore(score float64) string {
	if score < 90.9 {
		return "elevated"
	}
	if score < 93.2 {
		return "minimal"
	}
	return "low"
}

// ProbeDemandScore runs the default retry policy against a probe that succeeds late.
func ProbeDemandScore() int {
	policy := retry.DefaultPolicy("demand-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DemandScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.68
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DemandScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

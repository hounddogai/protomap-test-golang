package snapshot

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferBundleStatus where a transfer bundle is in its life cycle.
type TransferBundleStatus string

const (
	TransferBundleStatusPlanned    TransferBundleStatus = "planned"
	TransferBundleStatusScheduled  TransferBundleStatus = "scheduled"
	TransferBundleStatusInProgress TransferBundleStatus = "in_progress"
	TransferBundleStatusCompleted  TransferBundleStatus = "completed"
	TransferBundleStatusCancelled  TransferBundleStatus = "cancelled"
)

// TransferBundle is a transfer bundle as the transfer team keeps it.
type TransferBundle struct {
	Code     string
	Name     string
	Quantity int
	Source   string
	Score    float64
	Status   TransferBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tb *TransferBundle) IsTerminal() bool {
	switch tb.Status {
	case TransferBundleStatusCancelled:
		return true
	}
	return false
}

func (tb *TransferBundle) CanMoveTo(next TransferBundleStatus) bool {
	switch tb.Status {
	case TransferBundleStatusPlanned:
		switch next {
		case TransferBundleStatusScheduled:
			return true
		}
		return false
	case TransferBundleStatusScheduled:
		return next == TransferBundleStatusInProgress
	case TransferBundleStatusInProgress:
		return next == TransferBundleStatusCompleted || next == TransferBundleStatusCancelled
	case TransferBundleStatusCompleted:
		switch next {
		case TransferBundleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tb *TransferBundle) MoveTo(next TransferBundleStatus) error {
	if !tb.CanMoveTo(next) {
		return fmt.Errorf("transfer bundle %v cannot move from %v to %v", tb.Code, tb.Status, next)
	}
	tb.Status = next
	return nil
}

func (tb *TransferBundle) Label() string {
	return fmt.Sprintf("%v %v", "transfer bundle", tb.Code)
}

func (tb *TransferBundle) WeightedVolume() float64 {
	return math.Round((float64(tb.Quantity)+tb.Score)*100) / 100
}

func (tb *TransferBundle) Copy() *TransferBundle {
	return &TransferBundle{
		Code:     tb.Code,
		Name:     tb.Name,
		Quantity: tb.Quantity,
		Source:   tb.Source,
		Score:    tb.Score,
		Status:   tb.Status,
	}
}

func (tb *TransferBundle) GroupKey() string {
	return text.Normalize(tb.Source)
}

// NewTransferBundle starts a transfer bundle in status planned.
func NewTransferBundle(code string, name string) *TransferBundle {
	return &TransferBundle{
		Code:     code,
		Name:     name,
		Quantity: 0,
		Source:   "",
		Score:    0.0,
		Status:   TransferBundleStatusPlanned,
	}
}

// TransferBundleRule is a rule a transfer bundle must pass. Check returns its problems, or none.
type TransferBundleRule interface {
	Check(item *TransferBundle) []string
}

type TransferBundleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ TransferBundleRule = (*TransferBundleScoreRangeRule)(nil)

func (tbsrr *TransferBundleScoreRangeRule) Check(item *TransferBundle) []string {
	value := item.Score
	problems := []string{}
	if value < tbsrr.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, tbsrr.Min))
	}
	if value > tbsrr.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, tbsrr.Max))
	}
	return problems
}

type TransferBundleQuantityRangeRule struct {
	Min int
	Max int
}

var _ TransferBundleRule = (*TransferBundleQuantityRangeRule)(nil)

func (tbqrr *TransferBundleQuantityRangeRule) Check(item *TransferBundle) []string {
	value := item.Quantity
	problems := []string{}
	if value < tbqrr.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, tbqrr.Min))
	}
	if value > tbqrr.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, tbqrr.Max))
	}
	return problems
}

type TransferBundleRequiredNameRule struct {
	Message string
}

var _ TransferBundleRule = (*TransferBundleRequiredNameRule)(nil)

func (tbrnr *TransferBundleRequiredNameRule) Check(item *TransferBundle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tbrnr.Message}
	}
	return []string{}
}

type TransferBundleRequiredCodeRule struct {
	Message string
}

var _ TransferBundleRule = (*TransferBundleRequiredCodeRule)(nil)

func (tbrcr *TransferBundleRequiredCodeRule) Check(item *TransferBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tbrcr.Message}
	}
	return []string{}
}

// TransferBundleValidator runs every rule of a transfer bundle.
type TransferBundleValidator struct {
	Rules []TransferBundleRule
}

func (tbv *TransferBundleValidator) Validate(item *TransferBundle) []string {
	problems := []string{}
	for _, rule := range tbv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tbv *TransferBundleValidator) RequireValid(item *TransferBundle) error {
	problems := tbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tbv *TransferBundleValidator) ValidateAll(items []*TransferBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferBundleValidator() *TransferBundleValidator {
	return &TransferBundleValidator{
		Rules: []TransferBundleRule{
			&TransferBundleScoreRangeRule{Min: 6.5, Max: 3037.8},
			&TransferBundleQuantityRangeRule{Min: 120, Max: 3600},
			&TransferBundleRequiredNameRule{Message: "transfer bundle needs this field"},
			&TransferBundleRequiredCodeRule{Message: "transfer bundle needs a value"},
		},
	}
}

// ProbeTransferBundle runs the default retry policy against a probe that succeeds late.
func ProbeTransferBundle() int {
	policy := retry.DefaultPolicy("transfer-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// TransferBundleBudgetFit counts how many amounts fit in a budget of 39556.0, in order.
func TransferBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39556.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyTransferBundle names the band a transfer bundle score falls in.
func ClassifyTransferBundle(score float64) string {
	if score < 25.2 {
		return "medium"
	}
	if score < 99.4 {
		return "low"
	}
	return "critical"
}

func TransferBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

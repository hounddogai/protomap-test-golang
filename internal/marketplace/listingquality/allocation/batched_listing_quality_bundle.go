package allocation

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedListingQualityBundleStatus where a batched listing quality bundle is in its life cycle.
type BatchedListingQualityBundleStatus string

const (
	BatchedListingQualityBundleStatusRequested BatchedListingQualityBundleStatus = "requested"
	BatchedListingQualityBundleStatusGranted   BatchedListingQualityBundleStatus = "granted"
	BatchedListingQualityBundleStatusRevoked   BatchedListingQualityBundleStatus = "revoked"
	BatchedListingQualityBundleStatusExpired   BatchedListingQualityBundleStatus = "expired"
)

// BatchedListingQualityBundle is a batched listing quality bundle as the listing quality team keeps it.
type BatchedListingQualityBundle struct {
	Code   string
	Label  string
	Pinned bool
	Budget float64
	Unit   string
	Status BatchedListingQualityBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedListingQualityBundle) IsTerminal() bool {
	switch b.Status {
	case BatchedListingQualityBundleStatusExpired:
		return true
	}
	return false
}

func (b *BatchedListingQualityBundle) CanMoveTo(next BatchedListingQualityBundleStatus) bool {
	switch b.Status {
	case BatchedListingQualityBundleStatusRequested:
		return next == BatchedListingQualityBundleStatusGranted || next == BatchedListingQualityBundleStatusExpired
	case BatchedListingQualityBundleStatusGranted:
		switch next {
		case BatchedListingQualityBundleStatusRevoked, BatchedListingQualityBundleStatusExpired:
			return true
		}
		return false
	case BatchedListingQualityBundleStatusRevoked:
		switch next {
		case BatchedListingQualityBundleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedListingQualityBundle) MoveTo(next BatchedListingQualityBundleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched listing quality bundle %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedListingQualityBundle) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Label)
}

func (b *BatchedListingQualityBundle) MeasuredValue() float64 {
	return b.Budget
}

func (b *BatchedListingQualityBundle) Copy() *BatchedListingQualityBundle {
	return &BatchedListingQualityBundle{
		Code:   b.Code,
		Label:  b.Label,
		Pinned: b.Pinned,
		Budget: b.Budget,
		Unit:   b.Unit,
		Status: b.Status,
	}
}

func (b *BatchedListingQualityBundle) GroupKey() string {
	return text.Normalize(b.Unit)
}

// NewBatchedListingQualityBundle starts a batched listing quality bundle in status requested.
func NewBatchedListingQualityBundle(code string, label string) *BatchedListingQualityBundle {
	return &BatchedListingQualityBundle{
		Code:   code,
		Label:  label,
		Pinned: false,
		Budget: 0.0,
		Unit:   "",
		Status: BatchedListingQualityBundleStatusRequested,
	}
}

// BatchedListingQualityBundleRule is a rule a batched listing quality bundle must pass. Check returns its
// problems, or none.
type BatchedListingQualityBundleRule interface {
	Check(item *BatchedListingQualityBundle) []string
}

type BatchedListingQualityBundleRequiredUnitRule struct {
	Message string
}

var _ BatchedListingQualityBundleRule = (*BatchedListingQualityBundleRequiredUnitRule)(nil)

func (b *BatchedListingQualityBundleRequiredUnitRule) Check(item *BatchedListingQualityBundle) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedListingQualityBundleRequiredLabelRule struct {
	Message string
}

var _ BatchedListingQualityBundleRule = (*BatchedListingQualityBundleRequiredLabelRule)(nil)

func (b *BatchedListingQualityBundleRequiredLabelRule) Check(item *BatchedListingQualityBundle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedListingQualityBundleCodePrefixRule struct {
	Prefix string
}

var _ BatchedListingQualityBundleRule = (*BatchedListingQualityBundleCodePrefixRule)(nil)

func (b *BatchedListingQualityBundleCodePrefixRule) Check(item *BatchedListingQualityBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BatchedListingQualityBundleValidator runs every rule of a batched listing quality bundle.
type BatchedListingQualityBundleValidator struct {
	Rules []BatchedListingQualityBundleRule
}

func (b *BatchedListingQualityBundleValidator) Validate(item *BatchedListingQualityBundle) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedListingQualityBundleValidator) RequireValid(item *BatchedListingQualityBundle) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedListingQualityBundleValidator) ValidateAll(items []*BatchedListingQualityBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedListingQualityBundleValidator() *BatchedListingQualityBundleValidator {
	return &BatchedListingQualityBundleValidator{
		Rules: []BatchedListingQualityBundleRule{
			&BatchedListingQualityBundleRequiredUnitRule{
				Message: "batched listing quality bundle needs this field",
			},
			&BatchedListingQualityBundleRequiredLabelRule{
				Message: "batched listing quality bundle needs an entry",
			},
			&BatchedListingQualityBundleCodePrefixRule{Prefix: "X"},
		},
	}
}

// BatchedListingQualityBundleView how screens and exports show a batched listing quality bundle.
type BatchedListingQualityBundleView struct {
	Code        string
	LabelText   string
	Pinned      string
	Budget      string
	Unit        string
	StatusLabel string
}

func ToBatchedListingQualityBundleView(item *BatchedListingQualityBundle) *BatchedListingQualityBundleView {
	return &BatchedListingQualityBundleView{
		Code:        text.Truncate(item.Code, 80),
		LabelText:   item.Label,
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Unit:        item.Unit,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedListingQualityBundleViews(items []*BatchedListingQualityBundle) []*BatchedListingQualityBundleView {
	views := []*BatchedListingQualityBundleView{}
	for _, item := range items {
		views = append(views, ToBatchedListingQualityBundleView(item))
	}
	return views
}

func SumBatchedListingQualityBundleView(view *BatchedListingQualityBundleView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedBudget, nil
}

// ProbeBatchedListingQualityBundle runs the default retry policy against a probe that succeeds late.
func ProbeBatchedListingQualityBundle() int {
	policy := retry.DefaultPolicy("batched-listing-quality-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// BatchedListingQualityBundleBudgetFit counts how many amounts fit in a budget of 40257.0, in order.
func BatchedListingQualityBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40257.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

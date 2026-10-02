package proposalgroup

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalOrderProposalBatchStatus where a regional order proposal batch is in its life cycle.
type RegionalOrderProposalBatchStatus string

const (
	RegionalOrderProposalBatchStatusCreated   RegionalOrderProposalBatchStatus = "created"
	RegionalOrderProposalBatchStatusValidated RegionalOrderProposalBatchStatus = "validated"
	RegionalOrderProposalBatchStatusPublished RegionalOrderProposalBatchStatus = "published"
	RegionalOrderProposalBatchStatusRetired   RegionalOrderProposalBatchStatus = "retired"
)

// RegionalOrderProposalBatch is a regional order proposal batch. Its code is unique within a tenant.
type RegionalOrderProposalBatch struct {
	Code        string
	Label       string
	Summary     string
	Category    string
	Description string
	Visible     bool
	Attributes  map[string]string
	ExpiresAt   int
	Locale      string
	Status      RegionalOrderProposalBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalOrderProposalBatch) IsTerminal() bool {
	switch r.Status {
	case RegionalOrderProposalBatchStatusRetired:
		return true
	}
	return false
}

func (r *RegionalOrderProposalBatch) CanMoveTo(next RegionalOrderProposalBatchStatus) bool {
	switch r.Status {
	case RegionalOrderProposalBatchStatusCreated:
		switch next {
		case RegionalOrderProposalBatchStatusValidated, RegionalOrderProposalBatchStatusRetired:
			return true
		}
		return false
	case RegionalOrderProposalBatchStatusValidated:
		switch next {
		case RegionalOrderProposalBatchStatusPublished, RegionalOrderProposalBatchStatusRetired:
			return true
		}
		return false
	case RegionalOrderProposalBatchStatusPublished:
		return next == RegionalOrderProposalBatchStatusRetired
	}
	return false
}

func (r *RegionalOrderProposalBatch) MoveTo(next RegionalOrderProposalBatchStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional order proposal batch %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalOrderProposalBatch) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional order proposal batch", r.Code)
}

func (r *RegionalOrderProposalBatch) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RegionalOrderProposalBatch) MeasuredValue() float64 {
	return float64(r.ExpiresAt)
}

func (r *RegionalOrderProposalBatch) Copy() *RegionalOrderProposalBatch {
	return &RegionalOrderProposalBatch{
		Code:        r.Code,
		Label:       r.Label,
		Summary:     r.Summary,
		Category:    r.Category,
		Description: r.Description,
		Visible:     r.Visible,
		Attributes:  r.Attributes,
		ExpiresAt:   r.ExpiresAt,
		Locale:      r.Locale,
		Status:      r.Status,
	}
}

func (r *RegionalOrderProposalBatch) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRegionalOrderProposalBatch starts a regional order proposal batch in status created.
func NewRegionalOrderProposalBatch(code string, label string) *RegionalOrderProposalBatch {
	return &RegionalOrderProposalBatch{
		Code:        code,
		Label:       label,
		Summary:     "",
		Category:    "",
		Description: "",
		Visible:     false,
		Attributes:  map[string]string{},
		ExpiresAt:   0,
		Locale:      "",
		Status:      RegionalOrderProposalBatchStatusCreated,
	}
}

// RegionalOrderProposalBatchRule is a rule a regional order proposal batch must pass. Check returns its
// problems, or none.
type RegionalOrderProposalBatchRule interface {
	Check(item *RegionalOrderProposalBatch) []string
}

type RegionalOrderProposalBatchCodePrefixRule struct {
	Prefix string
}

var _ RegionalOrderProposalBatchRule = (*RegionalOrderProposalBatchCodePrefixRule)(nil)

func (r *RegionalOrderProposalBatchCodePrefixRule) Check(item *RegionalOrderProposalBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalOrderProposalBatchSummaryLengthRule struct {
	MaxLength int
}

var _ RegionalOrderProposalBatchRule = (*RegionalOrderProposalBatchSummaryLengthRule)(nil)

func (r *RegionalOrderProposalBatchSummaryLengthRule) Check(item *RegionalOrderProposalBatch) []string {
	size := len(item.Summary)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalOrderProposalBatchExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ RegionalOrderProposalBatchRule = (*RegionalOrderProposalBatchExpiresAtRangeRule)(nil)

func (r *RegionalOrderProposalBatchExpiresAtRangeRule) Check(item *RegionalOrderProposalBatch) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, r.Max))
	}
	return problems
}

// RegionalOrderProposalBatchValidator runs every rule of a regional order proposal batch.
type RegionalOrderProposalBatchValidator struct {
	Rules []RegionalOrderProposalBatchRule
}

func (r *RegionalOrderProposalBatchValidator) Validate(item *RegionalOrderProposalBatch) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalOrderProposalBatchValidator) RequireValid(item *RegionalOrderProposalBatch) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalOrderProposalBatchValidator) ValidateAll(items []*RegionalOrderProposalBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalOrderProposalBatchValidator() *RegionalOrderProposalBatchValidator {
	return &RegionalOrderProposalBatchValidator{
		Rules: []RegionalOrderProposalBatchRule{
			&RegionalOrderProposalBatchCodePrefixRule{Prefix: "REF"},
			&RegionalOrderProposalBatchSummaryLengthRule{MaxLength: 86400},
			&RegionalOrderProposalBatchExpiresAtRangeRule{Min: 255, Max: 1000},
		},
	}
}

// RegionalOrderProposalBatchView how screens and exports show a regional order proposal batch.
type RegionalOrderProposalBatchView struct {
	Code            string
	Label           string
	Summary         string
	Category        string
	DescriptionText string
	VisibleText     string
	ExpiresAt       string
	Locale          string
	StatusLabel     string
}

func ToRegionalOrderProposalBatchView(item *RegionalOrderProposalBatch) *RegionalOrderProposalBatchView {
	return &RegionalOrderProposalBatchView{
		Code:            item.Code,
		Label:           item.Label,
		Summary:         text.Truncate(item.Summary, 120),
		Category:        item.Category,
		DescriptionText: text.Truncate(item.Description, 80),
		VisibleText:     fmt.Sprintf("%v", item.Visible),
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		Locale:          item.Locale,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalOrderProposalBatchViews(items []*RegionalOrderProposalBatch) []*RegionalOrderProposalBatchView {
	views := []*RegionalOrderProposalBatchView{}
	for _, item := range items {
		views = append(views, ToRegionalOrderProposalBatchView(item))
	}
	return views
}

func SumRegionalOrderProposalBatchView(view *RegionalOrderProposalBatchView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedExpiresAt), nil
}

func RegionalOrderProposalBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeRegionalOrderProposalBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRegionalOrderProposalBatch runs the default retry policy against a probe that succeeds late.
func ProbeRegionalOrderProposalBatch() int {
	policy := retry.DefaultPolicy("regional-order-proposal-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RegionalOrderProposalBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

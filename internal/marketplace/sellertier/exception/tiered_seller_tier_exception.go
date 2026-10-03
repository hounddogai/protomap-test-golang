// Package exception holds the tiered seller tier exception records of marketplace's seller tier work, and the
// rules, stores, and calculations around them.
package exception

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredSellerTierExceptionStatus where a tiered seller tier exception is in its life cycle.
type TieredSellerTierExceptionStatus string

const (
	TieredSellerTierExceptionStatusProposed  TieredSellerTierExceptionStatus = "proposed"
	TieredSellerTierExceptionStatusApproved  TieredSellerTierExceptionStatus = "approved"
	TieredSellerTierExceptionStatusRejected  TieredSellerTierExceptionStatus = "rejected"
	TieredSellerTierExceptionStatusWithdrawn TieredSellerTierExceptionStatus = "withdrawn"
)

// TieredSellerTierException is a tiered seller tier exception. Its code is unique within a tenant.
type TieredSellerTierException struct {
	Code     string
	Title    string
	Sequence int
	Minimum  float64
	Pinned   bool
	Ratio    float64
	Summary  string
	Capacity int
	Status   TieredSellerTierExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tste *TieredSellerTierException) IsTerminal() bool {
	switch tste.Status {
	case TieredSellerTierExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (tste *TieredSellerTierException) CanMoveTo(next TieredSellerTierExceptionStatus) bool {
	switch tste.Status {
	case TieredSellerTierExceptionStatusProposed:
		return next == TieredSellerTierExceptionStatusRejected
	case TieredSellerTierExceptionStatusApproved:
		return next == TieredSellerTierExceptionStatusRejected
	case TieredSellerTierExceptionStatusRejected:
		return next == TieredSellerTierExceptionStatusWithdrawn
	}
	return false
}

func (tste *TieredSellerTierException) MoveTo(next TieredSellerTierExceptionStatus) error {
	if !tste.CanMoveTo(next) {
		return fmt.Errorf("tiered seller tier exception %v cannot move from %v to %v", tste.Code, tste.Status, next)
	}
	tste.Status = next
	return nil
}

func (tste *TieredSellerTierException) Label() string {
	return fmt.Sprintf("%v (%v)", tste.Code, tste.Title)
}

func (tste *TieredSellerTierException) NetTotal() float64 {
	return math.Round((float64(tste.Sequence)+tste.Ratio)*100) / 100
}

func (tste *TieredSellerTierException) Copy() *TieredSellerTierException {
	return &TieredSellerTierException{
		Code:     tste.Code,
		Title:    tste.Title,
		Sequence: tste.Sequence,
		Minimum:  tste.Minimum,
		Pinned:   tste.Pinned,
		Ratio:    tste.Ratio,
		Summary:  tste.Summary,
		Capacity: tste.Capacity,
		Status:   tste.Status,
	}
}

func (tste *TieredSellerTierException) GroupKey() string {
	return text.Normalize(tste.Title)
}

// NewTieredSellerTierException starts a tiered seller tier exception in status proposed.
func NewTieredSellerTierException(code string, title string) *TieredSellerTierException {
	return &TieredSellerTierException{
		Code:     code,
		Title:    title,
		Sequence: 0,
		Minimum:  0.0,
		Pinned:   false,
		Ratio:    0.0,
		Summary:  "",
		Capacity: 0,
		Status:   TieredSellerTierExceptionStatusProposed,
	}
}

// TieredSellerTierExceptionRule is a rule a tiered seller tier exception must pass. Check returns its
// problems, or none.
type TieredSellerTierExceptionRule interface {
	Check(item *TieredSellerTierException) []string
}

type TieredSellerTierExceptionPinnedGuardRule struct {
	Limit int
}

var _ TieredSellerTierExceptionRule = (*TieredSellerTierExceptionPinnedGuardRule)(nil)

func (tstepgr *TieredSellerTierExceptionPinnedGuardRule) Check(item *TieredSellerTierException) []string {
	if item.Pinned && item.Sequence > tstepgr.Limit {
		return []string{fmt.Sprintf("sequence %v exceeds %v while pinned", item.Sequence, tstepgr.Limit)}
	}
	return []string{}
}

type TieredSellerTierExceptionRequiredSummaryRule struct {
	Message string
}

var _ TieredSellerTierExceptionRule = (*TieredSellerTierExceptionRequiredSummaryRule)(nil)

func (tstersr *TieredSellerTierExceptionRequiredSummaryRule) Check(item *TieredSellerTierException) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{tstersr.Message}
	}
	return []string{}
}

type TieredSellerTierExceptionSummaryLengthRule struct {
	MaxLength int
}

var _ TieredSellerTierExceptionRule = (*TieredSellerTierExceptionSummaryLengthRule)(nil)

func (tsteslr *TieredSellerTierExceptionSummaryLengthRule) Check(item *TieredSellerTierException) []string {
	size := len(item.Summary)
	if size > tsteslr.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, tsteslr.MaxLength)}
	}
	return []string{}
}

type TieredSellerTierExceptionRatioRangeRule struct {
	Min float64
	Max float64
}

var _ TieredSellerTierExceptionRule = (*TieredSellerTierExceptionRatioRangeRule)(nil)

func (tsterrr *TieredSellerTierExceptionRatioRangeRule) Check(item *TieredSellerTierException) []string {
	value := item.Ratio
	problems := []string{}
	if value < tsterrr.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, tsterrr.Min))
	}
	if value > tsterrr.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, tsterrr.Max))
	}
	return problems
}

type TieredSellerTierExceptionCodeLengthRule struct {
	MaxLength int
}

var _ TieredSellerTierExceptionRule = (*TieredSellerTierExceptionCodeLengthRule)(nil)

func (tsteclr *TieredSellerTierExceptionCodeLengthRule) Check(item *TieredSellerTierException) []string {
	size := len(item.Code)
	if size > tsteclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tsteclr.MaxLength)}
	}
	return []string{}
}

// TieredSellerTierExceptionValidator runs every rule of a tiered seller tier exception.
type TieredSellerTierExceptionValidator struct {
	Rules []TieredSellerTierExceptionRule
}

func (tstev *TieredSellerTierExceptionValidator) Validate(item *TieredSellerTierException) []string {
	problems := []string{}
	for _, rule := range tstev.Rules {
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

func (tstev *TieredSellerTierExceptionValidator) RequireValid(item *TieredSellerTierException) error {
	problems := tstev.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tstev *TieredSellerTierExceptionValidator) ValidateAll(items []*TieredSellerTierException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tstev.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredSellerTierExceptionValidator() *TieredSellerTierExceptionValidator {
	return &TieredSellerTierExceptionValidator{
		Rules: []TieredSellerTierExceptionRule{
			&TieredSellerTierExceptionPinnedGuardRule{Limit: 120},
			&TieredSellerTierExceptionRequiredSummaryRule{Message: "tiered seller tier exception needs a value"},
			&TieredSellerTierExceptionSummaryLengthRule{MaxLength: 255},
			&TieredSellerTierExceptionRatioRangeRule{Min: 3.7, Max: 1955.6},
			&TieredSellerTierExceptionCodeLengthRule{MaxLength: 80},
		},
	}
}

// TieredSellerTierExceptionView how screens and exports show a tiered seller tier exception.
type TieredSellerTierExceptionView struct {
	CodeText     string
	TitleText    string
	Sequence     string
	Minimum      string
	PinnedText   string
	RatioText    string
	Summary      string
	CapacityText string
	StatusLabel  string
}

func ToTieredSellerTierExceptionView(item *TieredSellerTierException) *TieredSellerTierExceptionView {
	return &TieredSellerTierExceptionView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		Sequence:     strconv.Itoa(item.Sequence),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Summary:      item.Summary,
		CapacityText: strconv.Itoa(item.Capacity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTieredSellerTierExceptionViews(items []*TieredSellerTierException) []*TieredSellerTierExceptionView {
	views := []*TieredSellerTierExceptionView{}
	for _, item := range items {
		views = append(views, ToTieredSellerTierExceptionView(item))
	}
	return views
}

func SumTieredSellerTierExceptionView(view *TieredSellerTierExceptionView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedSequence) + parsedMinimum + parsedRatio, nil
}

func TieredSellerTierExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func TieredSellerTierExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeTieredSellerTierExceptionCode puts a tiered seller tier exception code in its canonical TSTE-
// form.
func NormalizeTieredSellerTierExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TSTE-") {
		return clean
	}
	return fmt.Sprintf("TSTE-%v", strings.ReplaceAll(clean, " ", "-"))
}

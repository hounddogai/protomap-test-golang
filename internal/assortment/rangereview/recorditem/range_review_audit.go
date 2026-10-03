package recorditem

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewAuditStatus where a range review audit is in its life cycle.
type RangeReviewAuditStatus string

const (
	RangeReviewAuditStatusPlanned    RangeReviewAuditStatus = "planned"
	RangeReviewAuditStatusScheduled  RangeReviewAuditStatus = "scheduled"
	RangeReviewAuditStatusInProgress RangeReviewAuditStatus = "in_progress"
	RangeReviewAuditStatusCompleted  RangeReviewAuditStatus = "completed"
	RangeReviewAuditStatusCancelled  RangeReviewAuditStatus = "cancelled"
)

// RangeReviewAudit is a range review audit as the range review team keeps it.
type RangeReviewAudit struct {
	Code         string
	Name         string
	Attributes   map[string]string
	Version      int
	Source       string
	Timezone     string
	ReorderPoint int
	Pinned       bool
	ExternalRef  string
	Priority     int
	DiscountRate float64
	Status       RangeReviewAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewAudit) IsTerminal() bool {
	switch r.Status {
	case RangeReviewAuditStatusCancelled:
		return true
	}
	return false
}

func (r *RangeReviewAudit) CanMoveTo(next RangeReviewAuditStatus) bool {
	switch r.Status {
	case RangeReviewAuditStatusPlanned:
		switch next {
		case RangeReviewAuditStatusCancelled:
			return true
		}
		return false
	case RangeReviewAuditStatusScheduled:
		switch next {
		case RangeReviewAuditStatusInProgress, RangeReviewAuditStatusCancelled:
			return true
		}
		return false
	case RangeReviewAuditStatusInProgress:
		switch next {
		case RangeReviewAuditStatusCompleted, RangeReviewAuditStatusCancelled:
			return true
		}
		return false
	case RangeReviewAuditStatusCompleted:
		return next == RangeReviewAuditStatusCancelled
	}
	return false
}

func (r *RangeReviewAudit) MoveTo(next RangeReviewAuditStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review audit %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RangeReviewAudit) Label() string {
	return fmt.Sprintf("%v %v", "range review audit", r.Code)
}

func (r *RangeReviewAudit) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RangeReviewAudit) WeightedLoad() float64 {
	return math.Round(float64(r.Version)*float64(r.ReorderPoint)*100) / 100
}

func (r *RangeReviewAudit) Copy() *RangeReviewAudit {
	return &RangeReviewAudit{
		Code:         r.Code,
		Name:         r.Name,
		Attributes:   r.Attributes,
		Version:      r.Version,
		Source:       r.Source,
		Timezone:     r.Timezone,
		ReorderPoint: r.ReorderPoint,
		Pinned:       r.Pinned,
		ExternalRef:  r.ExternalRef,
		Priority:     r.Priority,
		DiscountRate: r.DiscountRate,
		Status:       r.Status,
	}
}

func (r *RangeReviewAudit) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRangeReviewAudit starts a range review audit in status planned.
func NewRangeReviewAudit(code string, name string) *RangeReviewAudit {
	return &RangeReviewAudit{
		Code:         code,
		Name:         name,
		Attributes:   map[string]string{},
		Version:      0,
		Source:       "",
		Timezone:     "",
		ReorderPoint: 0,
		Pinned:       false,
		ExternalRef:  "",
		Priority:     0,
		DiscountRate: 0.0,
		Status:       RangeReviewAuditStatusPlanned,
	}
}

// RangeReviewAuditRule is a rule a range review audit must pass. Check returns its problems, or none.
type RangeReviewAuditRule interface {
	Check(item *RangeReviewAudit) []string
}

type RangeReviewAuditCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewAuditRule = (*RangeReviewAuditCodeLengthRule)(nil)

func (r *RangeReviewAuditCodeLengthRule) Check(item *RangeReviewAudit) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewAuditCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewAuditRule = (*RangeReviewAuditCodePrefixRule)(nil)

func (r *RangeReviewAuditCodePrefixRule) Check(item *RangeReviewAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewAuditRequiredSourceRule struct {
	Message string
}

var _ RangeReviewAuditRule = (*RangeReviewAuditRequiredSourceRule)(nil)

func (r *RangeReviewAuditRequiredSourceRule) Check(item *RangeReviewAudit) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewAuditRequiredNameRule struct {
	Message string
}

var _ RangeReviewAuditRule = (*RangeReviewAuditRequiredNameRule)(nil)

func (r *RangeReviewAuditRequiredNameRule) Check(item *RangeReviewAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewAuditPinnedGuardRule struct {
	Limit int
}

var _ RangeReviewAuditRule = (*RangeReviewAuditPinnedGuardRule)(nil)

func (r *RangeReviewAuditPinnedGuardRule) Check(item *RangeReviewAudit) []string {
	if item.Pinned && item.Version > r.Limit {
		return []string{fmt.Sprintf("version %v exceeds %v while pinned", item.Version, r.Limit)}
	}
	return []string{}
}

type RangeReviewAuditRequiredCodeRule struct {
	Message string
}

var _ RangeReviewAuditRule = (*RangeReviewAuditRequiredCodeRule)(nil)

func (r *RangeReviewAuditRequiredCodeRule) Check(item *RangeReviewAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewAuditValidator runs every rule of a range review audit.
type RangeReviewAuditValidator struct {
	Rules []RangeReviewAuditRule
}

func (r *RangeReviewAuditValidator) Validate(item *RangeReviewAudit) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewAuditValidator) RequireValid(item *RangeReviewAudit) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewAuditValidator) ValidateAll(items []*RangeReviewAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewAuditValidator() *RangeReviewAuditValidator {
	return &RangeReviewAuditValidator{
		Rules: []RangeReviewAuditRule{
			&RangeReviewAuditCodeLengthRule{MaxLength: 255},
			&RangeReviewAuditCodePrefixRule{Prefix: "ACM"},
			&RangeReviewAuditRequiredSourceRule{Message: "range review audit needs a value"},
			&RangeReviewAuditRequiredNameRule{Message: "range review audit needs this field"},
			&RangeReviewAuditPinnedGuardRule{Limit: 86400},
			&RangeReviewAuditRequiredCodeRule{Message: "range review audit needs this field"},
		},
	}
}

// RangeReviewAuditView how screens and exports show a range review audit.
type RangeReviewAuditView struct {
	Code            string
	Name            string
	Version         string
	Source          string
	TimezoneText    string
	ReorderPoint    string
	Pinned          string
	ExternalRefText string
	Priority        string
	DiscountRate    string
	StatusLabel     string
}

func ToRangeReviewAuditView(item *RangeReviewAudit) *RangeReviewAuditView {
	return &RangeReviewAuditView{
		Code:            text.Truncate(item.Code, 120),
		Name:            text.Truncate(item.Name, 64),
		Version:         strconv.Itoa(item.Version),
		Source:          text.Truncate(item.Source, 64),
		TimezoneText:    item.Timezone,
		ReorderPoint:    strconv.Itoa(item.ReorderPoint),
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		ExternalRefText: item.ExternalRef,
		Priority:        strconv.Itoa(item.Priority),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewAuditViews(items []*RangeReviewAudit) []*RangeReviewAuditView {
	views := []*RangeReviewAuditView{}
	for _, item := range items {
		views = append(views, ToRangeReviewAuditView(item))
	}
	return views
}

func SumRangeReviewAuditView(view *RangeReviewAuditView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedVersion) + float64(parsedReorderPoint) + float64(parsedPriority), nil
}

// ClassifyRangeReviewAudit names the band a range review audit score falls in.
func ClassifyRangeReviewAudit(score float64) string {
	if score < 26.1 {
		return "medium"
	}
	if score < 54.6 {
		return "ok"
	}
	if score < 90.8 {
		return "elevated"
	}
	return "high"
}

func RangeReviewAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

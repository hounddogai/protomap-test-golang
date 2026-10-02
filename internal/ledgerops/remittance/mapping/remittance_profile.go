package mapping

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceProfileStatus where a remittance profile is in its life cycle.
type RemittanceProfileStatus string

const (
	RemittanceProfileStatusDraft     RemittanceProfileStatus = "draft"
	RemittanceProfileStatusPending   RemittanceProfileStatus = "pending"
	RemittanceProfileStatusActive    RemittanceProfileStatus = "active"
	RemittanceProfileStatusSuspended RemittanceProfileStatus = "suspended"
	RemittanceProfileStatusClosed    RemittanceProfileStatus = "closed"
)

// RemittanceProfile is a remittance profile. Its code is unique within a tenant.
type RemittanceProfile struct {
	Code      string
	Title     string
	Archived  bool
	Limit     int
	Checksum  string
	UpdatedAt int
	Category  string
	Revision  int
	Tags      []string
	ListPrice float64
	Status    RemittanceProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceProfile) IsTerminal() bool {
	switch r.Status {
	case RemittanceProfileStatusClosed:
		return true
	}
	return false
}

func (r *RemittanceProfile) CanMoveTo(next RemittanceProfileStatus) bool {
	switch r.Status {
	case RemittanceProfileStatusDraft:
		switch next {
		case RemittanceProfileStatusSuspended, RemittanceProfileStatusClosed:
			return true
		}
		return false
	case RemittanceProfileStatusPending:
		switch next {
		case RemittanceProfileStatusClosed:
			return true
		}
		return false
	case RemittanceProfileStatusActive:
		switch next {
		case RemittanceProfileStatusSuspended, RemittanceProfileStatusClosed:
			return true
		}
		return false
	case RemittanceProfileStatusSuspended:
		return next == RemittanceProfileStatusClosed
	}
	return false
}

func (r *RemittanceProfile) MoveTo(next RemittanceProfileStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance profile %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	r.Revision += 1
	return nil
}

func (r *RemittanceProfile) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RemittanceProfile) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RemittanceProfile) ProjectedTotal() float64 {
	return math.Round((float64(r.Revision)-float64(r.Limit))*100) / 100
}

func (r *RemittanceProfile) Copy() *RemittanceProfile {
	return &RemittanceProfile{
		Code:      r.Code,
		Title:     r.Title,
		Archived:  r.Archived,
		Limit:     r.Limit,
		Checksum:  r.Checksum,
		UpdatedAt: r.UpdatedAt,
		Category:  r.Category,
		Revision:  r.Revision,
		Tags:      r.Tags,
		ListPrice: r.ListPrice,
		Status:    r.Status,
	}
}

func (r *RemittanceProfile) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRemittanceProfile starts a remittance profile in status draft.
func NewRemittanceProfile(code string, title string) *RemittanceProfile {
	return &RemittanceProfile{
		Code:      code,
		Title:     title,
		Archived:  false,
		Limit:     0,
		Checksum:  "",
		UpdatedAt: 0,
		Category:  "",
		Revision:  0,
		Tags:      []string{},
		ListPrice: 0.0,
		Status:    RemittanceProfileStatusDraft,
	}
}

// RemittanceProfileRule is a rule a remittance profile must pass. Check returns its problems, or none.
type RemittanceProfileRule interface {
	Check(item *RemittanceProfile) []string
}

type RemittanceProfileTitleLengthRule struct {
	MaxLength int
}

var _ RemittanceProfileRule = (*RemittanceProfileTitleLengthRule)(nil)

func (r *RemittanceProfileTitleLengthRule) Check(item *RemittanceProfile) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceProfileRequiredCodeRule struct {
	Message string
}

var _ RemittanceProfileRule = (*RemittanceProfileRequiredCodeRule)(nil)

func (r *RemittanceProfileRequiredCodeRule) Check(item *RemittanceProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceProfileArchivedGuardRule struct {
	Limit int
}

var _ RemittanceProfileRule = (*RemittanceProfileArchivedGuardRule)(nil)

func (r *RemittanceProfileArchivedGuardRule) Check(item *RemittanceProfile) []string {
	if item.Archived && item.Limit > r.Limit {
		return []string{fmt.Sprintf("limit %v exceeds %v while archived", item.Limit, r.Limit)}
	}
	return []string{}
}

type RemittanceProfileCodePrefixRule struct {
	Prefix string
}

var _ RemittanceProfileRule = (*RemittanceProfileCodePrefixRule)(nil)

func (r *RemittanceProfileCodePrefixRule) Check(item *RemittanceProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RemittanceProfileRevisionRangeRule struct {
	Min int
	Max int
}

var _ RemittanceProfileRule = (*RemittanceProfileRevisionRangeRule)(nil)

func (r *RemittanceProfileRevisionRangeRule) Check(item *RemittanceProfile) []string {
	value := item.Revision
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, r.Max))
	}
	return problems
}

type RemittanceProfileUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RemittanceProfileRule = (*RemittanceProfileUpdatedAtRangeRule)(nil)

func (r *RemittanceProfileUpdatedAtRangeRule) Check(item *RemittanceProfile) []string {
	value := item.UpdatedAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RemittanceProfileValidator runs every rule of a remittance profile.
type RemittanceProfileValidator struct {
	Rules []RemittanceProfileRule
}

func (r *RemittanceProfileValidator) Validate(item *RemittanceProfile) []string {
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

func (r *RemittanceProfileValidator) RequireValid(item *RemittanceProfile) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceProfileValidator) ValidateAll(items []*RemittanceProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceProfileValidator() *RemittanceProfileValidator {
	return &RemittanceProfileValidator{
		Rules: []RemittanceProfileRule{
			&RemittanceProfileTitleLengthRule{MaxLength: 1000},
			&RemittanceProfileRequiredCodeRule{Message: "remittance profile needs a value"},
			&RemittanceProfileArchivedGuardRule{Limit: 64},
			&RemittanceProfileCodePrefixRule{Prefix: "X"},
			&RemittanceProfileRevisionRangeRule{Min: 255, Max: 1000},
			&RemittanceProfileUpdatedAtRangeRule{Min: 16, Max: 86400},
		},
	}
}

// RemittanceProfileStep is one step of the remittance profile calculation.
type RemittanceProfileStep interface {
	Describe() string
	Adjust(item *RemittanceProfile, value float64) float64
}

type MinimumRemittanceProfileAdjuster struct {
	Minimum float64
}

var _ RemittanceProfileStep = (*MinimumRemittanceProfileAdjuster)(nil)

func (m *MinimumRemittanceProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceProfileAdjuster) Adjust(item *RemittanceProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryRemittanceProfileAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceProfileStep = (*CategoryRemittanceProfileAdjuster)(nil)

func (c *CategoryRemittanceProfileAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryRemittanceProfileAdjuster) Adjust(item *RemittanceProfile, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRemittanceProfileAdjuster struct {
	Percent float64
}

var _ RemittanceProfileStep = (*PercentRemittanceProfileAdjuster)(nil)

func (p *PercentRemittanceProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceProfileAdjuster) Adjust(item *RemittanceProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RemittanceProfileRevisionOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceProfileStep = (*RemittanceProfileRevisionOffsetAdjuster)(nil)

func (r *RemittanceProfileRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", r.Weight)
}

func (r *RemittanceProfileRevisionOffsetAdjuster) Adjust(item *RemittanceProfile, value float64) float64 {
	return value + float64(item.Revision)*r.Weight
}

type CapRemittanceProfileAdjuster struct {
	Cap float64
}

var _ RemittanceProfileStep = (*CapRemittanceProfileAdjuster)(nil)

func (c *CapRemittanceProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceProfileAdjuster) Adjust(item *RemittanceProfile, value float64) float64 {
	return min(value, c.Cap)
}

// RemittanceProfileEngine runs the remittance profile steps in order and keeps a trace of each.
type RemittanceProfileEngine struct {
	Steps   []RemittanceProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceProfileEngine) Evaluate(item *RemittanceProfile) float64 {
	current := item.ProjectedTotal()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RemittanceProfileEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceProfileEngine) EvaluateAll(items []*RemittanceProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRemittanceProfileEngine() *RemittanceProfileEngine {
	return &RemittanceProfileEngine{
		Steps: []RemittanceProfileStep{
			&MinimumRemittanceProfileAdjuster{Minimum: 7.1},
			&CategoryRemittanceProfileAdjuster{Factors: map[string]float64{"west": 1.35, "south": 0.8}},
			&PercentRemittanceProfileAdjuster{Percent: -12.9},
			&RemittanceProfileRevisionOffsetAdjuster{Weight: 0.21},
			&CapRemittanceProfileAdjuster{Cap: 8292.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 9372.5,
	}
}

// RemittanceProfileView how screens and exports show a remittance profile.
type RemittanceProfileView struct {
	Code          string
	Title         string
	ArchivedText  string
	Limit         string
	Checksum      string
	UpdatedAtText string
	Category      string
	Revision      string
	ListPrice     string
	StatusLabel   string
}

func ToRemittanceProfileView(item *RemittanceProfile) *RemittanceProfileView {
	return &RemittanceProfileView{
		Code:          text.Truncate(item.Code, 120),
		Title:         item.Title,
		ArchivedText:  fmt.Sprintf("%v", item.Archived),
		Limit:         strconv.Itoa(item.Limit),
		Checksum:      item.Checksum,
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Category:      text.Truncate(item.Category, 120),
		Revision:      strconv.Itoa(item.Revision),
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceProfileViews(items []*RemittanceProfile) []*RemittanceProfileView {
	views := []*RemittanceProfileView{}
	for _, item := range items {
		views = append(views, ToRemittanceProfileView(item))
	}
	return views
}

func SumRemittanceProfileView(view *RemittanceProfileView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedLimit) + float64(parsedUpdatedAt) + float64(parsedRevision), nil
}

func RemittanceProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeRemittanceProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RemittanceProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeRemittanceProfile runs the default retry policy against a probe that succeeds late.
func ProbeRemittanceProfile() int {
	policy := retry.DefaultPolicy("remittance-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

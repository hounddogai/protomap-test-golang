package rollup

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

// StylistAuditStatus where a stylist audit is in its life cycle.
type StylistAuditStatus string

const (
	StylistAuditStatusProposed  StylistAuditStatus = "proposed"
	StylistAuditStatusApproved  StylistAuditStatus = "approved"
	StylistAuditStatusRejected  StylistAuditStatus = "rejected"
	StylistAuditStatusWithdrawn StylistAuditStatus = "withdrawn"
)

// StylistAudit is one stylist audit, with what the planners need to act on it.
type StylistAudit struct {
	Code       string
	Name       string
	MarginRate float64
	Approved   bool
	Capacity   int
	UpdatedAt  int
	Currency   string
	Summary    string
	CreatedAt  int
	Aisle      string
	Status     StylistAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistAudit) IsTerminal() bool {
	switch s.Status {
	case StylistAuditStatusWithdrawn:
		return true
	}
	return false
}

func (s *StylistAudit) CanMoveTo(next StylistAuditStatus) bool {
	switch s.Status {
	case StylistAuditStatusProposed:
		switch next {
		case StylistAuditStatusApproved:
			return true
		}
		return false
	case StylistAuditStatusApproved:
		switch next {
		case StylistAuditStatusWithdrawn:
			return true
		}
		return false
	case StylistAuditStatusRejected:
		return next == StylistAuditStatusWithdrawn
	}
	return false
}

func (s *StylistAudit) MoveTo(next StylistAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *StylistAudit) Label() string {
	return fmt.Sprintf("%v %v", "stylist audit", s.Code)
}

func (s *StylistAudit) AdjustedExposure() float64 {
	return math.Round((float64(s.UpdatedAt)+float64(s.Capacity))*100) / 100
}

func (s *StylistAudit) Copy() *StylistAudit {
	return &StylistAudit{
		Code:       s.Code,
		Name:       s.Name,
		MarginRate: s.MarginRate,
		Approved:   s.Approved,
		Capacity:   s.Capacity,
		UpdatedAt:  s.UpdatedAt,
		Currency:   s.Currency,
		Summary:    s.Summary,
		CreatedAt:  s.CreatedAt,
		Aisle:      s.Aisle,
		Status:     s.Status,
	}
}

func (s *StylistAudit) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStylistAudit starts a stylist audit in status proposed.
func NewStylistAudit(code string, name string) *StylistAudit {
	return &StylistAudit{
		Code:       code,
		Name:       name,
		MarginRate: 0.0,
		Approved:   false,
		Capacity:   0,
		UpdatedAt:  0,
		Currency:   "",
		Summary:    "",
		CreatedAt:  0,
		Aisle:      "",
		Status:     StylistAuditStatusProposed,
	}
}

// StylistAuditView how screens and exports show a stylist audit.
type StylistAuditView struct {
	Code          string
	Name          string
	MarginRate    string
	ApprovedText  string
	Capacity      string
	UpdatedAtText string
	CurrencyText  string
	Summary       string
	CreatedAt     string
	AisleText     string
	StatusLabel   string
}

func ToStylistAuditView(item *StylistAudit) *StylistAuditView {
	return &StylistAuditView{
		Code:          text.Truncate(item.Code, 40),
		Name:          text.Truncate(item.Name, 120),
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ApprovedText:  fmt.Sprintf("%v", item.Approved),
		Capacity:      strconv.Itoa(item.Capacity),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		CurrencyText:  text.Truncate(item.Currency, 80),
		Summary:       text.Truncate(item.Summary, 40),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		AisleText:     item.Aisle,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToStylistAuditViews(items []*StylistAudit) []*StylistAuditView {
	views := []*StylistAuditView{}
	for _, item := range items {
		views = append(views, ToStylistAuditView(item))
	}
	return views
}

func SumStylistAuditView(view *StylistAuditView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedMarginRate + float64(parsedCapacity) + float64(parsedUpdatedAt), nil
}

func MergeStylistAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeStylistAudit runs the default retry policy against a probe that succeeds late.
func ProbeStylistAudit() int {
	policy := retry.DefaultPolicy("stylist-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func StylistAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// StylistAuditBudgetFit counts how many amounts fit in a budget of 64414.0, in order.
func StylistAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64414.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

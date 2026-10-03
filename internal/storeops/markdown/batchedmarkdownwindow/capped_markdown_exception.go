package batchedmarkdownwindow

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedMarkdownExceptionStatus where a capped markdown exception is in its life cycle.
type CappedMarkdownExceptionStatus string

const (
	CappedMarkdownExceptionStatusRequested CappedMarkdownExceptionStatus = "requested"
	CappedMarkdownExceptionStatusGranted   CappedMarkdownExceptionStatus = "granted"
	CappedMarkdownExceptionStatusRevoked   CappedMarkdownExceptionStatus = "revoked"
	CappedMarkdownExceptionStatusExpired   CappedMarkdownExceptionStatus = "expired"
)

// CappedMarkdownException is one capped markdown exception, with what the planners need to act on it.
type CappedMarkdownException struct {
	Code       string
	Label      string
	Attributes map[string]string
	GraceDays  int
	TaxCode    string
	StartsAt   int
	Notes      string
	Locale     string
	Attempts   int
	FloorValue float64
	StoreID    string
	Status     CappedMarkdownExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedMarkdownException) IsTerminal() bool {
	switch c.Status {
	case CappedMarkdownExceptionStatusExpired:
		return true
	}
	return false
}

func (c *CappedMarkdownException) CanMoveTo(next CappedMarkdownExceptionStatus) bool {
	switch c.Status {
	case CappedMarkdownExceptionStatusRequested:
		switch next {
		case CappedMarkdownExceptionStatusRevoked:
			return true
		}
		return false
	case CappedMarkdownExceptionStatusGranted:
		return next == CappedMarkdownExceptionStatusExpired
	case CappedMarkdownExceptionStatusRevoked:
		switch next {
		case CappedMarkdownExceptionStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CappedMarkdownException) MoveTo(next CappedMarkdownExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped markdown exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CappedMarkdownException) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CappedMarkdownException) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CappedMarkdownException) ProjectedValue() float64 {
	return math.Round(float64(c.GraceDays)*float64(c.StartsAt)*100) / 100
}

func (c *CappedMarkdownException) Copy() *CappedMarkdownException {
	return &CappedMarkdownException{
		Code:       c.Code,
		Label:      c.Label,
		Attributes: c.Attributes,
		GraceDays:  c.GraceDays,
		TaxCode:    c.TaxCode,
		StartsAt:   c.StartsAt,
		Notes:      c.Notes,
		Locale:     c.Locale,
		Attempts:   c.Attempts,
		FloorValue: c.FloorValue,
		StoreID:    c.StoreID,
		Status:     c.Status,
	}
}

func (c *CappedMarkdownException) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCappedMarkdownException starts a capped markdown exception in status requested.
func NewCappedMarkdownException(code string, label string) *CappedMarkdownException {
	return &CappedMarkdownException{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		GraceDays:  0,
		TaxCode:    "",
		StartsAt:   0,
		Notes:      "",
		Locale:     "",
		Attempts:   0,
		FloorValue: 0.0,
		StoreID:    "",
		Status:     CappedMarkdownExceptionStatusRequested,
	}
}

// CappedMarkdownExceptionView how screens and exports show a capped markdown exception.
type CappedMarkdownExceptionView struct {
	Code           string
	Label          string
	GraceDaysText  string
	TaxCode        string
	StartsAt       string
	Notes          string
	LocaleText     string
	AttemptsText   string
	FloorValueText string
	StoreID        string
	StatusLabel    string
}

func ToCappedMarkdownExceptionView(item *CappedMarkdownException) *CappedMarkdownExceptionView {
	return &CappedMarkdownExceptionView{
		Code:           item.Code,
		Label:          item.Label,
		GraceDaysText:  strconv.Itoa(item.GraceDays),
		TaxCode:        item.TaxCode,
		StartsAt:       strconv.Itoa(item.StartsAt),
		Notes:          text.Truncate(item.Notes, 40),
		LocaleText:     item.Locale,
		AttemptsText:   strconv.Itoa(item.Attempts),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StoreID:        item.StoreID,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCappedMarkdownExceptionViews(items []*CappedMarkdownException) []*CappedMarkdownExceptionView {
	views := []*CappedMarkdownExceptionView{}
	for _, item := range items {
		views = append(views, ToCappedMarkdownExceptionView(item))
	}
	return views
}

func SumCappedMarkdownExceptionView(view *CappedMarkdownExceptionView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedStartsAt) + float64(parsedAttempts), nil
}

// CappedMarkdownExceptionBudgetFit counts how many amounts fit in a budget of 1662.0, in order.
func CappedMarkdownExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1662.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedMarkdownExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ProbeCappedMarkdownException runs the default retry policy against a probe that succeeds late.
func ProbeCappedMarkdownException() int {
	policy := retry.DefaultPolicy("capped-markdown-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

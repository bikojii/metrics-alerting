package monitor

import (
	"errors"
	"math"
	"regexp"
	"time"
)

const BatchLimit = 256

var (
	ErrInvalid  = errors.New("invalid monitoring input")
	ErrConflict = errors.New("rule already exists")
	identifier  = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_.-]{0,63}$")
)

type Sample struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

type Batch struct {
	Source     string    `json:"source"`
	ObservedAt time.Time `json:"observed_at"`
	Samples    []Sample  `json:"samples"`
}

type Point struct {
	ObservedAt time.Time `json:"observed_at"`
	Value      float64   `json:"value"`
}

type Series struct {
	Source string `json:"source"`
	Name   string `json:"name"`
	Latest Point  `json:"latest"`
}

func ValidIdentifier(value string) bool { return identifier.MatchString(value) }

func (b Batch) Validate(now time.Time) error {
	if !ValidIdentifier(b.Source) || b.ObservedAt.IsZero() || b.ObservedAt.After(now.Add(time.Minute)) ||
		len(b.Samples) == 0 || len(b.Samples) > BatchLimit {
		return ErrInvalid
	}

	names := make(map[string]bool, len(b.Samples))
	for _, sample := range b.Samples {
		if !ValidIdentifier(sample.Name) || names[sample.Name] || math.IsNaN(sample.Value) || math.IsInf(sample.Value, 0) {
			return ErrInvalid
		}
		names[sample.Name] = true
	}
	return nil
}

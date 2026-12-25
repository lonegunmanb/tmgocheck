package test_no_long_sleep

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

// DefaultThreshold is the minimum constant sleep duration reported by default.
const DefaultThreshold = 250 * time.Millisecond

// Config controls the minimum constant sleep duration reported in tests.
type Config struct {
	// Threshold is the minimum compile-time constant time.Sleep duration that
	// is reported. Zero selects DefaultThreshold.
	Threshold time.Duration `json:"threshold,omitempty"`
}

// Validate reports whether the configuration is well formed.
func (c Config) Validate() error {
	if c.Threshold < 0 {
		return fmt.Errorf("test_no_long_sleep: invalid configuration: threshold must not be negative: %s", c.Threshold)
	}

	return nil
}

func (c Config) effectiveThreshold() time.Duration {
	if c.Threshold <= 0 {
		return DefaultThreshold
	}

	return c.Threshold
}

// UnmarshalJSON accepts threshold as a Go duration string ("500ms") or as a
// numeric nanosecond value, matching both plugin YAML and JSON configurations.
func (c *Config) UnmarshalJSON(data []byte) error {
	if c == nil {
		return fmt.Errorf("test_no_long_sleep: cannot unmarshal into nil config")
	}

	var raw struct {
		Threshold json.RawMessage `json:"threshold"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return err
	}

	c.Threshold = 0
	if len(raw.Threshold) == 0 || string(raw.Threshold) == "null" {
		return nil
	}

	var text string
	if err := json.Unmarshal(raw.Threshold, &text); err == nil {
		duration, err := time.ParseDuration(text)
		if err != nil {
			return fmt.Errorf("test_no_long_sleep: invalid threshold %q: %w", text, err)
		}
		c.Threshold = duration
		return nil
	}

	var nanos int64
	if err := json.Unmarshal(raw.Threshold, &nanos); err != nil {
		return fmt.Errorf("test_no_long_sleep: threshold must be a duration string or nanoseconds: %w", err)
	}
	c.Threshold = time.Duration(nanos)

	return nil
}

package routine

import (
	"context"
	"os/exec"
	"testing"

	"github.com/rjfonseca/daneel/internal/config"
)

func TestParseScheduleToOnCalendar(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// Presets
		{name: "preset hourly", input: "hourly", expected: "hourly"},
		{name: "preset daily", input: "daily", expected: "*-*-* 06:00:00"},
		{name: "preset weekly", input: "weekly", expected: "Mon *-*-* 07:00:00"},
		{name: "preset monthly", input: "monthly", expected: "*-*-01 06:00:00"},

		// Already valid systemd OnCalendar strings
		{name: "systemd direct calendar", input: "*-*-* 00,06,12,18:00:00", expected: "*-*-* 00,06,12,18:00:00"},
		{name: "systemd range calendar", input: "Mon..Fri *-*-* 09:00:00", expected: "Mon..Fri *-*-* 09:00:00"},
		{name: "systemd date specific", input: "2026-01-01 00:00:00", expected: "2026-01-01 00:00:00"},

		// 5-field standard cron expressions
		{name: "cron every 6 hours", input: "0 */6 * * *", expected: "*-*-* 00,06,12,18:00:00"},
		{name: "cron exact time", input: "0 6 * * *", expected: "*-*-* 06:00:00"},
		{name: "cron every 30 minutes", input: "*/30 * * * *", expected: "*:00,30:00"},
		{name: "cron specific hour and minute", input: "15 10 * * *", expected: "*-*-* 10:15:00"},
		{name: "cron sunday midnight", input: "0 0 * * 0", expected: "Sun *-*-* 00:00:00"},
		{name: "cron sunday 7 midnight", input: "0 0 * * 7", expected: "Sun *-*-* 00:00:00"},
		{name: "cron weekday range", input: "30 2 * * 1-5", expected: "Mon..Fri *-*-* 02:30:00"},
		{name: "cron comma hours", input: "0 8,12,16 * * *", expected: "*-*-* 08,12,16:00:00"},
		{name: "cron every 15 minutes", input: "*/15 * * * *", expected: "*:00,15,30,45:00"},
		{name: "cron every 2 hours", input: "0 */2 * * *", expected: "*-*-* 00,02,04,06,08,10,12,14,16,18,20,22:00:00"},
		{name: "cron minute 20 not year", input: "20 8,13 * * 1-5", expected: "Mon..Fri *-*-* 08,13:20:00"},
		{name: "cron minute 25 not year", input: "25 9 * * *", expected: "*-*-* 09:25:00"},
		{name: "cron stepped hour range", input: "35 8-20/3 * * 1-5", expected: "Mon..Fri *-*-* 08,11,14,17,20:35:00"},
		{name: "cron hour range with comma minutes", input: "15,45 8-20 * * 1-5", expected: "Mon..Fri *-*-* 08,09,10,11,12,13,14,15,16,17,18,19,20:15,45:00"},
		{name: "cron staggered every 3 hours", input: "35 */3 * * *", expected: "*-*-* 00,03,06,09,12,15,18,21:35:00"},
		{name: "cron comma minutes wildcard hour", input: "15,45 * * * *", expected: "*-*-* *:15,45:00"},
		{name: "cron mixed comma range and step", input: "0 8-10,14-18/2 * * 1-5", expected: "Mon..Fri *-*-* 08,09,10,14,16,18:00:00"},

		// Fallback / edge cases
		{name: "empty string", input: "", expected: "daily"},
		{name: "whitespace padded", input: "  hourly  ", expected: "hourly"},
	}

	hasSystemdAnalyze := func() bool {
		_, err := exec.LookPath("systemd-analyze")
		return err == nil
	}()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseScheduleToOnCalendar(tt.input)
			if got != tt.expected {
				t.Errorf("ParseScheduleToOnCalendar(%q) = %q, want %q", tt.input, got, tt.expected)
			}
			if err := ValidateOnCalendar(got); err != nil {
				t.Errorf("ValidateOnCalendar(%q) failed: %v", got, err)
			}
			if hasSystemdAnalyze {
				if err := ValidateSystemdCalendar(context.Background(), got); err != nil {
					t.Errorf("systemd-analyze rejected %q (from %q): %v", got, tt.input, err)
				}
			}
		})
	}
}

func TestValidateOnCalendar_RejectsInvalidSpecs(t *testing.T) {
	invalid := []string{
		"",
		"   ",
		"20 8,13 * * 1-5",
		"Mon..Fri *-*-* 8-20:15,45:00",
		"Mon..Fri *-*-* 8-20/3:35:00",
		"*-*-* 08:20-30:00",
	}
	for _, spec := range invalid {
		if err := ValidateOnCalendar(spec); err == nil {
			t.Errorf("expected ValidateOnCalendar(%q) to fail, got nil", spec)
		}
	}

	valid := []string{
		"hourly",
		"daily",
		"2026-01-01 00:00:00",
		"*:00,30:00",
		"Mon..Fri *-*-* 08,11,14,17,20:35:00",
		"*-*-* 00,06,12,18:00:00",
	}
	for _, spec := range valid {
		if err := ValidateOnCalendar(spec); err != nil {
			t.Errorf("expected ValidateOnCalendar(%q) to pass, got %v", spec, err)
		}
	}
}

func TestAllDefaultRoutines_ValidSystemdCalendar(t *testing.T) {
	defaults := config.DefaultRoutinesConfig()
	for name, item := range defaults.Items {
		onCal := ParseScheduleToOnCalendar(item.Schedule)
		if err := ValidateSystemdCalendar(context.Background(), onCal); err != nil {
			t.Errorf("default routine %q schedule %q -> %q invalid: %v", name, item.Schedule, onCal, err)
		}
	}
}

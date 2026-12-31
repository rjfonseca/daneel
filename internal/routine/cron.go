package routine

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var reSystemdDatePrefix = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\b`)

var dayOfWeekMap = map[string]string{
	"0": "Sun",
	"1": "Mon",
	"2": "Tue",
	"3": "Wed",
	"4": "Thu",
	"5": "Fri",
	"6": "Sat",
	"7": "Sun",
}

// ParseScheduleToOnCalendar converts friendly schedule presets or standard 5-field cron
// expressions into systemd OnCalendar format.
func ParseScheduleToOnCalendar(schedule string) string {
	s := strings.TrimSpace(schedule)
	if s == "" {
		return "daily"
	}

	lower := strings.ToLower(s)
	switch lower {
	case "hourly":
		return "hourly"
	case "daily":
		return "*-*-* 06:00:00"
	case "weekly":
		return "Mon *-*-* 07:00:00"
	case "monthly":
		return "*-*-01 06:00:00"
	}

	// If already in systemd calendar format or explicit timestamp
	if strings.Contains(s, "*-*-*") || strings.Contains(s, "*:*:*") ||
		strings.Contains(s, "..") || reSystemdDatePrefix.MatchString(s) {
		return s
	}

	fields := strings.Fields(s)
	if len(fields) != 5 {
		return s
	}

	minField, hourField, domField, monthField, dowField := fields[0], fields[1], fields[2], fields[3], fields[4]

	// Handle case: */N * * * * (e.g. */30 * * * *)
	if hourField == "*" && domField == "*" && monthField == "*" && dowField == "*" && strings.HasPrefix(minField, "*/") {
		stepStr := strings.TrimPrefix(minField, "*/")
		if step, err := strconv.Atoi(stepStr); err == nil && step > 0 && step < 60 {
			var mins []string
			for m := 0; m < 60; m += step {
				mins = append(mins, fmt.Sprintf("%02d", m))
			}
			return fmt.Sprintf("*:%s:00", strings.Join(mins, ","))
		}
	}

	// Expand minutes
	minPart := expandNumberList(minField, 59)
	if minPart == "" {
		minPart = "00"
	}

	// Expand hours
	hourPart := expandNumberList(hourField, 23)
	if hourPart == "" {
		hourPart = "00"
	}

	// Resolve Day of Week
	dowPart := ""
	if dowField != "*" {
		if strings.Contains(dowField, "-") {
			parts := strings.Split(dowField, "-")
			if len(parts) == 2 {
				startDay := dayOfWeekMap[parts[0]]
				endDay := dayOfWeekMap[parts[1]]
				if startDay != "" && endDay != "" {
					dowPart = fmt.Sprintf("%s..%s ", startDay, endDay)
				}
			}
		} else if day, ok := dayOfWeekMap[dowField]; ok {
			dowPart = fmt.Sprintf("%s ", day)
		}
	}

	// Date part
	datePart := "*-*-*"
	if domField != "*" || monthField != "*" {
		mStr := monthField
		if mStr == "*" {
			mStr = "*"
		} else if m, err := strconv.Atoi(mStr); err == nil {
			mStr = fmt.Sprintf("%02d", m)
		}

		dStr := domField
		if dStr == "*" {
			dStr = "*"
		} else if d, err := strconv.Atoi(dStr); err == nil {
			dStr = fmt.Sprintf("%02d", d)
		}
		datePart = fmt.Sprintf("*-%s-%s", mStr, dStr)
	}

	return fmt.Sprintf("%s%s %s:%s:00", dowPart, datePart, hourPart, minPart)
}

func expandNumberList(field string, maxVal int) string {
	field = strings.TrimSpace(field)
	if field == "*" {
		return "*"
	}

	seen := make(map[int]bool)
	parts := strings.Split(field, ",")
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}

		step := 1
		rangeExpr := part
		if strings.Contains(part, "/") {
			slashParts := strings.SplitN(part, "/", 2)
			s, err := strconv.Atoi(strings.TrimSpace(slashParts[1]))
			if err != nil || s <= 0 {
				return field
			}
			step = s
			rangeExpr = strings.TrimSpace(slashParts[0])
		}

		var start, end int
		switch {
		case rangeExpr == "*":
			start, end = 0, maxVal
		case strings.Contains(rangeExpr, "-"):
			dashParts := strings.SplitN(rangeExpr, "-", 2)
			a, errA := strconv.Atoi(strings.TrimSpace(dashParts[0]))
			b, errB := strconv.Atoi(strings.TrimSpace(dashParts[1]))
			if errA != nil || errB != nil || a > b {
				return field
			}
			if a < 0 {
				a = 0
			}
			if b > maxVal {
				b = maxVal
			}
			start, end = a, b
		default:
			v, err := strconv.Atoi(rangeExpr)
			if err != nil {
				return field
			}
			if v < 0 || v > maxVal {
				continue
			}
			if step == 1 {
				seen[v] = true
				continue
			}
			start, end = v, maxVal
		}

		for v := start; v <= end; v += step {
			seen[v] = true
		}
	}

	if len(seen) == 0 {
		return field
	}

	nums := make([]int, 0, len(seen))
	for v := range seen {
		nums = append(nums, v)
	}
	sort.Ints(nums)

	vals := make([]string, len(nums))
	for i, v := range nums {
		vals[i] = fmt.Sprintf("%02d", v)
	}
	return strings.Join(vals, ",")
}

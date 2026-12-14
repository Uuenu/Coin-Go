package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// groupSep separates thousands. A no-break space keeps "1 234" on one line
// and has a fixed width in monospace blocks.
const groupSep = " "

// FormatAmount renders minor units for humans: "1 234", "12.50", "−250".
// Cents are shown only when non-zero.
func FormatAmount(minor int64) string {
	neg := minor < 0
	if neg {
		minor = -minor
	}
	s := groupThousands(strconv.FormatInt(minor/100, 10))
	if c := minor % 100; c != 0 {
		s += fmt.Sprintf(".%02d", c)
	}
	if neg {
		s = "−" + s
	}
	return s
}

// FormatSigned is FormatAmount with an explicit "+" for positive values.
func FormatSigned(minor int64) string {
	if minor > 0 {
		return "+" + FormatAmount(minor)
	}
	return FormatAmount(minor)
}

// DecimalString renders minor units for machines: "1234.50", "-12.00".
func DecimalString(minor int64) string {
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100)
}

func groupThousands(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	head := len(digits) % 3
	if head > 0 {
		b.WriteString(digits[:head])
	}
	for i := head; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteString(groupSep)
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

package inference

import (
	"fmt"
	"strings"
)

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

func trimSpace(s string) string { return strings.TrimSpace(s) }

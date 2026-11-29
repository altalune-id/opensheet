package web

import (
	"os"
	"strings"
	"testing"
)

// TestStylesheetDefinesNoOldTokens fails when the stylesheet source declares a color under an old shadcn token name again.
func TestStylesheetDefinesNoOldTokens(t *testing.T) {
	src, err := os.ReadFile("ui/app.tailwind.css")
	if err != nil {
		t.Fatalf("read ui/app.tailwind.css: %v", err)
	}
	for _, name := range []string{
		"accent-foreground", "background", "border", "card", "card-foreground", "chart-1", "chart-2", "chart-3", "chart-4", "chart-5",
		"destructive", "destructive-foreground", "foreground", "input", "muted", "muted-foreground",
		"popover", "popover-foreground", "primary-foreground", "ring", "secondary-foreground",
	} {
		if strings.Contains(string(src), "--color-"+name+":") {
			t.Errorf("ui/app.tailwind.css declares --color-%s; there is no token bridge, use daisyUI semantic colors", name)
		}
	}
}

func selectorDefined(sheet, selector string) bool {
	for i := 0; ; {
		j := strings.Index(sheet[i:], selector)
		if j < 0 {
			return false
		}
		end := i + j + len(selector)
		if end >= len(sheet) || !isClassByte(sheet[end]) {
			return true
		}
		i = end
	}
}

func isClassByte(c byte) bool {
	return c == '-' || c == '_' || c == '\\' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

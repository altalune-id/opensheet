package templates

import (
	"regexp"
	"strings"
	"testing"
)

var shadcnToken = regexp.MustCompile(`\b(bg|text|border|ring|outline|divide|fill|stroke|from|via|to|placeholder)-(background|foreground|card|card-foreground|popover|popover-foreground|primary-foreground|secondary-foreground|muted|muted-foreground|accent-foreground|destructive|destructive-foreground|border|input|ring|chart-[1-5])\b`)

var darkClass = regexp.MustCompile(`(^|[\s"'])dark:`)

func TestTemplates_NoShadcnTokens(t *testing.T) {
	root := repoRoot(t)
	for _, f := range classSourceFiles(t, root) {
		for line := range strings.SplitSeq(readSource(t, root, f), "\n") {
			if m := shadcnToken.FindString(line); m != "" {
				t.Errorf("%s: shadcn token %q (use a daisyUI token): %s", f, m, oneLine(line))
			}
		}
	}
}

func TestShadcnToken_AllowsDaisyNames(t *testing.T) {
	for _, s := range []string{"bg-primary", "text-primary-content", "bg-base-100", "text-base-content/70", "border-base-300"} {
		if shadcnToken.MatchString(s) {
			t.Errorf("%s is a daisyUI class but matched", s)
		}
	}
	for _, s := range []string{"text-muted-foreground", "bg-card", "border-border", "bg-destructive", "ring-ring"} {
		if !shadcnToken.MatchString(s) {
			t.Errorf("%s is a shadcn token but did not match", s)
		}
	}
}

func TestTemplates_NoDarkVariant(t *testing.T) {
	root := repoRoot(t)
	for _, f := range classSourceFiles(t, root) {
		for line := range strings.SplitSeq(readSource(t, root, f), "\n") {
			if darkClass.MatchString(line) {
				t.Errorf("%s: dark: variant (daisyUI tokens follow the theme): %s", f, oneLine(line))
			}
		}
	}
}

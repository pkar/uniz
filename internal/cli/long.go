package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Each alias uses the command's short-option parser, including its validation
// and repeat handling. Literal operands after -- are never rewritten.
var aliases = map[string]map[string]rune{
	"wc":       {"lines": 'l', "words": 'w', "bytes": 'c', "chars": 'm'},
	"pwd":      {"logical": 'L', "physical": 'P'},
	"ls":       {"all": 'a', "almost-all": 'A', "directory": 'd', "human-readable": 'h', "recursive": 'R', "reverse": 'r', "classify": 'F', "inode": 'i', "numeric-uid-gid": 'n', "width": 'w'},
	"cat":      {"number": 'n', "number-nonblank": 'b', "squeeze-blank": 's', "show-all": 'A', "show-ends": 'E', "show-tabs": 'T', "show-nonprinting": 'v'},
	"head":     {"lines": 'n', "bytes": 'c', "zero-terminated": 'z'},
	"tail":     {"lines": 'n', "bytes": 'c', "follow": 'f', "sleep-interval": 's', "zero-terminated": 'z'},
	"basename": {"multiple": 'a', "suffix": 's', "zero": 'z'},
	"dirname":  {"zero": 'z'},
	"cp":       {"no-clobber": 'n', "recursive": 'r', "update": 'u'},
	"rm":       {"recursive": 'r', "force": 'f', "dir": 'd'},
	"ln":       {"symbolic": 's', "force": 'f', "no-dereference": 'n'},
	"rmdir":    {"parents": 'p'},
	"mkdir":    {"parents": 'p', "mode": 'm', "verbose": 'v'},
	"touch":    {"no-create": 'c', "date": 'd', "reference": 'r'},
	"tee":      {"append": 'a'},
	"sort":     {"key": 'k', "field-separator": 't', "ignore-case": 'f', "ignore-leading-blanks": 'b', "numeric-sort": 'n', "human-numeric-sort": 'h', "version-sort": 'V', "unique": 'u', "stable": 's', "reverse": 'r', "merge": 'm', "buffer-size": 'S', "temporary-directory": 'T', "check": 'c', "output": 'o', "zero-terminated": 'z'},
	"uniq":     {"count": 'c', "repeated": 'd', "unique": 'u', "ignore-case": 'i', "skip-fields": 'f', "skip-chars": 's', "check-chars": 'w', "zero-terminated": 'z'},
	"cut":      {"bytes": 'b', "characters": 'c', "fields": 'f', "delimiter": 'd', "only-delimited": 's', "zero-terminated": 'z'},
	"grep":     {"null-data": 'z', "null": 'Z', "extended-regexp": 'E', "fixed-strings": 'F', "ignore-case": 'i', "invert-match": 'v', "line-number": 'n', "recursive": 'r', "regexp": 'e', "file": 'f', "count": 'c', "quiet": 'q', "word-regexp": 'w', "line-regexp": 'x', "max-count": 'm', "only-matching": 'o', "context": 'C', "before-context": 'B', "after-context": 'A'},
	"df":       {"inodes": 'i', "type": 't', "exclude-type": 'x', "print-type": 'T', "human-readable": 'h'},
	"du":       {"all": 'a', "summarize": 's', "human-readable": 'h', "max-depth": 'd', "one-file-system": 'x', "dereference": 'L', "count-links": 'l'},
	"stat":     {"format": 'c', "dereference": 'L'},
	"base64":   {"decode": 'd', "wrap": 'w'},
	"base32":   {"decode": 'd', "wrap": 'w'},
	"diff":     {"brief": 'q', "ignore-case": 'i', "ignore-all-space": 'w', "label": 'L'},
}

func aliasHelp(command string) string {
	a := aliases[command]
	if len(a) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nLong options (same arguments as their short forms)\n")
	for _, name := range slices.Sorted(maps.Keys(a)) {
		fmt.Fprintf(&b, "  --%-22s -%c\n", name, a[name])
	}
	return b.String()
}

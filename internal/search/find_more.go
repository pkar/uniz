package search

import (
	"fmt"
	"io/fs"
	"os/user"
	"strconv"
	"strings"

	"github.com/pkar/uniz/internal/fileops"
	"github.com/pkar/uniz/internal/format"
	"github.com/pkar/uniz/internal/pathutil"
)

func permissionTest(arg string) (node, error) {
	mask := byte(0)
	if len(arg) > 0 && (arg[0] == '-' || arg[0] == '/') {
		mask, arg = arg[0], arg[1:]
	}
	change, err := fileops.ParseMode(arg)
	if err != nil {
		return nil, err
	}
	bits := change(0, false)
	return func(v *visit) (bool, error) {
		mode := v.Info.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
		switch mask {
		case '-':
			return mode&bits == bits, nil
		case '/':
			return bits == 0 || mode&bits != 0, nil
		default:
			return mode == bits, nil
		}
	}, nil
}

func ownerTest(tok, arg string) (node, error) {
	id, err := strconv.ParseUint(arg, 10, 32)
	if err != nil {
		var raw string
		if tok == "-user" {
			u, err := user.Lookup(arg)
			if err != nil {
				return nil, err
			}
			raw = u.Uid
		} else {
			g, err := user.LookupGroup(arg)
			if err != nil {
				return nil, err
			}
			raw = g.Gid
		}
		id, err = strconv.ParseUint(raw, 10, 32)
		if err != nil {
			return nil, err
		}
	}
	return func(v *visit) (bool, error) {
		m := fileops.MetadataFromInfo(v.Info)
		if !m.HasSys {
			return false, fmt.Errorf("%s: file ownership unavailable", tok)
		}
		if tok == "-user" {
			return m.UID == uint32(id), nil
		}
		return m.GID == uint32(id), nil
	}, nil
}

// Parse directives once so malformed formats fail before the first print.
func printfAction(arg string) (node, error) {
	arg, _ = format.Escapes(arg)
	var parts []string
	for len(arg) > 0 {
		literal, rest, found := strings.Cut(arg, "%")
		parts = append(parts, literal)
		if !found {
			break
		}
		if rest == "" || !strings.ContainsRune("%pPHfhdsymMugUGinlbT", rune(rest[0])) {
			return nil, fmt.Errorf("invalid -printf directive %q", "%"+rest)
		}
		n := 1
		if rest[0] == 'T' {
			if len(rest) < 2 {
				return nil, fmt.Errorf("missing time format after %%T")
			}
			n++
		}
		parts = append(parts, rest[:n])
		arg = rest[n:]
	}
	return func(v *visit) (bool, error) {
		meta := fileops.MetadataContext(v.ctx, v.Path, v.Info)
		var out strings.Builder
		for i, s := range parts {
			if i%2 == 0 {
				out.WriteString(s)
				continue
			}
			var field string
			switch s[0] {
			case '%':
				field = "%"
			case 'p':
				field = v.Path
			case 'P':
				field = strings.TrimLeft(strings.TrimPrefix(v.Path, v.root), "/")
			case 'H':
				field = v.root
			case 'f':
				field = baseName(v.Path)
			case 'h':
				field = pathutil.DirName(v.Path)
			case 'd':
				field = strconv.Itoa(v.Depth)
			case 'y':
				field = fileops.ModeString(v.Info.Mode())[:1]
				if field == "-" {
					field = "f"
				}
			case 'l':
				field = meta.Target
			case 'T':
				t := v.Info.ModTime()
				if s[1] == '@' {
					sec, nsec := t.Unix(), t.Nanosecond()
					if sec < 0 && nsec != 0 {
						field = fmt.Sprintf("-%d.%09d", -(sec + 1), 1e9-nsec)
					} else {
						field = fmt.Sprintf("%d.%09d", sec, nsec)
					}
				} else {
					field = format.Strftime(t, "%"+s[1:])
				}
			default:
				// find and stat use different directive letters for permissions,
				// owner/group IDs and names, and hard-link count.
				code := map[string]string{"m": "a", "M": "A", "n": "h", "u": "U", "U": "u", "g": "G", "G": "g", "i": "i", "s": "s", "b": "b"}[s]
				field = fileops.FormatStat(meta, "%"+code)
			}
			out.WriteString(field)
		}
		return true, v.output(v.Entry, out.String(), 0)
	}, nil
}

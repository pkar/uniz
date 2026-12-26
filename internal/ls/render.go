package ls

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pkar/uniz/internal/fileops"
)

func decoration(mode fs.FileMode) (indicator, color string) {
	switch {
	case mode.IsDir():
		return "/", "01;34"
	case mode&fs.ModeSymlink != 0:
		return "@", "01;36"
	case mode&fs.ModeNamedPipe != 0:
		return "|", "33"
	case mode&fs.ModeSocket != 0:
		return "=", "01;35"
	case mode&fs.ModeDevice != 0:
		return "", "01;33"
	case mode.IsRegular() && mode&0111 != 0:
		return "*", "01;32"
	default:
		return "", ""
	}
}

func render(e Entry, opts Options) (line string, width int) {
	m := e.Info.Mode()
	ind, color := decoration(m)
	name := display(e.Name)
	if opts.Classify || opts.Slash && m.IsDir() {
		name += ind
	}
	var prefix strings.Builder
	var meta fileops.StatInfo
	if opts.Inode || opts.Long && opts.Full {
		meta = fileops.MetadataFromInfo(e.Info)
	}
	if opts.Inode {
		prefix.WriteString(fileops.FormatStat(meta, "%i "))
	}
	if opts.Long {
		prefix.WriteString(m.String())
		if opts.Full {
			prefix.WriteString(fileops.FormatStat(meta, " %h"))
			if !opts.OmitOwner {
				field := "%U"
				if opts.Numeric {
					field = "%u"
				}
				prefix.WriteString(" " + display(fileops.FormatStat(meta, field)))
			}
			if !opts.OmitGroup {
				field := "%G"
				if opts.Numeric {
					field = "%g"
				}
				prefix.WriteString(" " + display(fileops.FormatStat(meta, field)))
			}
		}
		size := strconv.FormatInt(e.Info.Size(), 10)
		if opts.SI {
			size = formatSize(e.Info.Size(), 1000, "kMGTPE")
		} else if opts.Human {
			size = HumanSize(e.Info.Size())
		}
		fmt.Fprintf(&prefix, " %8s %s ", size, e.Info.ModTime().Format("2006-01-02 15:04"))
	}
	// Count runes before adding ANSI escapes. Columns are approximate for
	// wide or combining characters.
	if opts.Columns {
		width = utf8.RuneCountInString(prefix.String()) + utf8.RuneCountInString(name)
	}
	if opts.Color && color != "" {
		name = "\x1b[" + color + "m" + name + "\x1b[0m"
	}
	if opts.Long && m&fs.ModeSymlink != 0 {
		name += " -> " + display(e.LinkTarget)
	}
	return prefix.String() + name, width
}

func writeColumns(ctx context.Context, w io.Writer, entries []Entry, opts Options) error {
	if len(entries) == 0 {
		return nil
	}
	width := opts.Width
	if width <= 0 {
		width = 80
	}
	type cell struct {
		line  string
		width int
	}
	cells := make([]cell, len(entries))
	widest := 0
	for i, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		cells[i].line, cells[i].width = render(e, opts)
		widest = max(widest, cells[i].width)
	}
	cols := min(len(entries), 1+max(0, width-widest)/(widest+2))
	rows := 1 + (len(entries)-1)/cols
	for row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		var out strings.Builder
		padding := 0
		for col := range cols {
			i := col*rows + row
			if opts.Across {
				i = row*cols + col
			}
			if i >= len(cells) {
				break
			}
			out.WriteString(strings.Repeat(" ", padding))
			out.WriteString(cells[i].line)
			padding = widest - cells[i].width + 2
		}
		if _, err := fmt.Fprintln(w, out.String()); err != nil {
			return err
		}
	}
	return nil
}

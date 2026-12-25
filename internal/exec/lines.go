package exec

import "bytes"

// lineObserver assembles lines across writes, independently for each stream.
// Do not classify oversized or incomplete lines; the original bytes still
// reach the command's normal diagnostic capture.
type lineObserver struct {
	visit func(string)
	line  []byte
	drop  bool
}

func (o *lineObserver) Write(p []byte) (int, error) {
	const maxLine = 4096
	n := len(p)
	for len(p) != 0 {
		part, rest, complete := bytes.Cut(p, []byte{'\n'})
		if !o.drop {
			if len(part) > maxLine-len(o.line) {
				o.drop = true
			} else {
				o.line = append(o.line, part...)
			}
		}
		if complete {
			if !o.drop {
				o.visit(string(bytes.TrimSuffix(o.line, []byte{'\r'})))
			}
			o.line = o.line[:0]
			o.drop = false
		}
		p = rest
	}
	return n, nil
}

package provider

import "bytes"

// Most large domain/CIDR lists use a single payload header and one quoted ASCII
// rule per line. Recognize only that unambiguous YAML subset, avoiding a separate
// YAML decoder allocation for every rule. Everything else uses the original parser.
// A nil visitor validates without allocating strings or changing a strategy.
func visitSimpleQuotedYAML(buf []byte, visit func(string)) bool {
	header := false
	for len(buf) > 0 {
		line := buf
		end := bytes.IndexByte(buf, '\n')
		if end < 0 {
			if !header {
				return false
			}
			buf = nil
		} else {
			line, buf = buf[:end], buf[end+1:]
		}
		line = bytes.TrimRight(line, " \r")
		trimmed := bytes.TrimLeft(line, " ")
		if len(trimmed) == 0 || trimmed[0] == '#' {
			continue
		}
		if !header {
			if !bytes.Equal(line, []byte("payload:")) && !bytes.Equal(line, []byte("rules:")) {
				return false
			}
			header = true
			continue
		}
		if len(trimmed) < 4 || !bytes.HasPrefix(trimmed, []byte("- '")) || trimmed[len(trimmed)-1] != '\'' {
			return false
		}
		rule := trimmed[3 : len(trimmed)-1]
		for _, ch := range rule {
			if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
				continue
			}
			switch ch {
			case '.', '-', '_', '+', '*', '/', ':':
			default:
				return false
			}
		}
		if visit != nil && len(rule) > 0 {
			visit(string(rule))
		}
	}
	return header
}

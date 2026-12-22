package catalog

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var svgNumber = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

type pathToken struct {
	text      string
	command   bool
	separated bool
}

// validatePath checks SVG path grammar, including separated arc flags.
// Geometric coverage and label placement within a shape remain visual checks.
func validatePath(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("empty SVG path")
	}
	var tokens []pathToken
	separated := true
	comma := false
	for pos := 0; pos < len(path); {
		ch := path[pos]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			separated = true
			pos++
			continue
		}
		if ch == ',' {
			if comma || len(tokens) == 0 || tokens[len(tokens)-1].command {
				return fmt.Errorf("unexpected comma")
			}
			comma = true
			separated = true
			pos++
			continue
		}
		if strings.ContainsRune("MmZzLlHhVvCcSsQqTtAa", rune(ch)) {
			if comma {
				return fmt.Errorf("comma before command")
			}
			tokens = append(tokens, pathToken{text: string(ch), command: true, separated: true})
			pos++
			separated = true
			continue
		}
		number := svgNumber.FindString(path[pos:])
		if number == "" {
			return fmt.Errorf("invalid token at byte %d", pos)
		}
		value, err := strconv.ParseFloat(number, 64)
		if err != nil || !finite(value) {
			return fmt.Errorf("invalid numeric coordinate")
		}
		tokens = append(tokens, pathToken{text: number, separated: separated})
		pos += len(number)
		separated = false
		comma = false
	}
	if comma {
		return fmt.Errorf("trailing comma")
	}
	if len(tokens) == 0 || !tokens[0].command || strings.ToUpper(tokens[0].text) != "M" {
		return fmt.Errorf("path must start with moveto")
	}
	for i := 0; i < len(tokens); {
		if !tokens[i].command {
			return fmt.Errorf("expected SVG command")
		}
		command := strings.ToUpper(tokens[i].text)
		i++
		count := map[string]int{"M": 2, "L": 2, "H": 1, "V": 1, "C": 6, "S": 4, "Q": 4, "T": 2, "A": 7, "Z": 0}[command]
		start := i
		for i < len(tokens) && !tokens[i].command {
			i++
		}
		length := i - start
		if count == 0 {
			if length != 0 {
				return fmt.Errorf("closepath takes no parameters")
			}
			continue
		}
		if length == 0 || length%count != 0 {
			return fmt.Errorf("wrong parameter count for %s", command)
		}
		if command == "A" {
			for j := start; j < i; j += 7 {
				rx, _ := strconv.ParseFloat(tokens[j].text, 64)
				ry, _ := strconv.ParseFloat(tokens[j+1].text, 64)
				if rx < 0 || ry < 0 {
					return fmt.Errorf("arc radii must be nonnegative")
				}
				for _, flag := range []int{j + 3, j + 4} {
					if tokens[flag].text != "0" && tokens[flag].text != "1" {
						return fmt.Errorf("arc flags must be 0 or 1")
					}
					if !tokens[flag].separated {
						return fmt.Errorf("arc flags must be separated")
					}
				}
				if !tokens[j+5].separated {
					return fmt.Errorf("arc flags must be followed by a separator")
				}
			}
		}
	}
	return nil
}

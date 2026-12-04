package domain

import (
	"regexp"
	"strings"
)

var (
	headingLine  = regexp.MustCompile(`^ {0,3}#{1,6}(\s|$)`)
	doneHeading  = regexp.MustCompile(`(?i)^ {0,3}#{1,6}\s+done when\b`)
	doneInline   = regexp.MustCompile(`(?i)^\s*done when:`)
	doneInlineIn = regexp.MustCompile(`(?i)done when:`)
)

// DoneWhen are the lines of an issue body's Done when sections: those below
// a heading named Done when, of any level and in any case, and those from a
// line starting Done when: (the rest of that line included), each up to the
// next heading. A fenced code block's lines are lines of the section, its
// fences not.
func DoneWhen(text string) []string {
	var lines []string
	in, fence := false, ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			} else if in && trimmed != "" {
				lines = append(lines, line)
			}
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "```"):
			fence = "```"
		case strings.HasPrefix(trimmed, "~~~"):
			fence = "~~~"
		case doneHeading.MatchString(line):
			in = true
		case headingLine.MatchString(line):
			in = false
		case doneInline.MatchString(line):
			in = true
			loc := doneInlineIn.FindStringIndex(line)
			lines = append(lines, line[loc[1]:])
		case in && trimmed != "":
			lines = append(lines, line)
		}
	}
	return lines
}

// ParseTrailers are the trailers of a commit message: the key: value lines
// of its last paragraph, when every line of it is one, a continuation line
// (one starting with a blank) joining the value before it.
func ParseTrailers(message string) []Trailer {
	paragraphs := strings.Split(strings.TrimSpace(strings.ReplaceAll(message, "\r\n", "\n")), "\n\n")
	if len(paragraphs) < 2 {
		return nil
	}
	var trailers []Trailer
	for _, line := range strings.Split(paragraphs[len(paragraphs)-1], "\n") {
		if line != "" && (line[0] == ' ' || line[0] == '\t') && len(trailers) > 0 {
			trailers[len(trailers)-1].Value += " " + strings.TrimSpace(line)
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return nil
		}
		trailers = append(trailers, Trailer{Key: key, Value: strings.TrimSpace(value)})
	}
	return trailers
}

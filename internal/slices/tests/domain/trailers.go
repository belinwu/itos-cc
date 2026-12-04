package domain

import "strings"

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

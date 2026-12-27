package news

// Headlines are the latest titles as short lines, "Source : title", for the
// assistant to read.
func Headlines(state State, limit int) []string {
	lines := []string{}
	for _, a := range state.Articles {
		if len(lines) >= limit {
			break
		}
		lines = append(lines, a.Name+" : "+cut(a.Title, 120))
	}
	return lines
}

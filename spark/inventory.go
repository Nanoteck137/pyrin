package spark

import (
	"os"
	"sort"
	"strconv"
	"strings"
)

// MarkdownInventory renders a human-readable markdown endpoint inventory.
func (s *APISpec) MarkdownInventory() string {
	endpoints := append([]Endpoint(nil), s.Endpoints...)
	sort.SliceStable(endpoints, func(i, j int) bool {
		if endpoints[i].Path == endpoints[j].Path {
			return endpoints[i].Method < endpoints[j].Method
		}
		return endpoints[i].Path < endpoints[j].Path
	})

	headers := []string{
		"Method", "Path", "Handler", "Type", "Params", "Query", "Headers",
		"Body", "Fields", "Files", "Response", "Status", "Raw", "Tags",
		"Security", "Errors",
	}
	rows := make([][]string, 0, len(endpoints))
	for _, e := range endpoints {
		files := make([]string, 0, len(e.Files))
		names := make([]string, 0, len(e.Files))
		for name := range e.Files {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			constraint := e.Files[name]
			desc := name
			if constraint.MinCount > 0 ||
				constraint.MaxCount > 0 ||
				constraint.MaxSize > 0 {
				desc += ":" + strconv.Itoa(constraint.MinCount) +
					":" + strconv.Itoa(constraint.MaxCount) +
					":" + strconv.FormatInt(constraint.MaxSize, 10)
			}
			files = append(files, desc)
		}

		status := ""
		if e.Status > 0 {
			status = strconv.Itoa(e.Status)
		}
		rows = append(rows, []string{
			e.Method,
			"`" + e.Path + "`",
			"`" + e.Name + "`",
			string(e.Type),
			codeOrDash(e.Params),
			codeOrDash(e.Query),
			codeOrDash(e.Headers),
			codeOrDash(e.Body),
			codeOrDash(e.Fields),
			dashOr(strings.Join(files, ", ")),
			codeOrDash(e.Response),
			dashOr(status),
			dashOr(e.Raw),
			dashOr(strings.Join(e.Tags, ", ")),
			dashOr(strings.Join(e.Security, ", ")),
			dashOr(strings.Join(e.Errors, ", ")),
		})
	}

	var b strings.Builder
	b.WriteString("# API Endpoint Inventory\n\n")
	b.WriteString("Generated from the pyrin API spec.\n\n")
	b.WriteString(renderMarkdownTable(headers, rows))
	return b.String()
}

// SaveMarkdownInventory writes MarkdownInventory to path.
func (s *APISpec) SaveMarkdownInventory(path string) error {
	return os.WriteFile(path, []byte(s.MarkdownInventory()), 0644)
}

func codeOrDash(value string) string {
	if value == "" {
		return "—"
	}
	return "`" + value + "`"
}

func dashOr(value string) string {
	if value == "" {
		return "—"
	}
	return value
}

func renderMarkdownTable(headers []string, rows [][]string) string {
	widths := make([]int, len(headers))
	for i, header := range headers {
		widths[i] = len(header)
	}
	for _, row := range rows {
		for i, cell := range row {
			if len(cell) > widths[i] {
				widths[i] = len(cell)
			}
		}
	}

	var b strings.Builder
	writeRow := func(cells []string) {
		b.WriteString("|")
		for i, cell := range cells {
			b.WriteString(" ")
			b.WriteString(cell)
			b.WriteString(strings.Repeat(" ", widths[i]-len(cell)))
			b.WriteString(" |")
		}
		b.WriteString("\n")
	}

	writeRow(headers)
	b.WriteString("|")
	for _, width := range widths {
		b.WriteString(" ")
		b.WriteString(strings.Repeat("-", width))
		b.WriteString(" |")
	}
	b.WriteString("\n")
	for _, row := range rows {
		writeRow(row)
	}
	return b.String()
}

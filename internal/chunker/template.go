package chunker

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Template is the SQL run for each chunk, with [TABLE] and either [START] and
// [END] (range mode) or [FILE_IDS] (file mode).
type Template string

var spaces = regexp.MustCompile(` +`)

// ParseTemplate puts the SQL on one line and collapses repeated spaces.
func ParseTemplate(sql string) Template {
	sql = strings.ReplaceAll(sql, "\n", " ")
	return Template(spaces.ReplaceAllString(sql, " "))
}

// LoadTemplate reads and parses the template file at path.
func LoadTemplate(path string) (Template, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("Could not open template: %s", path)
	}

	return ParseTemplate(string(b)), nil
}

// Validate checks that t has the variables of its mode.
func (t Template) Validate(fileMode bool) error {
	has := func(v string) bool { return strings.Contains(string(t), v) }

	if !has("[TABLE]") {
		return errors.New("SQL template not contain [TABLE] variable.")
	}
	if fileMode {
		if !has("[FILE_IDS]") {
			return errors.New("SQL template not contain [FILE_IDS] variable.")
		}
		for _, v := range []string{"[START]", "[END]"} {
			if has(v) {
				return fmt.Errorf("SQL template has contain %s variable, please remove it.", v)
			}
		}
		return nil
	}
	for _, v := range []string{"[START]", "[END]"} {
		if !has(v) {
			return fmt.Errorf("SQL template not contain %s variable.", v)
		}
	}

	return nil
}

// Render returns the SQL of chunk c on table.
func (t Template) Render(table string, c Chunk) string {
	vars := []string{"[TABLE]", table}
	if c.IDs != nil {
		vars = append(vars, "[FILE_IDS]", strings.Join(c.IDs, ","))
	} else {
		vars = append(vars,
			"[START]", strconv.FormatInt(c.Start, 10),
			"[END]", strconv.FormatInt(c.End, 10),
		)
	}

	return strings.NewReplacer(vars...).Replace(string(t))
}

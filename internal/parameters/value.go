// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed
// with this work for additional information regarding copyright
// ownership. The ASF licenses this file to You under the Apache
// License, Version 2.0 (the "License"); you may not use this file
// except in compliance with the License. You may obtain a copy of the
// License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
// implied. See the License for the specific language governing
// permissions and limitations under the License.

package parameters

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/apache/cloudberry-command-center/internal/operations"
)

// Parameter is what pg_settings says about one.
type Parameter struct {
	Name string `json:"name"`
	// Type is bool, enum, integer, real or string.
	Type    string `json:"type"`
	Context string `json:"-"`
	// Unit is the one of Min and Max, for example "ms" or "32kB".
	Unit        string   `json:"unit"`
	Min         string   `json:"min"`
	Max         string   `json:"max"`
	Enum        []string `json:"enum"`
	Default     string   `json:"default"`
	Description string   `json:"description"`
}

// Effects of a change.
const (
	EffectReload  = "reload"
	EffectSession = "new-sessions"
	EffectRestart = "restart"
)

// Effect says when a new value is used.
func (p Parameter) Effect() string {
	switch p.Context {
	case "postmaster":
		return EffectRestart
	case "backend", "superuser-backend":
		return EffectSession
	}
	return EffectReload
}

// session tells if a session can set the parameter. The coordinator sends such
// a value to the segments.
func (p Parameter) session() bool { return p.Context == "user" || p.Context == "superuser" }

var (
	units = map[string]float64{
		"B": 1, "kB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30, "TB": 1 << 40,
		"us": 1, "ms": 1e3, "s": 1e6, "min": 60e6, "h": 3600e6, "d": 86400e6,
	}
	memoryUnits = []string{"B", "kB", "MB", "GB", "TB"}
	timeUnits   = []string{"us", "ms", "s", "min", "h", "d"}

	// The server reads 010 as an octal number, so a leading zero is refused.
	number   = regexp.MustCompile(`^(-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?) *([A-Za-z]*)$`)
	unitName = regexp.MustCompile(`^([0-9]*)([A-Za-z]+)$`)
)

// family returns the units that can be converted to unit, and the size of unit
// in the smallest one.
func family(unit string) ([]string, float64) {
	parts := unitName.FindStringSubmatch(unit)
	if parts == nil {
		return nil, 0
	}
	size, count := units[parts[2]], 1.0
	if parts[1] != "" {
		count, _ = strconv.ParseFloat(parts[1], 64)
	}
	switch {
	case slices.Contains(memoryUnits, parts[2]):
		return memoryUnits, size * count
	case slices.Contains(timeUnits, parts[2]):
		return timeUnits, size * count
	}
	return nil, 0
}

func invalid(format string, args ...any) error {
	return operations.InvalidError(fmt.Sprintf(format, args...))
}

// Normalize checks a value and returns it as it goes into the file.
func (p Parameter) Normalize(value string) (string, error) {
	if p.Type != "string" {
		value = strings.TrimSpace(value)
		if value == "" {
			return "", invalid("Enter a value for %s.", p.Name)
		}
	}
	switch p.Type {
	case "bool":
		switch strings.ToLower(value) {
		case "on", "true", "yes", "1":
			return "on", nil
		case "off", "false", "no", "0":
			return "off", nil
		}
		return "", invalid("%s must be on or off.", p.Name)
	case "enum":
		for _, allowed := range p.Enum {
			if strings.EqualFold(allowed, value) {
				return allowed, nil
			}
		}
		return "", invalid("%s must be one of: %s.", p.Name, strings.Join(p.Enum, ", "))
	case "integer", "real":
		return p.normalizeNumber(value)
	case "string":
		// gpconfig writes the file with the character set of each host, and
		// "{dir}" has a meaning in package operations.
		if len(value) > 1000 || strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r > '~' }) || strings.Contains(value, "{dir}") {
			return "", invalid("%s may have at most 1000 characters, all of them printable ASCII, and not the text {dir}.", p.Name)
		}
		return value, nil
	}
	return "", invalid("Command Center does not know the type %q of %s.", p.Type, p.Name)
}

func (p Parameter) normalizeNumber(value string) (string, error) {
	base, err := p.inUnit(value)
	if err != nil {
		return "", err
	}
	low, lowErr := strconv.ParseFloat(p.Min, 64)
	high, highErr := strconv.ParseFloat(p.Max, 64)
	if lowErr != nil || highErr != nil {
		return "", invalid("The range of %s is not known.", p.Name)
	}
	if base < low || base > high {
		unit := ""
		if p.Unit != "" {
			unit = " (in units of " + p.Unit + ")"
		}
		return "", invalid("%s must be between %s and %s%s.", p.Name, p.Min, p.Max, unit)
	}
	return strings.ReplaceAll(value, " ", ""), nil
}

// inUnit returns a number in the unit of the parameter, rounded like the server
// does it.
func (p Parameter) inUnit(value string) (float64, error) {
	parts := number.FindStringSubmatch(value)
	if parts == nil {
		return 0, invalid("%s must be a number, such as 10 or 1.5, with a unit if it has one.", p.Name)
	}
	base, err := strconv.ParseFloat(parts[1], 64)
	if err != nil {
		return 0, invalid("%s is not a number that %s can have.", value, p.Name)
	}
	if unit := parts[2]; unit != "" {
		names, size := family(p.Unit)
		if names == nil {
			return 0, invalid("%s has no unit. Enter only a number.", p.Name)
		}
		if !slices.Contains(names, unit) {
			return 0, invalid("%q is not a unit of %s. Use one of: %s. Upper and lower case matter.", unit, p.Name, strings.Join(names, ", "))
		}
		base = base * units[unit] / size
	}
	if p.Type == "integer" {
		base = math.RoundToEven(base)
	}
	return base, nil
}

// Show returns a value of pg_settings with a unit that people read.
func (p Parameter) Show(value string) string {
	names, size := family(p.Unit)
	amount, err := strconv.ParseInt(value, 10, 64)
	if err != nil || amount <= 0 || names == nil {
		return value // 0 and -1 have a special meaning
	}
	total := float64(amount) * size
	best := names[0]
	for _, name := range names {
		if math.Mod(total, units[name]) == 0 {
			best = name
		}
	}
	return strconv.FormatFloat(total/units[best], 'f', -1, 64) + best
}

var (
	plainNumber = regexp.MustCompile(`^-?[0-9]+[A-Za-z]*$|^-?[0-9]+\.[0-9]+$`)
	plainWord   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
)

// argument returns a value as gpconfig needs it. gpconfig quotes only strings;
// other values such as 1.5GB would break the file without quotes.
func (p Parameter) argument(value string) string {
	if p.Type == "string" || plainNumber.MatchString(value) || plainWord.MatchString(value) {
		return value
	}
	return "'" + value + "'"
}

// quoted is for -P and -M, where gpconfig quotes nothing.
func (p Parameter) quoted(value string) string {
	if p.Type != "string" {
		return p.argument(value)
	}
	return "'" + strings.NewReplacer(`'`, `''`, `\`, `\\`).Replace(value) + "'"
}

// text shows a value that may not be set.
func text(value *string) string {
	switch {
	case value == nil:
		return "not set"
	case *value == "":
		return "''"
	}
	return *value
}

func same(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

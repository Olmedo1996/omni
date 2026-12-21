package listfilter

import (
	"strconv"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// compileAttr reads a custom attribute from the jsonb object of its row (spec 0038 §7). Stored
// values were checked on the way in, so a number is a JSON number and a date a YYYY-MM-DD text.
func compileAttr(c Condition, s Spec, b *Builder, now time.Time) (string, error) {
	obj, key := s.Column, s.Key
	text := "(" + obj + " ->> " + b.Arg(key) + ")"
	switch c.Op {
	case OpSet:
		if err := needValues(c, 0, 0); err != nil {
			return "", err
		}
		return obj + " ? " + b.Arg(key), nil
	case OpNotSet:
		if err := needValues(c, 0, 0); err != nil {
			return "", err
		}
		return "NOT (" + obj + " ? " + b.Arg(key) + ")", nil
	}
	switch s.Attr.Type {
	case customattrs.TypeText, customattrs.TypeLink:
		return attrText(c, text, b)
	case customattrs.TypeList:
		if c.Op != OpIs && c.Op != OpIsNot {
			return "", invalid(0, "unknown_operator")
		}
		if err := needValues(c, 1, 0); err != nil {
			return "", err
		}
		for _, v := range c.Values {
			if !contains(s.Attr.Options, v) {
				return "", invalid(0, "invalid_value")
			}
		}
		return isIn(c.Op, text+" = ANY("+b.Arg(c.Values)+"::text[])"), nil
	case customattrs.TypeCheckbox:
		if c.Op != OpIs {
			return "", invalid(0, "unknown_operator")
		}
		if err := needValues(c, 1, 1); err != nil {
			return "", err
		}
		v, err := strconv.ParseBool(c.Values[0])
		if err != nil {
			return "", invalid(0, "invalid_value")
		}
		if v {
			return obj + " @> jsonb_build_object(" + b.Arg(key) + "::text, true)", nil
		}
		return "NOT (" + obj + " @> jsonb_build_object(" + b.Arg(key) + "::text, true))", nil
	case customattrs.TypeNumber:
		num := "(CASE WHEN jsonb_typeof(" + obj + " -> " + b.Arg(key) + ") = 'number' THEN " + text + "::numeric END)"
		return attrNumber(c, num, b)
	case customattrs.TypeDate:
		date := "(CASE WHEN " + text + " ~ '^\\d{4}-\\d{2}-\\d{2}$' THEN " + text + "::date END)"
		return attrDate(c, date, b, now)
	}
	return "", invalid(0, "unknown_field")
}

func isIn(op, in string) string {
	if op == OpIs {
		return in
	}
	return "NOT COALESCE(" + in + ", false)"
}

func attrText(c Condition, text string, b *Builder) (string, error) {
	switch c.Op {
	case OpIs, OpIsNot:
		if err := needValues(c, 1, 0); err != nil {
			return "", err
		}
		low := make([]string, len(c.Values))
		for i, v := range c.Values {
			low[i] = strings.ToLower(v)
		}
		return isIn(c.Op, "lower"+text+" = ANY("+b.Arg(low)+"::text[])"), nil
	case OpContains:
		if err := needValues(c, 1, 0); err != nil {
			return "", err
		}
		alts := make([]string, 0, len(c.Values))
		for _, v := range c.Values {
			if v == "" {
				return "", invalid(0, "invalid_value")
			}
			alts = append(alts, text+" ILIKE "+b.Arg("%"+escapeLike(v)+"%"))
		}
		return strings.Join(alts, " OR "), nil
	}
	return "", invalid(0, "unknown_operator")
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func numbers(c Condition, count int) ([]string, error) {
	if err := needValues(c, count, count); err != nil {
		return nil, err
	}
	for _, v := range c.Values {
		if _, err := strconv.ParseFloat(v, 64); err != nil || strings.ContainsAny(v, "eEnNiI") {
			return nil, invalid(0, "invalid_value")
		}
	}
	return c.Values, nil
}

func attrNumber(c Condition, num string, b *Builder) (string, error) {
	switch c.Op {
	case OpIs, OpIsNot:
		if err := needValues(c, 1, 0); err != nil {
			return "", err
		}
		if _, err := numbers(Condition{Values: c.Values}, len(c.Values)); err != nil {
			return "", err
		}
		return isIn(c.Op, num+" = ANY("+b.Arg(c.Values)+"::numeric[])"), nil
	case OpGT, OpLT:
		v, err := numbers(c, 1)
		if err != nil {
			return "", err
		}
		cmp := " > "
		if c.Op == OpLT {
			cmp = " < "
		}
		return num + cmp + b.Arg(v[0]) + "::numeric", nil
	case OpBetween:
		v, err := numbers(c, 2)
		if err != nil {
			return "", err
		}
		return num + " BETWEEN " + b.Arg(v[0]) + "::numeric AND " + b.Arg(v[1]) + "::numeric", nil
	}
	return "", invalid(0, "unknown_operator")
}

func attrDate(c Condition, date string, b *Builder, now time.Time) (string, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch c.Op {
	case OpIs:
		d, err := dates(c, 1)
		if err != nil {
			return "", err
		}
		return date + " = " + b.Arg(d[0]) + "::date", nil
	case OpGT, OpLT:
		d, err := dates(c, 1)
		if err != nil {
			return "", err
		}
		cmp := " > "
		if c.Op == OpLT {
			cmp = " < "
		}
		return date + cmp + b.Arg(d[0]) + "::date", nil
	case OpBetween:
		d, err := dates(c, 2)
		if err != nil {
			return "", err
		}
		return date + " BETWEEN " + b.Arg(d[0]) + "::date AND " + b.Arg(d[1]) + "::date", nil
	case OpBeforeDays:
		n, err := days(c)
		if err != nil {
			return "", err
		}
		return date + " < " + b.Arg(today.AddDate(0, 0, -n)) + "::date", nil
	case OpWithinDays:
		n, err := days(c)
		if err != nil {
			return "", err
		}
		return date + " BETWEEN " + b.Arg(today.AddDate(0, 0, -n)) + "::date AND " + b.Arg(today) + "::date", nil
	}
	return "", invalid(0, "unknown_operator")
}

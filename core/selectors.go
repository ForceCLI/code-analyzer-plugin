package core

import (
	"errors"
	"strings"
)

// Selector matches rules by the lowercase names that describe them: "all",
// the engine name, the rule name, the severity name and number, and the
// tags.
type Selector interface {
	MatchesSelectables(selectables []string) bool
}

// ToSelector parses a rule selector.  A comma joins alternatives, a colon
// requires both sides to match, parentheses group, and the comma binds more
// loosely than the colon.  For example "pmd:(Security,Performance)".
func ToSelector(selectorString string) (Selector, error) {
	if selectorString == "" {
		return nil, errors.New(getMessage("SelectorCannotBeEmpty"))
	}
	commaIdx, colonIdx := -1, -1
	parenBalance := 0
	hasParens := false
	for i := 0; i < len(selectorString); i++ {
		char := selectorString[i]
		if (i == 0 || i == len(selectorString)-1) && (char == ',' || char == ':') {
			return nil, errors.New(getMessage("SelectorStartsOrEndsWithOperator", selectorString))
		} else if char == ' ' {
			return nil, errors.New(getMessage("SelectorLooksIncorrect", selectorString))
		} else if char == '(' {
			parenBalance++
			hasParens = true
		} else if char == ')' {
			parenBalance--
			hasParens = true
			if parenBalance < 0 {
				return nil, errors.New(getMessage("SelectorLooksIncorrect", selectorString))
			}
		} else if char == ',' {
			if parenBalance == 0 {
				commaIdx = i
				break
			}
		} else if char == ':' {
			if parenBalance == 0 && colonIdx == -1 {
				colonIdx = i
			}
		}
	}
	if parenBalance > 0 {
		return nil, errors.New(getMessage("SelectorLooksIncorrect", selectorString))
	}

	if commaIdx != -1 {
		left, err := ToSelector(selectorString[:commaIdx])
		if err != nil {
			return nil, err
		}
		right, err := ToSelector(selectorString[commaIdx+1:])
		if err != nil {
			return nil, err
		}
		return orSelector{left: left, right: right}, nil
	} else if colonIdx != -1 {
		left, err := ToSelector(selectorString[:colonIdx])
		if err != nil {
			return nil, err
		}
		right, err := ToSelector(selectorString[colonIdx+1:])
		if err != nil {
			return nil, err
		}
		return andSelector{left: left, right: right}, nil
	} else if selectorString[0] == '(' && selectorString[len(selectorString)-1] == ')' {
		return ToSelector(selectorString[1 : len(selectorString)-1])
	} else if hasParens {
		return nil, errors.New(getMessage("SelectorLooksIncorrect", selectorString))
	}
	return simpleSelector{selector: selectorString}, nil
}

type simpleSelector struct {
	selector string
}

func (s simpleSelector) MatchesSelectables(selectables []string) bool {
	lower := strings.ToLower(s.selector)
	for _, selectable := range selectables {
		if selectable == lower {
			return true
		}
	}
	return false
}

type andSelector struct {
	left, right Selector
}

func (s andSelector) MatchesSelectables(selectables []string) bool {
	return s.left.MatchesSelectables(selectables) && s.right.MatchesSelectables(selectables)
}

type orSelector struct {
	left, right Selector
}

func (s orSelector) MatchesSelectables(selectables []string) bool {
	return s.left.MatchesSelectables(selectables) || s.right.MatchesSelectables(selectables)
}

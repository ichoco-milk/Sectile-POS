package formula

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxTextChars = 500

// ErrorCode says what is wrong with a formula.
type ErrorCode string

const (
	ErrorEmpty           ErrorCode = "empty"
	ErrorUnexpected      ErrorCode = "unexpected"
	ErrorInvalidNumber   ErrorCode = "invalid_number"
	ErrorUnknownVariable ErrorCode = "unknown_variable"
	ErrorMissingOperator ErrorCode = "missing_operator"
	ErrorMissingTerm     ErrorCode = "missing_term"
	ErrorTooLong         ErrorCode = "too_long"
	ErrorCycle           ErrorCode = "cycle"
	ErrorNeedsCost       ErrorCode = "needs_cost"
	ErrorNegative        ErrorCode = "negative"
	ErrorTooLarge        ErrorCode = "too_large"
)

// Error is a mistake of whoever wrote the formula.
type Error struct {
	Code ErrorCode
	// Text is the part of the formula that is wrong, if it is a part of it.
	Text string
}

func (e *Error) Error() string {
	if e.Text == "" {
		return "formula: " + string(e.Code)
	}
	return fmt.Sprintf("formula: %s at %q", e.Code, e.Text)
}

// TokenKind says what a piece of the text is.
type TokenKind string

const (
	TokenSpace    TokenKind = "space"
	TokenOperator TokenKind = "operator"
	TokenAmount   TokenKind = "amount"
	TokenPercent  TokenKind = "percent"
	TokenVariable TokenKind = "variable"
	// TokenUnknown is a name that no variable has.
	TokenUnknown TokenKind = "unknown"
	TokenInvalid TokenKind = "invalid"
)

// Token is a piece of the text of a formula.
type Token struct {
	Text       string
	Kind       TokenKind
	VariableID string
}

// Parse reads what the user wrote. find returns the ID of the variable with a name.
//
// The tokens are always the whole text, piece by piece, even if there is an error, so
// that it can be painted while it is being written. The error is an *Error, the first
// that is found from left to right.
func Parse(text string, find func(name string) (id string, ok bool)) ([]Token, Formula, error) {
	if utf8.RuneCountInString(text) > maxTextChars {
		return []Token{{Text: text, Kind: TokenInvalid}}, Formula{}, &Error{Code: ErrorTooLong}
	}

	var (
		tokens   []Token
		terms    []term
		firstErr *Error
		operator string
		// A formula may start with a sign, and needs one between terms.
		expectsTerm = true
	)
	fail := func(code ErrorCode, at string) {
		if firstErr == nil {
			firstErr = &Error{Code: code, Text: at}
		}
	}
	for rest := text; rest != ""; {
		token := nextToken(rest)
		rest = rest[len(token.Text):]

		var value int64
		switch token.Kind {
		case TokenAmount, TokenPercent:
			var ok bool
			if value, ok = parseNumber(token); !ok {
				fail(ErrorInvalidNumber, token.Text)
				token.Kind = TokenInvalid
			}
		case TokenVariable:
			if id, ok := find(token.Text); ok {
				token.VariableID = id
			} else {
				fail(ErrorUnknownVariable, token.Text)
				token.Kind = TokenUnknown
			}
		case TokenInvalid:
			fail(ErrorUnexpected, token.Text)
		}
		tokens = append(tokens, token)

		switch token.Kind {
		case TokenSpace:
		case TokenOperator:
			if expectsTerm && (operator != "" || len(terms) > 0) {
				fail(ErrorMissingTerm, operator)
			}
			operator, expectsTerm = token.Text, true
		default:
			if !expectsTerm {
				fail(ErrorMissingOperator, token.Text)
			}
			terms = append(terms, term{
				kind:       termKinds[token.Kind],
				negative:   operator != "" && operator != "+",
				value:      value,
				variableID: token.VariableID,
			})
			operator, expectsTerm = "", false
		}
	}
	if len(terms) == 0 && operator == "" {
		fail(ErrorEmpty, "")
	} else if expectsTerm {
		fail(ErrorMissingTerm, operator)
	}
	if len(terms) > maxTerms {
		fail(ErrorTooLong, "")
	}
	if firstErr != nil {
		return tokens, Formula{}, firstErr
	}
	return tokens, Formula{terms}, nil
}

var termKinds = map[TokenKind]termKind{
	TokenAmount:   amountTerm,
	TokenPercent:  percentTerm,
	TokenVariable: variableTerm,
}

// nextToken returns the piece at the start of a text that is not empty. Numbers and
// names are only told apart here: Parse checks whether they are right.
func nextToken(text string) Token {
	first, size := utf8.DecodeRuneInString(text)
	length, kind := size, TokenInvalid
	switch {
	case unicode.IsSpace(first):
		length, kind = spanOf(text, unicode.IsSpace), TokenSpace
	case first == '+' || first == '-' || first == '−':
		kind = TokenOperator
	case isDigit(first):
		length, kind = spanOf(text, isNumberPart), TokenAmount
		if after := length + spanOf(text[length:], unicode.IsSpace); strings.HasPrefix(text[after:], "%") {
			length, kind = after+1, TokenPercent
		}
	case first == '%':
		start := size + spanOf(text[size:], unicode.IsSpace)
		if digits := spanOf(text[start:], isNumberPart); digits > 0 {
			length, kind = start+digits, TokenPercent
		}
	case isNameStart(first):
		length, kind = spanOf(text, isNamePart), TokenVariable
	}
	return Token{Text: text[:length], Kind: kind}
}

// spanOf returns how many bytes at the start of the text are accepted.
func spanOf(text string, accepts func(rune) bool) int {
	if end := strings.IndexFunc(text, func(r rune) bool { return !accepts(r) }); end >= 0 {
		return end
	}
	return len(text)
}

func isDigit(r rune) bool      { return r >= '0' && r <= '9' }
func isNumberPart(r rune) bool { return isDigit(r) || r == '.' || r == ',' }
func isNameStart(r rune) bool  { return r == '_' || unicode.IsLetter(r) }

// isNamePart also accepts the accents that some systems write apart from their letter.
func isNamePart(r rune) bool {
	return isNameStart(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
}

// IsName reports whether a variable can have the name.
func IsName(name string) bool {
	first, _ := utf8.DecodeRuneInString(name)
	return isNameStart(first) && spanOf(name, isNamePart) == len(name)
}

// number accepts groups of three digits, or none, and up to two decimals. A point and a
// comma are valid for either, since the numpad writes one or the other: 1.500 and 1,500
// are one thousand five hundred, and 100.56 and 100,56 have cents.
var number = regexp.MustCompile(`^([1-9]\d{0,2}(?:[.,]\d{3})+|\d+)(?:[.,](\d{1,2}))?$`)

// parseNumber returns the number of a token in hundredths.
func parseNumber(token Token) (int64, bool) {
	match := number.FindStringSubmatch(strings.TrimFunc(token.Text, func(r rune) bool {
		return r == '%' || unicode.IsSpace(r)
	}))
	if match == nil {
		return 0, false
	}
	digits := strings.NewReplacer(".", "", ",", "").Replace(match[1]) + (match[2] + "00")[:2]
	value, err := strconv.ParseInt(digits, 10, 64)
	limit := int64(MaxCents)
	if token.Kind == TokenPercent {
		limit = maxBasisPoints
	}
	return value, err == nil && value <= limit
}

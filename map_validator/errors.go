package map_validator

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
)

// DefaultMaxErrors is the error limit of RunValidateAll and ValidateJSONAll when
// maxErrors is zero or negative.
const DefaultMaxErrors = 100

// FieldError is one error together with the place of the value that caused it.
type FieldError struct {
	// Path points to the value, e.g. "address.city", "items[2].name" or "tags[1]".
	// A key that is empty or contains a dot, bracket, quote, backslash, space or
	// control character is quoted: `["x.y"]`.
	Path string
	// Code names the kind of error, e.g. CodeTooLong.
	Code ErrorCode
	Err  error
}

func (e *FieldError) Error() string {
	if e.Err == nil {
		return "validation failed"
	}
	return e.Err.Error()
}

func (e *FieldError) Unwrap() error { return e.Err }

// ValidationErrors holds the errors found by RunValidateAll, in a stable order.
type ValidationErrors struct {
	Errors []*FieldError
	// Truncated is true when there were more errors than the limit.
	Truncated bool
}

// Error returns the message of the first error, the same text that RunValidate
// returns. Loop over Errors to get them all.
func (e *ValidationErrors) Error() string {
	if len(e.Errors) == 0 {
		return "validation failed"
	}
	return e.Errors[0].Error()
}

// Unwrap lets errors.Is and errors.As look at every collected error.
func (e *ValidationErrors) Unwrap() []error {
	errs := make([]error, len(e.Errors))
	for i, fieldErr := range e.Errors {
		errs[i] = fieldErr
	}
	return errs
}

// errLimitReached stops a collecting run. It never reaches the caller.
var errLimitReached = errors.New("error limit reached")

// errorCollector gathers the errors of one RunValidateAll call. A nil collector
// means fail-fast mode: add hands the error back, which ends the run.
type errorCollector struct {
	max    int
	result ValidationErrors
	// invalid is set once a value fails validation. Manipulators and unique
	// checks expect valid values, so they are skipped from then on.
	invalid bool
}

func newErrorCollector(maxErrors int) *errorCollector {
	if maxErrors <= 0 {
		maxErrors = DefaultMaxErrors
	}
	return &errorCollector{max: maxErrors}
}

// add stores err and returns nil when the run may go on.
func (c *errorCollector) add(path *pathNode, err error) error {
	if c == nil || err == errLimitReached {
		return err
	}
	if len(c.result.Errors) >= c.max {
		c.result.Truncated = true
		return errLimitReached
	}
	code := CodeOf(err)
	if code == "" {
		code = CodeCustom
	}
	c.result.Errors = append(c.result.Errors, &FieldError{Path: path.String(), Code: code, Err: err})
	return nil
}

func (c *errorCollector) count() int {
	if c == nil {
		return 0
	}
	return len(c.result.Errors)
}

// err returns nil when nothing was collected.
func (c *errorCollector) err() error {
	if c.count() == 0 {
		return nil
	}
	return &c.result
}

// pathNode is one step of a path. Steps are linked so that the text is only
// built for values that fail.
type pathNode struct {
	parent *pathNode
	key    string
	index  int // used when isItem
	isItem bool
}

func (p *pathNode) String() string {
	var nodes []*pathNode
	for node := p; node != nil; node = node.parent {
		nodes = append(nodes, node)
	}
	var sb strings.Builder
	for i := len(nodes) - 1; i >= 0; i-- {
		node := nodes[i]
		switch {
		case node.isItem:
			sb.WriteString("[" + strconv.Itoa(node.index) + "]")
		case !isPlainKey(node.key):
			sb.WriteString("[" + strconv.Quote(node.key) + "]")
		default:
			if sb.Len() > 0 {
				sb.WriteByte('.')
			}
			sb.WriteString(node.key)
		}
	}
	return sb.String()
}

// isPlainKey reports whether a key can stand in a path without quotes.
func isPlainKey(key string) bool {
	return key != "" && strings.IndexFunc(key, func(r rune) bool {
		return strings.ContainsRune(`.[]"\`, r) || unicode.IsSpace(r) || !unicode.IsPrint(r)
	}) < 0
}

// fail reports a validation error at path. A non-nil result ends the run.
func (s *wrapperRunState) fail(path *pathNode, err error) error {
	if s != nil && s.inDefault {
		err = asRuleError(err)
	}
	if s == nil || s.errs == nil {
		return err
	}
	s.errs.invalid = true
	return s.errs.add(path, err)
}

// at returns the path of a key in this scope, or nil in fail-fast mode.
func (s *wrapperRunState) at(key string) *pathNode {
	if s == nil || s.errs == nil {
		return nil
	}
	return &pathNode{parent: s.path, key: key}
}

// item returns the path of a list element, or nil in fail-fast mode.
func (p *pathNode) item(index int) *pathNode {
	if p == nil {
		return nil
	}
	return &pathNode{parent: p, index: index, isItem: true}
}

func (s *wrapperRunState) errorCount() int {
	if s == nil {
		return 0
	}
	return s.errs.count()
}

// scope returns a fresh state for the object at path.
func (s *wrapperRunState) scope(path *pathNode) *wrapperRunState {
	inner := newWrapperRunState()
	if s != nil {
		inner.errs, inner.path, inner.inDefault, inner.afterChecks = s.errs, path, s.inDefault, s.afterChecks
	}
	return inner
}

// finishChain runs the manipulators and unique checks of a validated chain.
func finishChain(chain ChainerType, errs *errorCollector) error {
	if errs == nil {
		if err := chain.GetResult().RunManipulator(); err != nil {
			return err
		}
		chain.GetResult().RunUniqueChecker()
		for _, err := range chain.GetResult().GetErrors() {
			if err != nil {
				return err
			}
		}
		return nil
	}
	if errs.invalid {
		return nil
	}
	root := chain.(*chainState)
	before := errs.count()
	if err := root.collectManipulate(errs); err != nil {
		return err
	}
	if errs.count() > before {
		// unique checks compare manipulated values
		return nil
	}
	root.RunUniqueChecker()
	return root.collectUniqueErrors(errs)
}

// collectManipulate is runManipulate, except that it goes on after an error.
func (cs *chainState) collectManipulate(errs *errorCollector) error {
	if cs.value != nil && cs.manipulator != nil {
		value, err := (*cs.manipulator)(cs.value)
		if err != nil {
			if err = errs.add(cs.path, err); err != nil {
				return err
			}
		} else {
			cs.value = value
		}
	}
	for _, child := range cs.children {
		if err := child.collectManipulate(errs); err != nil {
			return err
		}
	}
	return nil
}

// collectUniqueErrors reports the first unique error of every field.
func (cs *chainState) collectUniqueErrors(errs *errorCollector) error {
	if len(cs.errs) > 0 {
		if err := errs.add(cs.path, cs.errs[0]); err != nil {
			return err
		}
	}
	for _, child := range cs.children {
		if err := child.collectUniqueErrors(errs); err != nil {
			return err
		}
	}
	return nil
}

package chezmoi

import (
	"bytes"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"

	"chezmoi.io/chezmoi/v2/internal/chezmoiset"
)

// attributesName is the name of a file that sets attributes of the targets of
// the files below its directory, so that their source names need no prefix
// for them.
const attributesName = cheznousPrefix + "attributes"

// A targetAttribute is an attribute of a target that an attributes file can
// set.
type targetAttribute int

const (
	targetAttributeEmpty targetAttribute = iota
	targetAttributeExecutable
	targetAttributePrivate
	targetAttributeReadOnly
)

// targetAttributesByName maps each attribute's name, which is its prefix
// without the trailing underscore, to the attribute.
var targetAttributesByName = map[string]targetAttribute{
	strings.TrimSuffix(emptyPrefix, "_"):      targetAttributeEmpty,
	strings.TrimSuffix(executablePrefix, "_"): targetAttributeExecutable,
	strings.TrimSuffix(privatePrefix, "_"):    targetAttributePrivate,
	strings.TrimSuffix(readOnlyPrefix, "_"):   targetAttributeReadOnly,
}

// dirTargetAttributes are the attributes that an attributes file can set for a
// directory: those of its prefixes that change only its permissions.
var dirTargetAttributes = chezmoiset.New(targetAttributePrivate, targetAttributeReadOnly)

// An attributeRule is one attribute that one line of an attributes file sets
// or unsets. As in .gitignore, a pattern that ends in a slash matches only
// directories; as in .gitattributes, any other pattern matches only files.
type attributeRule struct {
	origin           string
	sourceDirRelPath string
	inHomeDir        bool
	pattern          string
	matchesDirs      bool
	attribute        targetAttribute
	set              bool
}

// covers returns whether r applies to the files in the source directory
// sourceDirRelPath: those in the attributes file's directory and below it,
// except that one outside the ~ directory does not apply inside it.
func (r *attributeRule) covers(sourceDirRelPath string) bool {
	if isInHomeDir(NewSourceRelDirPath(sourceDirRelPath)) != r.inHomeDir {
		return false
	}
	return r.sourceDirRelPath == "." ||
		sourceDirRelPath == r.sourceDirRelPath ||
		strings.HasPrefix(sourceDirRelPath, r.sourceDirRelPath+"/")
}

// addAttributes adds the rules of the attributes file at sourceAbsPath, in the
// source directory parentSourceRelPath, to s.
func (s *SourceState) addAttributes(sourceAbsPath AbsPath, parentSourceRelPath SourceRelPath) error {
	data, err := s.executeTemplate(sourceAbsPath)
	if err != nil {
		return err
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	targetDirRelPath, err := s.targetRelPath(parentSourceRelPath.Dir(), "")
	if err != nil {
		return err
	}
	sourceDirRelPath := path.Clean(parentSourceRelPath.String())
	inHomeDir := isInHomeDir(NewSourceRelDirPath(sourceDirRelPath))
	sourceRelPath := sourceAbsPath.MustTrimDirPrefix(s.sourceDirAbsPath)
	lineNumber := 0
	for line := range bytes.Lines(data) {
		lineNumber++
		relPattern, fields, err := splitAttributesLine(string(line))
		switch {
		case err != nil:
			return fmt.Errorf("%s:%d: %w", sourceAbsPath, lineNumber, err)
		case relPattern == "":
			continue
		}
		relPattern, matchesDirs := strings.CutSuffix(relPattern, "/")
		if _, err := NewUntrustedRelPath(relPattern); err != nil {
			return fmt.Errorf("%s:%d: %w", sourceAbsPath, lineNumber, err)
		}
		pattern := targetDirRelPath.JoinString(relPattern).String()
		if !doublestar.ValidatePattern(pattern) {
			return fmt.Errorf("%s:%d: %s: invalid pattern", sourceAbsPath, lineNumber, relPattern)
		}
		if len(fields) == 0 {
			return fmt.Errorf("%s:%d: %s: no attributes", sourceAbsPath, lineNumber, relPattern)
		}
		for _, field := range fields {
			name, unset := strings.CutPrefix(field, "-")
			attribute, ok := targetAttributesByName[name]
			if !ok {
				return fmt.Errorf(
					"%s:%d: %s: not an attribute that %s can set",
					sourceAbsPath,
					lineNumber,
					name,
					attributesName,
				)
			}
			if matchesDirs && !dirTargetAttributes.Contains(attribute) {
				return fmt.Errorf("%s:%d: %s: not an attribute of a directory", sourceAbsPath, lineNumber, name)
			}
			s.attributeRules = append(s.attributeRules, attributeRule{
				origin:           fmt.Sprintf("%s:%d", sourceRelPath, lineNumber),
				sourceDirRelPath: sourceDirRelPath,
				inHomeDir:        inHomeDir,
				pattern:          pattern,
				matchesDirs:      matchesDirs,
				attribute:        attribute,
				set:              !unset,
			})
		}
	}
	return nil
}

// splitAttributesLine returns the pattern and the attributes of line, a line
// of an attributes file, or an empty pattern for a blank line or a comment. As
// in .gitattributes, a pattern that begins with a double quote is quoted, here
// as a Go string, so that it can contain whitespace and #.
func splitAttributesLine(line string) (string, []string, error) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, `"`) {
		fields := strings.Fields(commentRegexpFunc().ReplaceAllString(line, ""))
		if len(fields) == 0 {
			return "", nil, nil
		}
		return fields[0], fields[1:], nil
	}
	quotedPattern, err := strconv.QuotedPrefix(line)
	if err != nil {
		return "", nil, fmt.Errorf("%s: invalid quoted pattern", line)
	}
	pattern, err := strconv.Unquote(quotedPattern)
	if err != nil {
		return "", nil, fmt.Errorf("%s: invalid quoted pattern", quotedPattern)
	}
	if pattern == "" {
		return "", nil, fmt.Errorf("%s: empty pattern", quotedPattern)
	}
	rest := line[len(quotedPattern):]
	if first, _ := utf8.DecodeRuneInString(rest); rest != "" && !unicode.IsSpace(first) {
		return "", nil, fmt.Errorf("%s: no whitespace after the quoted pattern", quotedPattern)
	}
	return pattern, strings.Fields(commentRegexpFunc().ReplaceAllString(rest, "")), nil
}

// matchingAttributeRules returns, for each attribute, the rule that decides it
// for targetRelPath, a directory when isDir, whose source is in the source
// directory sourceDirRelPath. That is the last matching rule, because the rules
// of a file are added in order and an attributes file is read before the
// entries in its directory and below it.
func (s *SourceState) matchingAttributeRules(
	sourceDirRelPath SourceRelPath,
	targetRelPath RelPath,
	isDir bool,
) map[targetAttribute]*attributeRule {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	sourceDir := path.Clean(sourceDirRelPath.String())
	rules := make(map[targetAttribute]*attributeRule)
	for i := range s.attributeRules {
		rule := &s.attributeRules[i]
		if rule.matchesDirs != isDir || !rule.covers(sourceDir) {
			continue
		}
		if ok, _ := doublestar.Match(rule.pattern, targetRelPath.String()); ok {
			rules[rule.attribute] = rule
		}
	}
	return rules
}

// AttributeSetBy returns where an attributes file sets the attribute name for
// targetRelPath, a directory when isDir, whose source is in the source
// directory sourceDirRelPath, and whether one does.
func (s *SourceState) AttributeSetBy(
	sourceDirRelPath SourceRelPath,
	targetRelPath RelPath,
	isDir bool,
	name string,
) (string, bool) {
	attribute, ok := targetAttributesByName[name]
	if !ok {
		return "", false
	}
	rule, ok := s.matchingAttributeRules(sourceDirRelPath, targetRelPath, isDir)[attribute]
	if !ok || !rule.set {
		return "", false
	}
	return rule.origin, true
}

// TargetFileAttr returns fileAttr, the attributes from the name of a file in
// the source directory sourceDirRelPath, with the attributes that attributes
// files set for its target targetRelPath. A prefix in the name wins over an
// attributes file that unsets it.
func (s *SourceState) TargetFileAttr(sourceDirRelPath SourceRelPath, targetRelPath RelPath, fileAttr FileAttr) FileAttr {
	s.addRuleAttributes(sourceDirRelPath, targetRelPath, false, fileAttr.targetAttributeField)
	return fileAttr
}

// sourceFileAttr returns fileAttr without the attributes that attributes files
// set for targetRelPath, whose source is in the source directory
// sourceDirRelPath, so that its source name has no prefix for them.
func (s *SourceState) sourceFileAttr(sourceDirRelPath SourceRelPath, targetRelPath RelPath, fileAttr FileAttr) FileAttr {
	s.removeRuleAttributes(sourceDirRelPath, targetRelPath, false, fileAttr.targetAttributeField)
	return fileAttr
}

// targetDirAttr is TargetFileAttr for a directory.
func (s *SourceState) targetDirAttr(sourceDirRelPath SourceRelPath, targetRelPath RelPath, dirAttr DirAttr) DirAttr {
	s.addRuleAttributes(sourceDirRelPath, targetRelPath, true, dirAttr.targetAttributeField)
	return dirAttr
}

// sourceDirAttr is sourceFileAttr for a directory.
func (s *SourceState) sourceDirAttr(sourceDirRelPath SourceRelPath, targetRelPath RelPath, dirAttr DirAttr) DirAttr {
	s.removeRuleAttributes(sourceDirRelPath, targetRelPath, true, dirAttr.targetAttributeField)
	return dirAttr
}

// addRuleAttributes sets each field, as field returns it for its attribute,
// that a rule sets, and leaves set each field that a prefix set.
func (s *SourceState) addRuleAttributes(
	sourceDirRelPath SourceRelPath,
	targetRelPath RelPath,
	isDir bool,
	field func(targetAttribute) *bool,
) {
	for attribute, rule := range s.matchingAttributeRules(sourceDirRelPath, targetRelPath, isDir) {
		if field := field(attribute); field != nil {
			*field = *field || rule.set
		}
	}
}

// removeRuleAttributes clears each field, as field returns it for its
// attribute, that a rule sets.
func (s *SourceState) removeRuleAttributes(
	sourceDirRelPath SourceRelPath,
	targetRelPath RelPath,
	isDir bool,
	field func(targetAttribute) *bool,
) {
	for attribute, rule := range s.matchingAttributeRules(sourceDirRelPath, targetRelPath, isDir) {
		if field := field(attribute); field != nil && rule.set {
			*field = false
		}
	}
}

// targetAttributeField returns da's field for attribute, or nil when a
// directory has no prefix for it that an attributes file can set.
func (da *DirAttr) targetAttributeField(attribute targetAttribute) *bool {
	switch attribute {
	case targetAttributePrivate:
		return &da.Private
	case targetAttributeReadOnly:
		return &da.ReadOnly
	case targetAttributeEmpty, targetAttributeExecutable:
		return nil
	}
	return nil
}

// targetAttributeField returns fa's field for attribute, or nil when fa's type
// has no prefix for it.
func (fa *FileAttr) targetAttributeField(attribute targetAttribute) *bool {
	switch fa.Type {
	case SourceFileTypeCreate, SourceFileTypeFile, SourceFileTypeModify:
	case SourceFileTypeRemove, SourceFileTypeScript, SourceFileTypeSymlink:
		return nil
	}
	switch attribute {
	case targetAttributeEmpty:
		if fa.Type == SourceFileTypeModify {
			return nil
		}
		return &fa.Empty
	case targetAttributeExecutable:
		return &fa.Executable
	case targetAttributePrivate:
		return &fa.Private
	case targetAttributeReadOnly:
		return &fa.ReadOnly
	}
	return nil
}

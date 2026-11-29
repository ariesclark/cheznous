package chezmoi

import (
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestSplitAttributesLine(t *testing.T) {
	for _, tc := range []struct {
		name               string
		line               string
		expectedPattern    string
		expectedAttributes []string
		expectedErr        string
	}{
		{
			name:               "unquoted",
			line:               "  .config/*  readonly -private  \n",
			expectedPattern:    ".config/*",
			expectedAttributes: []string{"readonly", "-private"},
		},
		{
			name: "comment",
			line: "# ** readonly\n",
		},
		{
			name:               "trailing_comment",
			line:               "** readonly # all of them\n",
			expectedPattern:    "**",
			expectedAttributes: []string{"readonly"},
		},
		{
			name:               "quoted_with_whitespace_and_hash",
			line:               "\"AppData/Roaming/GitHub CLI/notes #1\" -readonly # gh writes it\n",
			expectedPattern:    "AppData/Roaming/GitHub CLI/notes #1",
			expectedAttributes: []string{"-readonly"},
		},
		{
			name:               "quoted_with_escapes",
			line:               `"say \"hi\"\tnow" readonly`,
			expectedPattern:    "say \"hi\"\tnow",
			expectedAttributes: []string{"readonly"},
		},
		{
			name:            "quoted_without_attributes",
			line:            `"a b"`,
			expectedPattern: "a b",
		},
		{
			name:        "unterminated",
			line:        `"a b readonly`,
			expectedErr: `"a b readonly: invalid quoted pattern`,
		},
		{
			name:        "no_whitespace_after_quote",
			line:        `"a b"readonly`,
			expectedErr: `"a b": no whitespace after the quoted pattern`,
		},
		{
			name:        "empty_quoted",
			line:        `"" readonly`,
			expectedErr: `"": empty pattern`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pattern, attributes, err := splitAttributesLine(tc.line)
			if tc.expectedErr != "" {
				assert.EqualError(t, err, tc.expectedErr)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.expectedPattern, pattern)
			assert.Equal(t, len(tc.expectedAttributes), len(attributes))
			for i, attribute := range tc.expectedAttributes {
				assert.Equal(t, attribute, attributes[i])
			}
		})
	}
}

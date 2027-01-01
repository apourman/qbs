package domain_test

import (
	"slices"
	"testing"

	"github.com/apourman/qbs/core/lanes/domain"
)

func TestWorkInAFolderThatGitTakesForARepository(t *testing.T) {
	for name, c := range map[string]struct {
		had, changed []string
		refused      bool
	}{
		"a folder among the code":             {nil, []string{"src/HEAD", "src/objects/a", "src/refs/a"}, true},
		"one further in":                      {nil, []string{"a/b/c/HEAD", "a/b/c/objects/a", "a/b/c/refs/a"}, true},
		"the top of the project":              {nil, []string{"HEAD", "objects/a", "refs/a"}, true},
		"files in the place of the folders":   {nil, []string{"src/HEAD", "src/objects", "src/refs"}, true},
		"one that says where the rest is":     {nil, []string{"src/HEAD", "src/commondir"}, true},
		"other letters":                       {nil, []string{"src/Head", "src/OBJECTS/a", "src/Refs/a"}, true},
		"names that Windows trims":            {nil, []string{"src/HEAD.", "src/objects /a", "src/refs. ./a"}, true},
		"one folder by several names":         {nil, []string{"src/HEAD", "Src/objects/a", "src./refs/a"}, true},
		"a letter with two small forms":       {nil, []string{"οδός/HEAD", "οδόσ/objects/a", "ΟΔΌΣ/refs/a"}, true},
		"a short name of Windows":             {nil, []string{"long folder/HEAD", "LONGFO~1/objects/a", "long folder/refs/a"}, true},
		"the rest beside a short name":        {[]string{"LONGFO~1/objects/a"}, []string{"long folder/HEAD", "long folder/refs/a"}, true},
		"what one has, by a short name":       {[]string{"long folder/HEAD", "long folder/objects/a", "long folder/refs/a"}, []string{"LONGFO~1/config"}, true},
		"the last part":                       {[]string{"src/objects/a", "src/refs/a"}, []string{"src/HEAD"}, true},
		"a file deep in one that was there":   {[]string{"it/HEAD", "it/objects/a", "it/refs/a"}, []string{"it/hooks/more/a"}, true},
		"a file beside one that was there":    {[]string{"it/HEAD", "it/objects/a", "it/refs/a"}, []string{"a", "item/a", "src/it/a"}, false},
		"a name that is not in UTF-8":         {nil, []string{"\x80/HEAD", "80/objects/a", "80/refs/a"}, true},
		"the rest beside such a name":         {[]string{"\xe9/objects/a"}, []string{"é/HEAD", "é/refs/a"}, true},
		"empty folders":                       {[]string{"src/objects/", "src/refs/"}, []string{"src/HEAD"}, true},
		"a folder called head":                {nil, []string{"models/head/a", "models/objects/a", "models/refs/a"}, false},
		"a folder called commondir":           {nil, []string{"src/HEAD", "src/commondir/a"}, false},
		"the parts in several folders":        {nil, []string{"a/HEAD", "b/objects/a", "b/refs/a", "c/commondir"}, false},
		"one part inside another":             {nil, []string{"src/HEAD", "src/objects/refs/a"}, false},
		"names that are only like them":       {nil, []string{"src/HEAD.md", "src/objects/a", "src/refs/a", "src/head_test.go"}, false},
		"no HEAD":                             {nil, []string{"src/objects/a", "src/refs/a", "src/config", "src/commondir"}, false},
		"a short name and nothing of one":     {nil, []string{"old~1/a", "src/objects/a"}, false},
		"a name with a ~ that is not a short": {[]string{"it/HEAD", "it/objects/a", "it/refs/a"}, []string{"~posts/a", "a~/b", "notes~1"}, false},
	} {
		if refusal := domain.RepositoryRefusal(slices.Concat(c.had, c.changed), c.changed); (refusal != "") != c.refused {
			t.Errorf("%s: %q", name, refusal)
		}
	}
}

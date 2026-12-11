package task

import (
	"strconv"
	"strings"

	"github.com/airiclenz/capcom/store"
)

// The shape of a generated id: capcom refuses an id longer than maxIDLength
// characters or of more than four words, and a numeric suffix counts as a
// word, so a base holds at most idWordCount words.
const (
	maxIDLength     = 40
	idWordCount     = 3
	idWordSeparator = "-"
)

// fallbackIDBase is the base of the ids made for a title with no usable word;
// it always takes a numeric suffix.
const fallbackIDBase = "task"

// generateID returns the base of the ids made for a task titled title: its
// first three words that hold a letter or digit of a-z or 0-9, lowercased,
// each reduced to those characters and joined with hyphens, cut to
// maxIDLength characters without a trailing hyphen. A title with no such
// word gets fallbackIDBase.
func generateID(title string) string {
	words := make([]string, 0, idWordCount)
	for _, field := range strings.Fields(strings.ToLower(title)) {
		word := strings.Map(keepIDCharacter, field)
		if word == "" {
			continue
		}
		words = append(words, word)
		if len(words) == idWordCount {
			break
		}
	}
	if len(words) == 0 {
		return fallbackIDBase
	}
	return cutID(strings.Join(words, idWordSeparator), maxIDLength)
}

// idCandidate returns the id to try at attempt, counting from 0, for a task
// whose id base is base: base itself first when it is usable bare, then base
// with the suffixes -2, -3 and on; a base not usable bare, such as
// fallbackIDBase, takes -1, -2 and on. The base is cut so the id stays within
// maxIDLength characters.
func idCandidate(base string, attempt int) string {
	if attempt == 0 && isUsableBare(base) {
		return base
	}
	suffix := idWordSeparator + strconv.Itoa(attempt+1)
	return cutID(base, maxIDLength-len(suffix)) + suffix
}

// isUsableBare reports whether base can be an id without a suffix: it is not
// fallbackIDBase and the store accepts it as an id.
func isUsableBare(base string) bool {
	return base != fallbackIDBase && store.ValidID(base) == nil
}

// cutID cuts id, which holds only ASCII characters, to at most length
// characters and trims the hyphens the cut leaves at its end.
func cutID(id string, length int) string {
	if len(id) > length {
		id = id[:length]
	}
	return strings.TrimRight(id, idWordSeparator)
}

// keepIDCharacter keeps r when an id word may hold it, a-z or 0-9, and drops
// it otherwise.
func keepIDCharacter(r rune) rune {
	isLowerCaseLetter := r >= 'a' && r <= 'z'
	isDigit := r >= '0' && r <= '9'
	if isLowerCaseLetter || isDigit {
		return r
	}
	return -1
}

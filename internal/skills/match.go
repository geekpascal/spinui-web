package skills

import (
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// maxMatched is how many skills a request can be matched with.
const maxMatched = 5

// skillStopWords are common English and prompt glue words ignored when a task
// is matched with skills: they say nothing about what the task is about.
var skillStopWords = wordSet(`
	a an and are as at be been being but by did do does doing done for from get give go got had has have he her
	here his how i if in into is it its just let like me more most much my no not now of on only or our out over
	own she so some such than that the their them then there these they thing things this those through to too up
	us very was way we well were what when where which while who why will with would you your yourself

	about after all also any anything before best better both can could currently during each either else etc even
	every first good great help including instead know many may might must need needs new next other please rather
	same see should show something time try want wants whenever whether without

	add app apply application ask asked asks build change code content create data error file files fix folder folders
	list local make page pages project remove request requests section server site support task tasks text update use
	used user users uses using version web website work working works write

	don doesn isn ll re ve
`)

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// skillTokens counts the meaningful words in s.
func skillTokens(s string) map[string]int {
	out := map[string]int{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) {
		if len(w) < 2 || skillStopWords[w] {
			continue
		}
		// Lightweight plural normalization ("components" -> "component").
		if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		out[w]++
	}
	return out
}

// exclusionRE finds a sentence that says when not to use a skill.
var exclusionRE = regexp.MustCompile(`(?i)\b(do not|don't|never|not)\s+(use|trigger|load|apply|for)\b|^\W*skip\b`)

// sentenceRE ends a sentence: a full stop before a space, or a line break.
var sentenceRE = regexp.MustCompile(`[.!?;]\s+|\n+`)

// positiveDescription is a description without its "do not use for …"
// sentences, whose words name exactly the tasks the skill isn't for.
func positiveDescription(desc string) string {
	var keep []string
	for _, sentence := range sentenceRE.Split(desc, -1) {
		if !exclusionRE.MatchString(sentence) {
			keep = append(keep, sentence)
		}
	}
	return strings.Join(keep, "\n")
}

// mentions reports whether text holds phrase as whole words.
func mentions(text, phrase string) bool {
	for from := 0; phrase != ""; {
		i := strings.Index(text[from:], phrase)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(phrase)
		if (start == 0 || !isWordByte(text[start-1])) && (end == len(text) || !isWordByte(text[end])) {
			return true
		}
		from = start + 1
	}
	return false
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

// rarity weighs words by how few of the installed skills use them: 1 for a
// word only one description has, near 0 for a word most of them have.
type rarity struct {
	skills int
	uses   map[string]int
}

func (r rarity) of(word string) float64 {
	idf := func(uses int) float64 { return math.Log(float64(r.skills+1) / (float64(uses) + 0.5)) }
	return max(idf(max(r.uses[word], 1))/idf(1), 0)
}

// What it takes for a skill to match on its description alone, and when the
// task also has one of the words in its name. One point is one word that no
// other skill's description has, used once. Both rise with a task of more than
// longTask words, such as a pasted page: it shares words with everything.
const (
	descriptionMatch = 1.75
	partNameMatch    = 0.8
	longTask         = 20
)

// MatchForTask ranks installed skills relevant to task and returns the top
// matches. A skill matches when the task names it or one of its triggers, or
// when it shares enough words with its description, counting words few skills
// use for more. A wrong match costs more than a missed one: the agent is told
// to load matched skills first, and it still sees the full list either way.
func MatchForTask(list []Skill, task string) []Skill {
	lowerTask := strings.ToLower(strings.TrimSpace(task))
	taskToks := skillTokens(task)
	if len(list) == 0 || len(taskToks) == 0 {
		return nil
	}

	descs := make([]map[string]int, len(list))
	words := rarity{skills: len(list), uses: map[string]int{}}
	total := 0
	for i, sk := range list {
		descs[i] = skillTokens(positiveDescription(sk.Description))
		total += len(descs[i])
		for tok := range descs[i] {
			words.uses[tok]++
		}
	}
	length := max(float64(len(taskToks))/longTask, 1)
	average := max(float64(total)/float64(len(list)), 1)

	type scored struct {
		sk    Skill
		score float64
	}
	var matches []scored
	for i, sk := range list {
		name := strings.ToLower(sk.Name)
		named := mentions(lowerTask, name) || mentions(lowerTask, strings.ReplaceAll(name, "-", " "))
		nameToks := skillTokens(name)
		nameHits := 0
		for tok := range nameToks {
			if taskToks[tok] > 0 {
				nameHits++
			}
		}
		named = named || (len(nameToks) > 1 && nameHits == len(nameToks))

		triggers := 0
		for _, tr := range sk.Triggers {
			if mentions(lowerTask, strings.ToLower(strings.TrimSpace(tr))) {
				triggers++
			}
		}

		shared := 0.0
		for tok, uses := range descs[i] {
			if taskToks[tok] > 0 {
				// A word the description keeps coming back to is its subject.
				shared += words.of(tok) * (1 + math.Log2(float64(uses)))
			}
		}
		// A long description shares words with most tasks by chance.
		shared /= max(0.5+0.5*float64(len(descs[i]))/average, 1)

		if !named && triggers == 0 && shared < descriptionMatch*length && (nameHits == 0 || shared < partNameMatch*length) {
			continue
		}
		score := shared + float64(nameHits) + 4*float64(triggers)
		if named {
			score += 8
		}
		for _, f := range sk.Files { // bundled files, such as charts.md
			for tok := range skillTokens(strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))) {
				if taskToks[tok] > 0 {
					score += 0.5
				}
			}
		}
		if sk.Scope == "project" {
			score++ // slight preference for project-local skills
		}
		matches = append(matches, scored{sk: sk, score: score})
	}

	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].sk.Name < matches[j].sk.Name
	})
	out := make([]Skill, 0, maxMatched)
	for _, m := range matches[:min(len(matches), maxMatched)] {
		out = append(out, m.sk)
	}
	return out
}

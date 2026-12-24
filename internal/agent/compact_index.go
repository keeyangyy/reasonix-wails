package agent

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"reasonix/internal/provider"
)

// A digest carries what the fold changed and what failed; everything else
// becomes prose or nothing, and the model cannot tell which. A turn index line
// says what prose cannot: who spoke, and where that turn still is.

// The heading carries its own legend; a separate explanatory line would be
// fixed overhead on every digest for the rest of the session.
const indexSectionHeading = "## Folded work index (#n = transcript position)"

// legacyHostNoticePrefix is how host runtime notices opened before messages
// carried a durable origin; current builds no longer write it, and no wording
// list recognises it, so folded sessions keep indexing it as someone's turn.
const legacyHostNoticePrefix = "[Mid-turn notice from the host runtime"

// foldIndexEntry is one folded turn reduced to a line.
type foldIndexEntry struct {
	Canonical int    // position in the canonical transcript, or -1 when unknown
	Kind      string // "you" | "assistant"
	Subject   string // the turn's opening words
	Note      string // "summary only" annotation, else ""
	rank      int    // lower survives the budget first
}

func (e foldIndexEntry) line() string {
	var b strings.Builder
	if e.Canonical >= 0 {
		fmt.Fprintf(&b, "#%d ", e.Canonical)
	}
	b.WriteString(e.Kind)
	if e.Subject != "" {
		b.WriteString("  " + e.Subject)
	}
	if e.Note != "" {
		b.WriteString("  (" + e.Note + ")")
	}
	return "- " + b.String()
}

// Ranks order what survives a bounded index: a user turn outranks an assistant
// reply because its words are the only record of what someone asked for.
// Legacy tool lines in older summaries rank last and yield first.
const (
	rankUserTurn = iota
	rankAssistantTurn
	rankLegacyToolLine
)

// buildFoldIndex reduces the fold region to one line per folded user or
// assistant turn. Tool calls stay out — recall's query search still reaches
// their input and output. keptAt reports region positions the projection still
// shows verbatim. origin maps a region position to its canonical index, or -1
// for a message already folded once.
func buildFoldIndex(region []provider.Message, keptAt func(int) bool, origin func(int) int) []foldIndexEntry {
	var out []foldIndexEntry
	for i, m := range region {
		if m.LocalOnly || IsPinnedContextRevision(m) {
			continue
		}
		switch {
		case m.Role == provider.RoleUser && !isCompactionSummary(m):
			if keptAt != nil && keptAt(i) {
				continue // held verbatim; the projection still shows it
			}
			// A user-role message may be host runtime state rather than someone
			// speaking; addressing it names a turn no reader would claim.
			if IsHostGeneratedUserMessage(m) {
				continue
			}
			// Recover the typed words first, then judge what is left: the
			// synthetic-wording list matches on openings, so testing a Content
			// still wearing injected blocks lets host turns slip past it.
			typed := UserPreviewText(UserMessageText(m))
			if text, ok := SteerText(typed); ok {
				typed = UserPreviewText(text) // quote the steer, not its envelope
			}
			if typed == "" || IsSyntheticUserText(typed) ||
				strings.HasPrefix(typed, legacyHostNoticePrefix) {
				continue
			}
			out = append(out, foldIndexEntry{
				Canonical: origin(i), Kind: "you", Subject: quotedOpening(typed),
				Note: "summary only", rank: rankUserTurn,
			})
		case m.Role == provider.RoleAssistant:
			if keptAt != nil && keptAt(i) {
				continue // held verbatim; the projection still shows it
			}
			opening := quotedOpening(m.Content)
			if opening == "" {
				continue // a tool-call-only reply has no words to index
			}
			out = append(out, foldIndexEntry{
				Canonical: origin(i), Kind: "assistant", Subject: opening,
				rank: rankAssistantTurn,
			})
		}
	}
	return out
}

// renderFoldIndex writes the section, dropping the lowest-ranked entries when
// the budget binds. Ties keep transcript order so the section reads forward.
func renderFoldIndex(entries []foldIndexEntry, budgetTokens int) string {
	if len(entries) == 0 || budgetTokens <= 0 {
		return ""
	}
	var chosen []int
	spent := estimateTextTokens(indexSectionHeading)
	for rank := rankUserTurn; rank <= rankAssistantTurn; rank++ {
		for i := range entries {
			if entries[i].rank != rank {
				continue
			}
			cost := estimateTextTokens(entries[i].line())
			if spent+cost > budgetTokens {
				continue
			}
			spent += cost
			chosen = append(chosen, i)
		}
	}
	if len(chosen) == 0 {
		return ""
	}
	keep := make([]bool, len(entries))
	for _, i := range chosen {
		keep[i] = true
	}
	var b strings.Builder
	b.WriteString(indexSectionHeading + "\n")
	for i, e := range entries {
		if keep[i] {
			b.WriteString(e.line() + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// splitFoldIndex separates a digest's prose from the index section this package
// appended to it. Keeping them apart is what lets a later fold re-summarize the
// prose without asking a model to rewrite lines it never wrote.
func splitFoldIndex(digest string) (prose, index string) {
	i := strings.Index(digest, indexSectionHeading)
	if i < 0 {
		return digest, ""
	}
	return strings.TrimRight(digest[:i], "\n "), strings.TrimSpace(digest[i:])
}

// foldIndexLinePattern matches one host-written index line by its full shape:
// an address, then a kind that is always "you" or "assistant". Older summaries
// also carry bare tool names, so the lowercase kind stays accepted. The kind
// anchor keeps the pattern off prose that merely cites "#12".
var foldIndexLinePattern = regexp.MustCompile(`^- #\d+ (?:you|[a-z][a-z0-9_]*)(?:\s|$)`)

// stripIndexLines removes index-shaped lines a model copied into a digest
// despite the instruction not to. It is the second defence after the heading
// split: entries absorbed as bare lines have no heading to cut on. A line of
// prose misread as an index line costs one bullet; the host index is appended
// after, so an address is never lost to a false positive.
func stripIndexLines(text string) string {
	if !strings.Contains(text, "#") {
		return text
	}
	var b strings.Builder
	dropped := false
	for line := range strings.SplitSeq(text, "\n") {
		if foldIndexLinePattern.MatchString(strings.TrimRight(line, " ")) {
			dropped = true
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	if !dropped {
		return text
	}
	return strings.TrimRight(b.String(), "\n")
}

// priorFoldIndexFrom reads the index section out of any summary already inside
// the fold, without touching the fold itself: this line keeps the summary
// request byte-stable against the previous turn (the cache prefix the host
// reuses), so the index travels into the request as ordinary prose and the
// merged index comes back appended by the host, never rewritten by the model.
func priorFoldIndexFrom(fold []provider.Message) string {
	var carried []string
	for _, m := range fold {
		if !isCompactionSummary(m) {
			continue
		}
		if _, index := splitFoldIndex(m.Content); index != "" {
			carried = append(carried, index)
		}
	}
	return strings.Join(carried, "\n")
}

// foldIndexLineKind reads the kind token out of a rendered index line; older
// summaries carry tool names there, so anything but "you" and "assistant" is
// treated as a legacy tool line.
func foldIndexLineKind(line string) string {
	fields := strings.Fields(strings.TrimPrefix(line, "- "))
	if len(fields) == 0 {
		return ""
	}
	if strings.HasPrefix(fields[0], "#") {
		if len(fields) < 2 {
			return ""
		}
		return fields[1]
	}
	return fields[0]
}

// foldIndexLineRank maps a rendered line to the entry rank renderFoldIndex
// would have given it, so merging old and new indexes shares one ordering.
func foldIndexLineRank(line string) int {
	switch foldIndexLineKind(line) {
	case "you":
		return rankUserTurn
	case "assistant":
		return rankAssistantTurn
	default:
		return rankLegacyToolLine
	}
}

// foldIndexLineAddress reads the "#n" address out of a rendered index line, or
// -1 for a line that carries none.
func foldIndexLineAddress(line string) int {
	rest, ok := strings.CutPrefix(line, "- #")
	if !ok {
		return -1
	}
	digits, _, _ := strings.Cut(rest, " ")
	n, err := strconv.Atoi(digits)
	if err != nil {
		return -1
	}
	return n
}

// mergeFoldIndex carries the previous index forward ahead of the new lines,
// choosing what fits under the budget by the same role order renderFoldIndex
// uses: user turns first, assistant replies next, legacy tool lines last.
// Numbered lines are emitted in transcript order; unnumbered ones follow in
// their original relative order.
func mergeFoldIndex(previous, fresh string, budgetTokens int) string {
	previous, fresh = strings.TrimSpace(previous), strings.TrimSpace(fresh)
	if previous == "" {
		return fresh
	}
	lines := append(indexBodyLines(previous), indexBodyLines(fresh)...)
	if len(lines) == 0 {
		return ""
	}
	spent := estimateTextTokens(indexSectionHeading)
	keep := make([]bool, len(lines))
	for rank := rankUserTurn; rank <= rankLegacyToolLine; rank++ {
		for i, line := range lines {
			if foldIndexLineRank(line) != rank {
				continue
			}
			cost := estimateTextTokens(line)
			if spent+cost > budgetTokens {
				continue
			}
			spent += cost
			keep[i] = true
		}
	}
	keptLines := make([]string, 0, len(lines))
	for i, line := range lines {
		if keep[i] {
			keptLines = append(keptLines, line)
		}
	}
	if len(keptLines) == 0 {
		return ""
	}
	slices.SortStableFunc(keptLines, func(a, b string) int {
		na, nb := foldIndexLineAddress(a), foldIndexLineAddress(b)
		switch {
		case na >= 0 && nb >= 0:
			return cmp.Compare(na, nb)
		case na >= 0:
			return -1
		case nb >= 0:
			return 1
		default:
			return 0
		}
	})
	var b strings.Builder
	b.WriteString(indexSectionHeading + "\n")
	if dropped := len(lines) - len(keptLines); dropped > 0 {
		fmt.Fprintf(&b, "- (%d entries dropped; %s)\n", dropped, droppedIndexHint)
	}
	for _, l := range keptLines {
		b.WriteString(l + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

const droppedIndexHint = "recall with a query still finds them"

func indexBodyLines(section string) []string {
	var out []string
	for line := range strings.SplitSeq(section, "\n") {
		trimmed := strings.TrimRight(line, " ")
		if strings.HasPrefix(trimmed, "- ") && !strings.HasPrefix(trimmed, "- (") {
			out = append(out, trimmed)
		}
	}
	return out
}

// quotedOpening reduces a turn's text to enough words to recognise it.
func quotedOpening(content string) string {
	const maxRunes = 60
	flat := strings.Join(strings.Fields(strings.TrimSpace(content)), " ")
	if flat == "" {
		return ""
	}
	runes := []rune(flat)
	if len(runes) > maxRunes {
		flat = string(runes[:maxRunes]) + "…"
	}
	return strconv.Quote(flat)
}

// foldIndexBudget is the index's share of a checkpoint. A line costs about a
// dozen tokens, so one percent of the window addresses roughly a hundred items
// — shared by every generation, since the index is cumulative.
func (a *Agent) foldIndexBudget() int {
	const floor = 256
	window := a.effectiveContextWindow()
	if window <= 0 {
		return floor
	}
	return max(floor, window/100)
}

// attachFoldIndex appends the merged index to a digest.
func (a *Agent) attachFoldIndex(digest, priorIndex string, entries []foldIndexEntry) string {
	budget := a.foldIndexBudget()
	merged := mergeFoldIndex(priorIndex, renderFoldIndex(entries, budget), budget)
	if merged == "" {
		return digest
	}
	return strings.TrimRight(digest, "\n") + "\n\n" + merged
}

// canonicalOriginFor maps a fold-region position back to its place in the
// canonical transcript, which is what an index address has to name. Messages a
// previous projection kept verbatim are matched back to the canonical message
// they were copied from; a summary or an ambiguous match still answers -1.
func canonicalOriginFor(state CompactionState, canonical, view []provider.Message, head int) func(int) int {
	projected := len(state.Projection.Messages)
	// The view is either canonical itself, or the projection spliced with
	// canonical[CoveredCount:]. The two cases differ only in where the
	// canonical run begins.
	if projected == 0 || len(view) == 0 || projected > len(view) {
		return func(i int) int {
			if pos := head + i; pos < len(canonical) {
				return pos
			}
			return -1
		}
	}
	covered := min(state.Projection.CoveredCount, len(canonical))
	projectedOrigins := projectionCanonicalOrigins(view[:projected], canonical[:covered])
	return func(i int) int {
		pos := head + i
		if pos < projected {
			if pos < len(projectedOrigins) {
				return projectedOrigins[pos]
			}
			return -1
		}
		if origin := covered + (pos - projected); origin < len(canonical) {
			return origin
		}
		return -1
	}
}

// projectionCanonicalOrigins matches the verbatim turns a projection kept back
// to their canonical positions. A message ID is authoritative; without one, a
// provider-visible fingerprint must occur exactly once in the covered prefix,
// so an ambiguous match answers -1 instead of naming the wrong message.
func projectionCanonicalOrigins(projection, canonical []provider.Message) []int {
	origins := make([]int, len(projection))
	for i := range origins {
		origins[i] = -1
	}
	byID := make(map[string]int, len(canonical))
	byFingerprint := make(map[string]int, len(canonical))
	ambiguous := make(map[string]bool)
	for i, m := range canonical {
		if !foldIndexTurn(m) {
			continue
		}
		if m.ID != "" {
			byID[m.ID] = i
		}
		fingerprint := providerVisibleFingerprint([]provider.Message{m})
		if _, seen := byFingerprint[fingerprint]; seen {
			ambiguous[fingerprint] = true
		} else {
			byFingerprint[fingerprint] = i
		}
	}
	for i, m := range projection {
		if !foldIndexTurn(m) {
			continue
		}
		if m.ID != "" {
			if pos, ok := byID[m.ID]; ok {
				origins[i] = pos
			}
			continue
		}
		fingerprint := providerVisibleFingerprint([]provider.Message{m})
		if pos, ok := byFingerprint[fingerprint]; ok && !ambiguous[fingerprint] {
			origins[i] = pos
		}
	}
	return origins
}

// foldIndexTurn reports whether a message is a user or assistant turn the index
// can name: a summary, host notice, or wordless tool-call reply is not one.
func foldIndexTurn(m provider.Message) bool {
	if m.LocalOnly || IsPinnedContextRevision(m) {
		return false
	}
	if m.Role == provider.RoleAssistant {
		return strings.TrimSpace(m.Content) != ""
	}
	return m.Role == provider.RoleUser && !isCompactionSummary(m) && !IsHostGeneratedUserMessage(m)
}

// compressFoldIndexRegion derives the fold region and kept-mask for the
// explicit compression path from its plan masks. Kept means the projection
// still shows the message verbatim: neither folded into the digest nor dropped.
// A nil region means the plan folds nothing addressable.
func compressFoldIndexRegion(visible []provider.Message, plan visibleCompressionPlan) (region []provider.Message, start int, keptAt func(int) bool) {
	start = plan.firstFold
	if start < 0 || start >= len(visible) {
		return nil, 0, nil
	}
	end := start
	for i := len(visible) - 1; i >= start; i-- {
		if (i < len(plan.foldMask) && plan.foldMask[i]) || (i < len(plan.dropMask) && plan.dropMask[i]) {
			end = i + 1
			break
		}
	}
	if end <= start {
		return nil, 0, nil
	}
	region = visible[start:end]
	keptAt = func(j int) bool {
		i := start + j
		return !(i < len(plan.foldMask) && plan.foldMask[i]) && !(i < len(plan.dropMask) && plan.dropMask[i])
	}
	return region, start, keptAt
}

// foldIndexAttach is the shared product-side step for both fold paths: strip
// whatever index traces the model left in its digest, then append the
// host-written index. It never retries the summary — the appended index is
// authoritative, so a contaminated digest loses nothing but prose lines.
//
// region is the working-view slice being folded, keptAt the region positions
// the projection still shows, origin maps region positions to canonical slots,
// and fold the summarizer input (read for the prior index only; never modified).
func (a *Agent) foldIndexAttach(summary string, region []provider.Message, keptAt func(int) bool, origin func(int) int, fold []provider.Message) string {
	prose, _ := splitFoldIndex(summary)
	prose = stripIndexLines(prose)
	entries := buildFoldIndex(region, keptAt, origin)
	return a.attachFoldIndex(prose, priorFoldIndexFrom(fold), entries)
}

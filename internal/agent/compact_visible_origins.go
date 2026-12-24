package agent

import "reasonix/internal/provider"

func identityOrigins(n int) []int {
	origins := make([]int, n)
	for i := range origins {
		origins[i] = i
	}
	return origins
}

// modelVisibleOrigins maps the projection-spliced view back to canonical slots:
// the frozen body resolves through its kept messages, the live tail straight
// off CoveredCount.
func modelVisibleOrigins(proj ContextProjection, visible, canonical []provider.Message) []int {
	origins := make([]int, len(visible))
	projected := min(len(proj.Messages), len(visible))
	covered := min(proj.CoveredCount, len(canonical))
	copy(origins[:projected], projectionCanonicalOrigins(visible[:projected], canonical[:covered]))
	for i := projected; i < len(visible); i++ {
		origins[i] = -1
		if pos := covered + (i - projected); pos < len(canonical) {
			origins[i] = pos
		}
	}
	return origins
}

func compressionVisibleMessages(msgs []provider.Message) []provider.Message {
	visible, _ := compressionVisibleMessagesWithOrigins(msgs, nil)
	return visible
}

// compressionVisibleMessagesWithOrigins filters the visible view and keeps its
// canonical origin slots aligned, so LocalOnly drops do not shift addresses.
func compressionVisibleMessagesWithOrigins(msgs []provider.Message, origins []int) ([]provider.Message, []int) {
	out := make([]provider.Message, 0, len(msgs)+1)
	outOrigins := make([]int, 0, len(msgs)+1)
	for i, msg := range msgs {
		if msg.LocalOnly {
			continue
		}
		origin := -1
		if i < len(origins) {
			origin = origins[i]
		}
		summary, user, split := splitLegacyCoalescedSummary(msg)
		if split {
			out = append(out, summary, user)
			outOrigins = append(outOrigins, origin, origin)
		} else {
			out = append(out, msg)
			outOrigins = append(outOrigins, origin)
		}
	}
	return out, outOrigins
}

// regionOrigin maps a fold-region position to the canonical slot stored for
// that visible position.
func regionOrigin(origins []int, start int) func(int) int {
	return func(i int) int {
		if pos := start + i; pos >= 0 && pos < len(origins) {
			return origins[pos]
		}
		return -1
	}
}

package domain

import "testing"

func TestValidReaction(t *testing.T) {
	good := []string{"", "👍", "❤️", "❤", "👍🏽", "👨‍👩‍👧", "🏳️‍🌈", "🇦🇷", "1️⃣", "#⃣", "🏴󠁧󠁢󠁳󠁣󠁴󠁿", "🫶", "☕", "🤷‍♀️", "🔥", "🎉", "😢", "🙏"}
	for _, s := range good {
		if !ValidReaction(s) {
			t.Errorf("ValidReaction(%q) = false, want true", s)
		}
	}
	bad := []string{"a", "ok", "1", "👍👍", "👍 ", " 👍", "🇦", "🇦🇷🇧", "👍\u200d", "\u200d👍", "🏽", "<b>", "👍a", "\xff", "🏴\U000E0067\U000E0062"}
	for _, s := range bad {
		if ValidReaction(s) {
			t.Errorf("ValidReaction(%q) = true, want false", s)
		}
	}
	for _, q := range QuickReactions {
		if !ValidReaction(q) {
			t.Errorf("quick reaction %q is not valid", q)
		}
	}
}

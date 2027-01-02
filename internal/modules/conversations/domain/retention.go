package domain

// KindRetention is the hidden kind of a message whose files went with the company's
// retention (spec 0085).
const KindRetention = "retention"

// RetentionBatch bounds what one run deletes per company and kind; the next day goes on.
const RetentionBatch = 500

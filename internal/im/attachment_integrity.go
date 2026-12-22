package im

import "errors"

// ErrAttachmentCorrupt reports that a downloaded attachment failed integrity
// verification. The bytes must not reach parsing or knowledge-base storage:
// they would be indexed as a broken document.
var ErrAttachmentCorrupt = errors.New("im: attachment failed integrity check")

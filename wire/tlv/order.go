package tlv

// Declares reports whether tag appears in the declared list.
func Declares(declared []Tag, tag Tag) bool {
	for _, candidate := range declared {
		if candidate == tag {
			return true
		}
	}
	return false
}

// Partition splits entries by whether their tag was declared.
//
// known holds the entries whose tag appears in declared and unknown holds the
// rest; both keep the wire order of entries and share its values, so neither
// copies any bytes. unknown is what a consumer stores to keep undeclared tags
// found on the wire, making a decode/encode cycle lossless.
//
// Both results are nil when there is nothing to put in them, so a message
// carrying only declared tags has a nil unknown slice.
func Partition(entries TLV, declared []Tag) (known, unknown TLV) {
	for _, entry := range entries {
		if Declares(declared, entry.Tag) {
			known = append(known, entry)
		} else {
			unknown = append(unknown, entry)
		}
	}
	return known, unknown
}

// Order returns entries in the canonical encode order of this package:
//
//   - first the entries whose tag appears in declared, grouped by declared tag
//     and following the order of the declared list, not the wire order;
//   - then the remaining (undeclared) entries, in wire order.
//
// Repeated occurrences of the same tag keep their relative wire order, and a
// tag repeated in declared is only honoured once, so the result is a stable
// permutation of entries: no entry is added, dropped, or altered. The result
// shares values with entries.
func Order(entries TLV, declared []Tag) TLV {
	if len(entries) == 0 {
		return nil
	}

	ordered := make(TLV, 0, len(entries))
	taken := make([]bool, len(entries))
	for _, tag := range declared {
		for i, entry := range entries {
			if !taken[i] && entry.Tag == tag {
				taken[i] = true
				ordered = append(ordered, entry)
			}
		}
	}
	for i, entry := range entries {
		if !taken[i] {
			ordered = append(ordered, entry)
		}
	}
	return ordered
}

package storage

import "math"

// Page is a part of a list that is sorted from new to old.
// It is set by ID and not by offset, so new rows do not shift the pages.
type Page struct {
	Before int64 // return only rows with a smaller ID; 0 means from the newest one
	Limit  int
}

func (p Page) before() int64 {
	if p.Before == 0 {
		return math.MaxInt64
	}

	return p.Before
}

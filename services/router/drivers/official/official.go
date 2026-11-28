// Package official is the swap-in point for vendor APIs when they exist
// (spec §8.5). Until a vendor publishes one, the consumer-account
// driver stays in front (ADR 0009).
package official

import "fmt"

// ErrNotPublished is returned for Dots/Muse/Instinct official APIs.
func ErrNotPublished(slug string) error {
	return fmt.Errorf("%s official API is not published; use the consumer-account or generic adapter", slug)
}

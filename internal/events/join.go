package events

import (
	"context"
	"fmt"

	"pos/internal/store"
)

// Join makes two records one from now on, because they are the same thing. It returns the ID that the
// tables have for it, which is the lowest of all that it had. So it does not matter who joins which ones,
// nor in which order it is known.
//
// All that was said about any of them is then about that one: see ReadFields and ReadVersions.
func Join(ctx context.Context, queries *store.Queries, id, otherID string) (string, error) {
	first, err := queries.GetRoot(ctx, id)
	if err != nil {
		return "", fmt.Errorf("find what %s was joined with: %w", id, err)
	}
	second, err := queries.GetRoot(ctx, otherID)
	if err != nil {
		return "", fmt.Errorf("find what %s was joined with: %w", otherID, err)
	}
	root, joined := min(first, second), max(first, second)
	if root == joined {
		return root, nil
	}
	if err := queries.ReplaceRoot(ctx, store.ReplaceRootParams{NewID: root, OldID: joined}); err != nil {
		return "", fmt.Errorf("move what was joined with %s: %w", joined, err)
	}
	for _, record := range []string{root, joined} {
		if err := queries.SaveJoinedRecord(ctx, store.SaveJoinedRecordParams{RecordID: record, RootID: root}); err != nil {
			return "", fmt.Errorf("join %s with %s: %w", joined, root, err)
		}
	}
	return root, nil
}
